package custd

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/zalando/go-keyring"
)

// Native sign-in for a hosted app's desktop and CLI clients. The app declares native
// sign-in and Custd publishes the registration in its discovery document's nativeSignIn
// block: a second public client (no secret, PKCE, refresh rotation, device grant) beside
// the web client. NativeSignIn owns the whole session: read that block, sign in (stored
// refresh first, then browser loopback or device code), refresh before expiry, and sign
// out by clearing the stored credential. Tokens live in the operating system's credential
// store by default, never in a plain file and never in memory the caller must remember to
// persist; a machine with no keychain gets a clear error before any browser opens instead
// of a credential silently kept in memory.

const defaultNativeKeyringService = "custd-sdk"

// probeTokenLength is larger than a real access token signed with a 4096-bit key, so the
// probe meets the same size limits as the credential it stands for.
const probeTokenLength = 4096

const refreshTimeout = 30 * time.Second

var errNotSignedIn = errors.New("custd: not signed in: call SignIn first")

var defaultNativeSignInScopes = []string{"openid", "profile", "offline_access"}

// NativeStoredTokens is one native client's tokens, as stored. The access token is
// short-lived; the refresh token rotates on every exchange, so the stored copy is always
// the newest one.
type NativeStoredTokens struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken,omitempty"`
	// ExpiresAt is the Unix time at which the access token expires.
	ExpiresAt int64 `json:"expiresAt"`
}

// NativeTokenStore is where native sign-in keeps its tokens. The default is the operating
// system's credential store; a test or an embedding that manages its own storage can
// supply another.
type NativeTokenStore interface {
	Load(account string) (*NativeStoredTokens, error)
	Save(account string, tokens *NativeStoredTokens) error
	Clear(account string) error
}

// KeyringNativeTokenStore keeps tokens in the operating system's credential store (macOS
// Keychain, Windows Credential Manager, or the Linux secret service), one entry per
// native client id. A credential too large for one entry is split across several.
type KeyringNativeTokenStore struct {
	// Service is the credential-store service name. Empty means "custd-sdk".
	Service string
}

func (s KeyringNativeTokenStore) service() string {
	if s.Service != "" {
		return s.Service
	}
	return defaultNativeKeyringService
}

// Load reads the stored tokens, or nil when nobody has signed in on this machine. A credential
// that cannot be read counts as signed out: the next sign-in replaces it.
func (s KeyringNativeTokenStore) Load(account string) (*NativeStoredTokens, error) {
	encoded, err := loadCredential(keyringEntries{s.service()}, account)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("custd: read the credential store: %w", err)
	}
	return decodeStoredTokens(encoded), nil
}

// LockAccount takes the lock that every Custd SDK on this machine shares for the account.
func (s KeyringNativeTokenStore) LockAccount(ctx context.Context, account string) (func(), error) {
	path := credentialLockPath(s.service(), account)
	return lockCredential(ctx, credentialLockWait, s.service()+"\n"+account, path)
}

// Save stores the tokens in the credential store.
func (s KeyringNativeTokenStore) Save(account string, tokens *NativeStoredTokens) error {
	encoded, err := json.Marshal(tokens)
	if err != nil {
		return fmt.Errorf("custd: encode the sign-in credential: %w", err)
	}
	if err := saveCredential(keyringEntries{s.service()}, account, string(encoded)); err != nil {
		return fmt.Errorf("custd: store the sign-in credential in the operating system credential store: %w", err)
	}
	return nil
}

// Clear removes the stored credential, if any.
func (s KeyringNativeTokenStore) Clear(account string) error {
	if err := clearCredential(keyringEntries{s.service()}, account); err != nil {
		return fmt.Errorf("custd: clear the credential store: %w", err)
	}
	return nil
}

// MemoryNativeTokenStore keeps tokens in process memory. Explicit opt-in only: the
// credential dies with the process, so persistence is the embedding's own problem.
type MemoryNativeTokenStore struct {
	mu      sync.Mutex
	entries map[string]NativeStoredTokens
}

// Load reads the stored tokens, or nil when nobody has signed in.
func (s *MemoryNativeTokenStore) Load(account string) (*NativeStoredTokens, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tokens, ok := s.entries[account]
	if !ok {
		return nil, nil
	}
	return &tokens, nil
}

// Save stores the tokens in memory.
func (s *MemoryNativeTokenStore) Save(account string, tokens *NativeStoredTokens) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.entries == nil {
		s.entries = map[string]NativeStoredTokens{}
	}
	s.entries[account] = *tokens
	return nil
}

// Clear removes the stored credential, if any.
func (s *MemoryNativeTokenStore) Clear(account string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.entries, account)
	return nil
}

// NativeDeviceInstructions is what a device-code sign-in shows the person: where to
// approve and the code to enter. The device code itself is never exposed.
type NativeDeviceInstructions struct {
	VerificationURI string
	UserCode        string
	ExpiresIn       time.Duration
}

// NativeSignIn is a native sign-in session for one hosted app: its published native
// client plus the store its tokens live in.
type NativeSignIn struct {
	native *AppDiscoveryNativeSignIn
	Store  NativeTokenStore
	// HTTPClient carries the discovery, token and device requests. Nil means
	// http.DefaultClient.
	HTTPClient *http.Client
	// Scopes are requested at sign-in. Nil means openid, profile and offline_access.
	Scopes []string
	// Timeout bounds a browser sign-in's wait for the callback. Zero means 3 minutes.
	Timeout time.Duration

	now func() time.Time
}

// NewNativeSignIn builds the session from an already-read native registration.
func NewNativeSignIn(native *AppDiscoveryNativeSignIn, store NativeTokenStore) *NativeSignIn {
	if store == nil {
		store = KeyringNativeTokenStore{}
	}
	return &NativeSignIn{native: native, Store: store, now: time.Now}
}

// OpenNativeSignIn reads the app's discovery document at appOrigin (for example
// https://done-when.apps.custd.com) and opens its native sign-in session with the
// operating system's credential store.
func OpenNativeSignIn(ctx context.Context, appOrigin string) (*NativeSignIn, error) {
	return OpenNativeSignInWithStore(ctx, appOrigin, KeyringNativeTokenStore{})
}

// OpenNativeSignInWithStore is OpenNativeSignIn with an explicit token store.
func OpenNativeSignInWithStore(ctx context.Context, appOrigin string, store NativeTokenStore) (*NativeSignIn, error) {
	session := NewNativeSignIn(nil, store)
	var document AppDiscoveryDocument
	if err := session.getJSON(ctx, strings.TrimSuffix(appOrigin, "/")+"/.well-known/custd.json", &document); err != nil {
		return nil, err
	}
	if document.NativeSignIn == nil {
		return nil, fmt.Errorf("custd: the app at %s has no native sign-in declared", appOrigin)
	}
	session.native = document.NativeSignIn
	return session, nil
}

// Registration is the published native registration this session signs in with.
func (s *NativeSignIn) Registration() *AppDiscoveryNativeSignIn { return s.native }

func (s *NativeSignIn) httpClient() *http.Client {
	if s.HTTPClient != nil {
		return s.HTTPClient
	}
	return http.DefaultClient
}

func (s *NativeSignIn) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *NativeSignIn) scopes() []string {
	if len(s.Scopes) > 0 {
		return s.Scopes
	}
	return defaultNativeSignInScopes
}

func (s *NativeSignIn) account() string { return s.native.ClientID }

// lock takes the stored login's lock. It must not be held while a person is signing in.
func (s *NativeSignIn) lock(ctx context.Context) (func(), error) {
	if store, ok := s.Store.(NativeTokenLocker); ok {
		return store.LockAccount(ctx, s.account())
	}
	return lockCredential(ctx, credentialLockWait, s.account(), "")
}

// SignIn ensures a usable session exists and returns the access token. A stored refresh
// token is exchanged first; only when there is none does the browser flow run — announce
// receives the authorization URL for the caller to open in the system browser. On a
// machine with no browser, call SignInDevice instead.
func (s *NativeSignIn) SignIn(ctx context.Context, announce func(authorizationURL string)) (string, error) {
	if access, handled, err := s.tryRefreshForSignIn(ctx); handled {
		return access, err
	}
	return s.signInBrowser(ctx, announce)
}

func (s *NativeSignIn) tryRefreshForSignIn(ctx context.Context) (string, bool, error) {
	release, err := s.lock(ctx)
	if err != nil {
		return "", true, err
	}
	defer release()
	if err := s.probeStore(); err != nil {
		return "", true, err
	}
	stored, err := s.Store.Load(s.account())
	if err != nil {
		return "", true, err
	}
	if stored == nil || stored.RefreshToken == "" {
		return "", false, nil
	}
	access, signedOut, err := s.refreshStored(ctx, stored)
	if err == nil {
		return access, true, nil
	}
	if signedOut {
		return "", false, nil
	}
	return "", true, err
}

// SignInDevice runs the RFC 8628 device flow for machines with no browser: announce
// receives the verification address and user code to show the person.
func (s *NativeSignIn) SignInDevice(ctx context.Context, announce func(NativeDeviceInstructions)) (string, error) {
	if err := s.probeStoreLocked(ctx); err != nil {
		return "", err
	}
	endpoint, err := s.deviceEndpoint(ctx)
	if err != nil {
		return "", err
	}
	form := url.Values{"client_id": {s.native.ClientID}, "scope": {strings.Join(s.scopes(), " ")}}
	if s.native.Audience != "" {
		form.Set("audience", s.native.Audience)
	}
	var authorization struct {
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURI string `json:"verification_uri"`
		ExpiresIn       int64  `json:"expires_in"`
		Interval        int64  `json:"interval"`
	}
	if err := s.postForm(ctx, endpoint, form, &authorization); err != nil {
		return "", err
	}
	if announce != nil {
		announce(NativeDeviceInstructions{
			VerificationURI: authorization.VerificationURI,
			UserCode:        authorization.UserCode,
			ExpiresIn:       time.Duration(authorization.ExpiresIn) * time.Second,
		})
	}
	interval := time.Duration(authorization.Interval) * time.Second
	if interval < time.Second {
		interval = time.Second
	}
	deadline := s.clock().Add(time.Duration(authorization.ExpiresIn) * time.Second)
	for {
		var token nativeTokenResponse
		err := s.postForm(ctx, s.native.TokenEndpoint, url.Values{
			"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
			"device_code": {authorization.DeviceCode},
			"client_id":   {s.native.ClientID},
		}, &token)
		if err == nil {
			return s.storeSignIn(ctx, &token)
		}
		switch nativeOAuthError(err) {
		case "authorization_pending":
			// Poll again after the interval.
		case "slow_down":
			interval += 5 * time.Second
		case "access_denied":
			return "", fmt.Errorf("custd: device sign-in was declined")
		case "expired_token":
			return "", fmt.Errorf("custd: device sign-in expired; start again with a new code")
		default:
			return "", err
		}
		if s.clock().After(deadline) {
			return "", fmt.Errorf("custd: device sign-in expired; start again with a new code")
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(interval):
		}
	}
}

// deviceEndpoint is the published device authorization endpoint, or the issuer's own when the
// registration names none.
func (s *NativeSignIn) deviceEndpoint(ctx context.Context) (string, error) {
	if s.native.DeviceEndpoint != "" {
		return s.native.DeviceEndpoint, nil
	}
	var metadata struct {
		DeviceAuthorizationEndpoint string `json:"device_authorization_endpoint"`
	}
	if err := s.getJSON(ctx, strings.TrimSuffix(s.native.Issuer, "/")+"/.well-known/openid-configuration", &metadata); err != nil {
		return "", err
	}
	if metadata.DeviceAuthorizationEndpoint == "" {
		return "", fmt.Errorf("custd: the issuer does not advertise device authorization")
	}
	return metadata.DeviceAuthorizationEndpoint, nil
}

// AccessToken returns the current access token, refreshing it first when it is expired or
// about to be. It errors when nobody is signed in; call SignIn then.
func (s *NativeSignIn) AccessToken(ctx context.Context) (string, error) {
	stored, err := s.Store.Load(s.account())
	if err != nil {
		return "", err
	}
	if stored == nil {
		return "", errNotSignedIn
	}
	if !s.expiring(stored) {
		return stored.AccessToken, nil
	}
	release, err := s.lock(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	// Another session may have refreshed or signed out while this one waited.
	stored, err = s.Store.Load(s.account())
	if err != nil {
		return "", err
	}
	if stored == nil {
		return "", errNotSignedIn
	}
	if !s.expiring(stored) {
		return stored.AccessToken, nil
	}
	if stored.RefreshToken == "" {
		return "", errNotSignedIn
	}
	access, _, err := s.refreshStored(ctx, stored)
	return access, err
}

// refreshStored exchanges the attempted login's refresh token, with the lock held. It saves the
// answer only over that same login: a version of this SDK without the lock may have signed out
// or signed in meanwhile. The flag reports that no usable login is left.
func (s *NativeSignIn) refreshStored(ctx context.Context, attempted *NativeStoredTokens) (string, bool, error) {
	token, err := s.refresh(ctx, attempted.RefreshToken)
	if err != nil && !isInvalidGrantError(err) {
		return "", false, err
	}
	latest, loadErr := s.Store.Load(s.account())
	if loadErr != nil {
		return "", false, loadErr
	}
	unchanged := latest != nil && latest.RefreshToken == attempted.RefreshToken
	if err == nil && unchanged {
		access, storeErr := s.storeToken(token)
		return access, false, storeErr
	}
	if s.wasRefreshedElsewhere(attempted, latest) {
		return latest.AccessToken, false, nil
	}
	if err == nil {
		return "", true, errNotSignedIn
	}
	if unchanged {
		if clearErr := s.Store.Clear(s.account()); clearErr != nil {
			return "", false, clearErr
		}
	}
	return "", true, err
}

func (s *NativeSignIn) wasRefreshedElsewhere(attempted, reloaded *NativeStoredTokens) bool {
	if reloaded == nil || reloaded.AccessToken == "" {
		return false
	}
	if reloaded.RefreshToken != "" && reloaded.RefreshToken != attempted.RefreshToken {
		return true
	}
	return reloaded.AccessToken != attempted.AccessToken && !s.expiring(reloaded)
}

// IsSignedIn reports whether a credential is stored. It may still be expired;
// AccessToken refreshes it.
func (s *NativeSignIn) IsSignedIn() (bool, error) {
	stored, err := s.Store.Load(s.account())
	if err != nil {
		return false, err
	}
	return stored != nil, nil
}

// SignOut clears the stored credential. Ending the provider's session is the ordinary
// end-session redirect, not this.
func (s *NativeSignIn) SignOut() error {
	release, err := s.lock(context.Background())
	if err != nil {
		return err
	}
	defer release()
	return s.Store.Clear(s.account())
}

func (s *NativeSignIn) expiring(stored *NativeStoredTokens) bool {
	return s.clock().Add(30*time.Second).Unix() >= stored.ExpiresAt
}

func (s *NativeSignIn) refresh(ctx context.Context, refreshToken string) (*nativeTokenResponse, error) {
	// The lock is held here, so a request that hangs must end.
	ctx, cancel := context.WithTimeout(ctx, refreshTimeout)
	defer cancel()
	var token nativeTokenResponse
	err := s.postForm(ctx, s.native.TokenEndpoint, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
		"client_id":     {s.native.ClientID},
	}, &token)
	if err != nil {
		return nil, err
	}
	if token.RefreshToken == "" {
		token.RefreshToken = refreshToken
	}
	return &token, nil
}

// storeSignIn stores the login of a finished browser or device sign-in.
func (s *NativeSignIn) storeSignIn(ctx context.Context, token *nativeTokenResponse) (string, error) {
	release, err := s.lock(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	return s.storeToken(token)
}

func (s *NativeSignIn) storeToken(token *nativeTokenResponse) (string, error) {
	stored := &NativeStoredTokens{
		AccessToken:  token.AccessToken,
		RefreshToken: token.RefreshToken,
		ExpiresAt:    s.clock().Add(time.Duration(token.ExpiresIn) * time.Second).Unix(),
	}
	if err := s.Store.Save(s.account(), stored); err != nil {
		return "", err
	}
	return stored.AccessToken, nil
}

func (s *NativeSignIn) probeAccount() string { return s.account() + "-probe" }

// probeStore fails before any browser opens when this machine has no usable credential
// store, so a sign-in never ends with a token that has nowhere safe to live. Uses a
// dedicated probe entry so probing never touches or overwrites a concurrent login.
func (s *NativeSignIn) probeStore() error {
	probeAccount := s.probeAccount()
	if _, err := s.Store.Load(probeAccount); err != nil {
		return err
	}
	probe := &NativeStoredTokens{AccessToken: "probe" + strings.Repeat("-", probeTokenLength), ExpiresAt: 0}
	if err := s.Store.Save(probeAccount, probe); err != nil {
		return err
	}
	return s.Store.Clear(probeAccount)
}

func (s *NativeSignIn) probeStoreLocked(ctx context.Context) error {
	release, err := s.lock(ctx)
	if err != nil {
		return err
	}
	defer release()
	return s.probeStore()
}

type nativeTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

func (s *NativeSignIn) signInBrowser(ctx context.Context, announce func(authorizationURL string)) (string, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("custd: listen on the loopback callback: %w", err)
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	redirectURI := fmt.Sprintf("http://localhost:%d/callback", port)
	verifier, err := randomBase64URL(32)
	if err != nil {
		return "", err
	}
	state, err := randomBase64URL(32)
	if err != nil {
		return "", err
	}
	challengeSum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(challengeSum[:])
	query := url.Values{
		"response_type":         {"code"},
		"client_id":             {s.native.ClientID},
		"redirect_uri":          {redirectURI},
		"scope":                 {strings.Join(s.scopes(), " ")},
		"state":                 {state},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}
	if s.native.Audience != "" {
		query.Set("audience", s.native.Audience)
	}
	authorizationURL := s.native.AuthorizationEndpoint + "?" + query.Encode()
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = 3 * time.Minute
	}
	type callbackResult struct {
		code string
		err  error
	}
	result := make(chan callbackResult, 1)
	finish := func(outcome callbackResult) {
		select {
		case result <- outcome:
		default: // The browser repeated the callback.
		}
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/callback" {
			http.NotFound(w, r)
			return
		}
		params := r.URL.Query()
		if params.Get("state") != state {
			// Not this sign-in's answer. Any local page can send one, so keep waiting.
			http.Error(w, "invalid callback", http.StatusBadRequest)
			return
		}
		if problem := params.Get("error"); problem != "" {
			finish(callbackResult{err: fmt.Errorf("custd: sign-in was refused (%s)", problem)})
			http.Error(w, "sign-in refused", http.StatusBadRequest)
			return
		}
		finish(callbackResult{code: params.Get("code")})
		_, _ = io.WriteString(w, "Signed in. You can close this tab.")
	})}
	go func() { _ = server.Serve(listener) }()
	defer finishCallbackPage(server)
	if announce != nil {
		announce(authorizationURL)
	}
	var code string
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(timeout):
		return "", fmt.Errorf("custd: browser sign-in timed out waiting for the callback")
	case outcome := <-result:
		if outcome.err != nil {
			return "", outcome.err
		}
		code = outcome.code
	}
	var token nativeTokenResponse
	if err := s.postForm(ctx, s.native.TokenEndpoint, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"code_verifier": {verifier},
		"client_id":     {s.native.ClientID},
		"redirect_uri":  {redirectURI},
	}, &token); err != nil {
		return "", err
	}
	return s.storeSignIn(ctx, &token)
}

// finishCallbackPage lets the browser receive the page it is being sent before the callback server closes, but never
// waits long for a connection the browser opened and left unused.
func finishCallbackPage(server *http.Server) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if server.Shutdown(ctx) != nil {
		_ = server.Close()
	}
}

func randomBase64URL(bytesOfRand int) (string, error) {
	buf := make([]byte, bytesOfRand)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("custd: random sign-in value: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func (s *NativeSignIn) getJSON(ctx context.Context, url string, out any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	request.Header.Set("X-Custd-Sdk", sdkIdentity)
	response, err := s.httpClient().Do(request)
	if err != nil {
		return fmt.Errorf("custd: request failed: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("custd: read response: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return fmt.Errorf("custd: HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("custd: decode response: %w", err)
	}
	return nil
}

func (s *NativeSignIn) postForm(ctx context.Context, endpoint string, form url.Values, out any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Custd-Sdk", sdkIdentity)
	response, err := s.httpClient().Do(request)
	if err != nil {
		return fmt.Errorf("custd: request failed: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("custd: read response: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return &nativeOAuthFormError{status: response.StatusCode, body: body}
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("custd: decode response: %w", err)
	}
	return nil
}

type nativeOAuthFormError struct {
	status int
	body   []byte
}

func (e *nativeOAuthFormError) Error() string {
	return fmt.Sprintf("custd: HTTP %d: %s", e.status, nativeOAuthErrorCode(e.body))
}

func nativeOAuthErrorCode(body []byte) string {
	var problem struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body, &problem); err == nil && problem.Error != "" {
		return problem.Error
	}
	return strings.TrimSpace(string(body))
}

func nativeOAuthError(err error) string {
	var formErr *nativeOAuthFormError
	if !errors.As(err, &formErr) {
		return ""
	}
	return nativeOAuthErrorCode(formErr.body)
}

func isInvalidGrantError(err error) bool {
	var formErr *nativeOAuthFormError
	if !errors.As(err, &formErr) {
		return false
	}
	if formErr.status < http.StatusBadRequest || formErr.status >= http.StatusInternalServerError {
		return false
	}
	var problem struct {
		Error string `json:"error"`
	}
	return json.Unmarshal(formErr.body, &problem) == nil && problem.Error == "invalid_grant"
}
