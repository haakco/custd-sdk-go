// Package custdtest provides an offline in-memory FakeCustd for application tests.
// FakeCustd implements both custd.HTTPDoer and http.Handler, serves real RS256 JWKS
// signing keys, mints verifiable application access tokens, and records files,
// notifications, realtime live updates, audit events, usage facts, and authority checks.
package custdtest

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"mime"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	custd "github.com/haakco/custd-sdk-go/v3"
)

const (
	// DefaultIssuer is the default issuer URL used when FakeCustd is used as an HTTPDoer without a server.
	DefaultIssuer = "https://custd.test"
	// DefaultEnvironmentID is the default Custd environment ID served by FakeCustd.
	DefaultEnvironmentID = "01a104c3-fd1a-7f1e-8cf4-442b200c62dc"
	// DefaultAudience is the default application carrier audience served by FakeCustd.
	DefaultAudience = "fake-app-api"
	// DefaultKeyID is the default JWKS key ID for the fake's ephemeral RS256 keypair.
	DefaultKeyID = "fake-custd-key-1"

	// UnsupportedRouteCode is the structured problem code returned for unimplemented routes.
	UnsupportedRouteCode = "unsupported_fake_route"
)

// Options customizes a FakeCustd instance.
type Options struct {
	Issuer        string
	EnvironmentID string
	Audience      string
	CompanyID     string
	ProjectID     string
	KeyID         string
	PrivateKey    *rsa.PrivateKey
	Now           func() time.Time
}

// FakePrincipal describes the signed-in person a minted fake application token acts for.
type FakePrincipal struct {
	Subject        string
	EnvironmentID  string
	OrganisationID string
	Audience       string
	Role           string
	Roles          []string
	Permissions    []string
	ACR            string
	AMR            []string
	AuthTime       time.Time
	Groups         []string
	IssuedAt       time.Time
	ExpiresIn      time.Duration
}

// RecordedRequest captures one HTTP request handled by FakeCustd.
type RecordedRequest struct {
	Method  string
	Path    string
	RawURL  string
	Headers http.Header
	Body    []byte
}

// StoredFile records a file uploaded to FakeCustd.
type StoredFile struct {
	Record         custd.FileRecord
	Content        []byte
	IdempotencyKey string
}

// SentNotification records a notification sent through FakeCustd.
type SentNotification struct {
	AppSlug        string
	SourceKey      string
	MessageUUID    string
	DeliveryUUID   string
	Channel        string
	TemplateKey    string
	TemplateVer    int64
	RecipientEmail string
	RecipientPhone string
	Variables      map[string]any
	State          string
	ScheduledAt    *time.Time
	CancelledAt    *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// PublishedRealtimeBatch records one batch published to FakeCustd's realtime endpoint.
type PublishedRealtimeBatch struct {
	AppSlug     string
	Changes     []custd.AppRealtimeChange
	PublishedAt time.Time
}

// IssuedRealtimeGrant records one listen-only realtime grant minted by FakeCustd.
type IssuedRealtimeGrant struct {
	AppSlug   string
	Channels  []string
	Token     string
	ExpiresAt time.Time
}

// RecordedAuditEvent records one app audit event accepted by FakeCustd.
type RecordedAuditEvent struct {
	Scope string
	Event custd.AppAuditEvent
}

// RecordedUsageFact records one app usage fact accepted by FakeCustd.
type RecordedUsageFact struct {
	Scope string
	Fact  custd.AppUsageFact
}

type storedDownloadGrant struct {
	orgID       string
	fileID      string
	disposition string
	expiresAt   time.Time
}

type principalAuthorityKey struct {
	orgID       string
	principalID string
}

// FakeCustd is an in-memory Custd server and HTTPDoer for deterministic offline app testing.
type FakeCustd struct {
	mu            sync.Mutex
	issuer        string
	environmentID string
	audience      string
	companyID     string
	projectID     string
	keyID         string
	privateKey    *rsa.PrivateKey
	now           func() time.Time
	server        *httptest.Server
	seq           int64

	requests           []RecordedRequest
	revokedTokens      map[string]string
	tokenPrincipals    map[string]principalAuthorityKey
	principalAuthority map[principalAuthorityKey]custd.AppPrincipalAuthorityDecision

	filesByOrg          map[string]map[string]*StoredFile
	filesByIdempotency  map[string]map[string]string
	downloadGrants      map[string]storedDownloadGrant
	notificationsByKey  map[string]*SentNotification
	notificationOrder   []string
	realtimeBatches     []PublishedRealtimeBatch
	realtimeGrants      []IssuedRealtimeGrant
	realtimeLastPublish map[string]time.Time
	realtimeAccepted    map[string]int64
	auditEvents         []RecordedAuditEvent
	auditSeen           map[string]struct{}
	usageFacts          []RecordedUsageFact
	usageSeen           map[string]struct{}
	s26                 *fakeSteps2To6State
}

// NewFakeCustd creates a new in-memory FakeCustd with an ephemeral RS256 RSA-2048 keypair.
func NewFakeCustd(opts ...Options) *FakeCustd {
	var cfg Options
	if len(opts) > 0 {
		cfg = opts[0]
	}
	key := cfg.PrivateKey
	if key == nil {
		generated, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			panic(fmt.Sprintf("custdtest: generate RSA key: %v", err))
		}
		key = generated
	}
	issuer := strings.TrimRight(strings.TrimSpace(cfg.Issuer), "/")
	if issuer == "" {
		issuer = DefaultIssuer
	}
	envID := strings.TrimSpace(cfg.EnvironmentID)
	if envID == "" {
		envID = DefaultEnvironmentID
	}
	audience := strings.TrimSpace(cfg.Audience)
	if audience == "" {
		audience = DefaultAudience
	}
	companyID := strings.TrimSpace(cfg.CompanyID)
	if companyID == "" {
		companyID = "01950000-0000-7000-8000-000000000010"
	}
	projectID := strings.TrimSpace(cfg.ProjectID)
	if projectID == "" {
		projectID = "01950000-0000-7000-8000-000000000020"
	}
	keyID := strings.TrimSpace(cfg.KeyID)
	if keyID == "" {
		keyID = DefaultKeyID
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	return &FakeCustd{
		issuer:              issuer,
		environmentID:       envID,
		audience:            audience,
		companyID:           companyID,
		projectID:           projectID,
		keyID:               keyID,
		privateKey:          key,
		now:                 nowFn,
		revokedTokens:       make(map[string]string),
		tokenPrincipals:     make(map[string]principalAuthorityKey),
		principalAuthority:  make(map[principalAuthorityKey]custd.AppPrincipalAuthorityDecision),
		filesByOrg:          make(map[string]map[string]*StoredFile),
		filesByIdempotency:  make(map[string]map[string]string),
		downloadGrants:      make(map[string]storedDownloadGrant),
		notificationsByKey:  make(map[string]*SentNotification),
		realtimeLastPublish: make(map[string]time.Time),
		realtimeAccepted:    make(map[string]int64),
		auditSeen:           make(map[string]struct{}),
		usageSeen:           make(map[string]struct{}),
		s26:                 newFakeSteps2To6State(),
	}
}

// StartServer starts a local httptest.Server backed by FakeCustd and switches
// the fake's issuer URL to the server URL unless already started.
func (f *FakeCustd) StartServer() *httptest.Server {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.server == nil {
		f.server = httptest.NewServer(f)
		f.issuer = f.server.URL
	}
	return f.server
}

// Close shuts down the httptest.Server if StartServer was called.
func (f *FakeCustd) Close() {
	f.mu.Lock()
	srv := f.server
	f.server = nil
	f.mu.Unlock()
	if srv != nil {
		srv.Close()
	}
}

// Issuer returns the issuer/base URL served by this FakeCustd.
func (f *FakeCustd) Issuer() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.issuer
}

// EnvironmentID returns the default environment ID configured on this FakeCustd.
func (f *FakeCustd) EnvironmentID() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.environmentID
}

// Audience returns the default application audience configured on this FakeCustd.
func (f *FakeCustd) Audience() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.audience
}

// Client returns a CustdClient wired directly to this FakeCustd via HTTPDoer.
func (f *FakeCustd) Client() *custd.CustdClient {
	return custd.NewClient(&custd.ClientConfig{
		BaseURL:             f.Issuer(),
		APIKey:              "fake-app-server-token",
		EnvironmentID:       f.EnvironmentID(),
		Issuer:              f.Issuer(),
		ApplicationAudience: f.Audience(),
		HTTPClient:          f,
		FlushInterval:       time.Hour,
	})
}

// Verifier returns a custd.ApplicationTokenVerifier wired directly to this FakeCustd's JWKS.
func (f *FakeCustd) Verifier() (*custd.ApplicationTokenVerifier, error) {
	return f.Client().App.Verifier()
}

// Do implements custd.HTTPDoer by dispatching req directly to FakeCustd's HTTP handler.
func (f *FakeCustd) Do(req *http.Request) (*http.Response, error) {
	recorder := httptest.NewRecorder()
	f.ServeHTTP(recorder, req)
	resp := recorder.Result()
	resp.Request = req
	return resp, nil
}

// MintToken signs a real RS256 application access token with FakeCustd's private key
// and registers the principal as authorized unless explicitly overridden.
func (f *FakeCustd) MintToken(principal FakePrincipal) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	now := principal.IssuedAt
	if now.IsZero() {
		now = f.now().UTC()
	}
	expiresIn := principal.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 270 * time.Second
	}
	envID := strings.TrimSpace(principal.EnvironmentID)
	if envID == "" {
		envID = f.environmentID
	}
	audience := strings.TrimSpace(principal.Audience)
	if audience == "" {
		audience = f.audience
	}
	subject := strings.TrimSpace(principal.Subject)
	if subject == "" {
		f.seq++
		subject = fmt.Sprintf("0190f1a2-0000-7000-8000-%012d", f.seq)
	}
	orgID := strings.TrimSpace(principal.OrganisationID)
	if orgID == "" {
		orgID = "01950000-0000-7000-8000-000000000001"
	}
	role := principal.Role
	roles := slices.Clone(principal.Roles)
	if role == "" && len(roles) > 0 {
		role = roles[0]
	}
	if len(roles) == 0 && role != "" {
		roles = []string{role}
	}
	groups := slices.Clone(principal.Groups)
	requiredGroup := deriveAudienceGroup(envID, audience)
	if len(groups) == 0 {
		groups = []string{requiredGroup}
	}

	ext := map[string]any{
		"project_id":               f.projectID,
		"environment_id":           envID,
		"identity_pool_id":         "fake-pool",
		"organisation_id":          orgID,
		"principal_kind":           "application",
		"application_principal_id": subject,
		"provider_issuer":          "fake-directory",
		"provider_subject":         "fake-kratos-" + subject,
		"application_role":         role,
		"application_roles":        roles,
		"permissions":              slices.Clone(principal.Permissions),
		"groups":                   groups,
		"audience":                 []string{audience},
		"scope":                    []string{"openid"},
		"token_purpose":            "application_access",
	}
	claims := map[string]any{
		"iss":       f.issuer,
		"sub":       subject,
		"aud":       []string{audience},
		"exp":       now.Add(expiresIn).Unix(),
		"iat":       now.Unix(),
		"nbf":       now.Unix(),
		"client_id": "custd-app-" + envID + "-" + audience,
		"ext":       ext,
	}
	if principal.ACR != "" {
		claims["acr"] = principal.ACR
		ext["acr"] = principal.ACR
	}
	if len(principal.AMR) > 0 {
		claims["amr"] = slices.Clone(principal.AMR)
		ext["amr"] = slices.Clone(principal.AMR)
	}
	if !principal.AuthTime.IsZero() {
		claims["auth_time"] = principal.AuthTime.Unix()
		ext["auth_time"] = principal.AuthTime.Unix()
	}

	headerBytes, err := json.Marshal(map[string]string{"alg": "RS256", "kid": f.keyID, "typ": "JWT"})
	if err != nil {
		return "", err
	}
	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	signingInput := base64.RawURLEncoding.EncodeToString(headerBytes) + "." + base64.RawURLEncoding.EncodeToString(payloadBytes)
	digest := sha256.Sum256([]byte(signingInput))
	signature, err := rsa.SignPKCS1v15(rand.Reader, f.privateKey, crypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("custdtest: sign token: %w", err)
	}
	token := signingInput + "." + base64.RawURLEncoding.EncodeToString(signature)

	key := principalAuthorityKey{orgID: orgID, principalID: subject}
	f.tokenPrincipals[token] = key
	if _, exists := f.principalAuthority[key]; !exists {
		f.principalAuthority[key] = custd.AppPrincipalAuthorityDecision{
			Authorized: true,
			Reason:     custd.AppPrincipalAuthorityDecisionReasonAuthorized,
		}
	}
	return token, nil
}

// SetPrincipalAuthority configures the authority response for an (organisationID, principalID) pair.
func (f *FakeCustd) SetPrincipalAuthority(orgID, principalID string, decision custd.AppPrincipalAuthorityDecision) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.principalAuthority[principalAuthorityKey{orgID: orgID, principalID: principalID}] = decision
}

// RevokePrincipal marks a principal as unauthorized with the given reason.
func (f *FakeCustd) RevokePrincipal(orgID, principalID string, reason custd.AppPrincipalAuthorityDecisionReason) {
	f.SetPrincipalAuthority(orgID, principalID, custd.AppPrincipalAuthorityDecision{
		Authorized: false,
		Reason:     reason,
	})
}

// RevokeToken marks a specific access token as denied by /oauth/authority-check.
func (f *FakeCustd) RevokeToken(token, reason string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if reason == "" {
		reason = "authority_withdrawn"
	}
	f.revokedTokens[token] = reason
}

// Requests returns a copy of every HTTP request recorded by FakeCustd.
func (f *FakeCustd) Requests() []RecordedRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.requests)
}

// SentNotifications returns all notifications sent through FakeCustd in send order.
func (f *FakeCustd) SentNotifications() []SentNotification {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]SentNotification, 0, len(f.notificationOrder))
	for _, key := range f.notificationOrder {
		if item, ok := f.notificationsByKey[key]; ok {
			out = append(out, *item)
		}
	}
	return out
}

// PublishedChanges returns all realtime change batches published to FakeCustd.
func (f *FakeCustd) PublishedChanges() []PublishedRealtimeBatch {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.realtimeBatches)
}

// RealtimeGrants returns all realtime grants issued by FakeCustd.
func (f *FakeCustd) RealtimeGrants() []IssuedRealtimeGrant {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.realtimeGrants)
}

// AuditEvents returns all application audit events recorded by FakeCustd.
func (f *FakeCustd) AuditEvents() []RecordedAuditEvent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.auditEvents)
}

// UsageFacts returns all application usage facts recorded by FakeCustd.
func (f *FakeCustd) UsageFacts() []RecordedUsageFact {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.usageFacts)
}

// FileContent returns the stored bytes for an organisation's file, if present.
func (f *FakeCustd) FileContent(orgID, fileID string) ([]byte, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	orgFiles := f.filesByOrg[orgID]
	if orgFiles == nil {
		return nil, false
	}
	stored, ok := orgFiles[fileID]
	if !ok {
		return nil, false
	}
	return slices.Clone(stored.Content), true
}

// ServeHTTP dispatches one HTTP request to the in-memory fake routes.
func (f *FakeCustd) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body []byte
	if r.Body != nil {
		var err error
		body, err = io.ReadAll(r.Body)
		if err != nil {
			writeProblem(w, http.StatusBadRequest, "bad_request", "failed to read request body", r.Method, r.URL.Path)
			return
		}
		_ = r.Body.Close()
		r.Body = io.NopCloser(bytes.NewReader(body))
	}

	f.mu.Lock()
	f.requests = append(f.requests, RecordedRequest{
		Method:  r.Method,
		Path:    r.URL.Path,
		RawURL:  r.URL.String(),
		Headers: r.Header.Clone(),
		Body:    slices.Clone(body),
	})
	f.mu.Unlock()

	path := r.URL.Path
	if refusesApplicationUser(path, r.Header.Get("Authorization")) {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "caller token is invalid or withdrawn", r.Method, path)
		return
	}
	switch {
	case r.Method == http.MethodGet && path == "/.well-known/jwks.json":
		f.handleJWKS(w)
	case r.Method == http.MethodPost && path == "/oauth/token":
		writeJSON(w, http.StatusOK, map[string]any{
			"access_token": "fake-app-server-token",
			"token_type":   "Bearer",
			"expires_in":   3600,
		})
	case r.Method == http.MethodPost && path == "/oauth/authority-check":
		f.handleOAuthAuthorityCheck(w, body)
	case strings.HasPrefix(path, "/api/v1/admin/environments/") && strings.HasSuffix(path, "/principal-authority") && r.Method == http.MethodPost:
		f.handlePrincipalAuthority(w, body)
	case strings.HasPrefix(path, "/api/v1/admin/apps/") && strings.HasSuffix(path, "/principal-authority") && r.Method == http.MethodPost:
		f.handlePrincipalAuthority(w, body)
	case strings.HasPrefix(path, "/api/v1/files/"):
		f.handleFiles(w, r, body)
	case strings.HasPrefix(path, "/v1/notifications/environments/"):
		f.handleNotifications(w, r, body)
	case strings.HasPrefix(path, "/api/v1/realtime/environments/"):
		f.handleRealtime(w, r, body)
	case strings.HasPrefix(path, "/api/v1/processing/environments/"):
		f.handleProcessing(w, r, body)
	case (strings.HasPrefix(path, "/api/v1/admin/apps/") || strings.HasPrefix(path, "/api/v1/admin/environments/")) &&
		strings.HasSuffix(path, "/audit-events") && r.Method == http.MethodPost:
		f.handleAuditEvents(w, r, body)
	case (strings.HasPrefix(path, "/api/v1/admin/apps/") || strings.HasPrefix(path, "/api/v1/admin/environments/")) &&
		strings.HasSuffix(path, "/usage") && r.Method == http.MethodPost:
		f.handleUsage(w, r, body)
	case strings.HasPrefix(path, "/api/v1/admin/environments/"):
		f.handleAdminEnvironmentSteps2To5(w, r, body)
	default:
		writeUnsupportedRoute(w, r.Method, path)
	}
}

// refusesApplicationUser mirrors real Custd: an app user's own token is refused
// on routes that only the app server's credential may call.
func refusesApplicationUser(path, authorization string) bool {
	if !strings.HasPrefix(path, "/api/v1/admin/") && !strings.HasPrefix(path, "/v1/notifications/") &&
		!strings.HasPrefix(path, "/api/v1/processing/") {
		return false
	}
	parts := strings.Split(authorization, ".")
	if len(parts) != 3 {
		return false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	var claims struct {
		Extension struct {
			PrincipalKind string `json:"principal_kind"`
		} `json:"ext"`
	}
	return json.Unmarshal(payload, &claims) == nil && claims.Extension.PrincipalKind == "application"
}

func (f *FakeCustd) handleJWKS(w http.ResponseWriter) {
	f.mu.Lock()
	pub := &f.privateKey.PublicKey
	kid := f.keyID
	f.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"keys": []map[string]any{
			{
				"kty": "RSA",
				"kid": kid,
				"use": "sig",
				"alg": "RS256",
				"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
				"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
			},
		},
	})
}

func (f *FakeCustd) handleOAuthAuthorityCheck(w http.ResponseWriter, body []byte) {
	var req custd.ApplicationAuthorityRequest
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.AccessToken) == "" {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "accessToken is required", http.MethodPost, "/oauth/authority-check")
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	if reason, revoked := f.revokedTokens[req.AccessToken]; revoked {
		writeJSON(w, http.StatusOK, custd.ApplicationAuthorityDecision{Authorized: false, Reason: reason})
		return
	}
	if key, ok := f.tokenPrincipals[req.AccessToken]; ok {
		if decision, found := f.principalAuthority[key]; found {
			writeJSON(w, http.StatusOK, custd.ApplicationAuthorityDecision{
				Authorized: decision.Authorized,
				Reason:     string(decision.Reason),
			})
			return
		}
	}
	writeJSON(w, http.StatusOK, custd.ApplicationAuthorityDecision{
		Authorized: false,
		Reason:     custd.AppPrincipalUnknown,
	})
}

func (f *FakeCustd) handlePrincipalAuthority(w http.ResponseWriter, body []byte) {
	var req custd.AppPrincipalAuthorityRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "invalid principal authority payload", http.MethodPost, "/principal-authority")
		return
	}

	f.mu.Lock()
	decision, ok := f.principalAuthority[principalAuthorityKey{orgID: req.OrganisationID, principalID: req.PrincipalID}]
	f.mu.Unlock()
	if !ok {
		decision = custd.AppPrincipalAuthorityDecision{
			Authorized: false,
			Reason:     custd.AppPrincipalAuthorityDecisionReasonUnknownPrincipal,
		}
	}
	writeJSON(w, http.StatusOK, decision)
}

func (f *FakeCustd) handleFiles(w http.ResponseWriter, r *http.Request, body []byte) {
	rel := strings.TrimPrefix(r.URL.Path, "/api/v1/files/")
	parts := splitPath(rel)

	if len(parts) == 2 && parts[0] == "downloads" && r.Method == http.MethodGet {
		f.handleFileDownload(w, parts[1])
		return
	}
	if len(parts) < 3 || parts[0] != "organisations" || parts[2] != "files" {
		writeUnsupportedRoute(w, r.Method, r.URL.Path)
		return
	}

	orgID := parts[1]
	switch {
	case len(parts) == 3 && r.Method == http.MethodPost:
		f.handleFileUpload(w, r, orgID, body)
	case len(parts) == 3 && r.Method == http.MethodGet:
		f.handleFileList(w, r, orgID)
	case len(parts) == 4 && parts[3] == "lookup-idempotency" && r.Method == http.MethodPost:
		f.handleFileLookupIdempotency(w, orgID, body)
	case len(parts) == 4 && r.Method == http.MethodGet:
		f.handleFileGet(w, orgID, parts[3])
	case len(parts) == 4 && r.Method == http.MethodDelete:
		f.handleFileDelete(w, orgID, parts[3])
	case len(parts) == 5 && parts[4] == "grants" && r.Method == http.MethodPost:
		f.handleFileCreateGrant(w, orgID, parts[3], body)
	case len(parts) == 5 && parts[4] == "content" && r.Method == http.MethodPut:
		f.handleFileReplaceContent(w, r, orgID, parts[3], body)
	default:
		writeUnsupportedRoute(w, r.Method, r.URL.Path)
	}
}

func (f *FakeCustd) handleFileUpload(w http.ResponseWriter, r *http.Request, orgID string, body []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()

	idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idemKey != "" {
		if existingID, ok := f.filesByIdempotency[orgID][idemKey]; ok {
			if stored, exists := f.filesByOrg[orgID][existingID]; exists {
				writeJSON(w, http.StatusOK, stored.Record)
				return
			}
		}
	}

	now := f.now().UTC()
	fileID := f.nextUUIDLocked("01950000-0000-7000-8100")
	versionID := f.nextUUIDLocked("01950000-0000-7000-8200")
	sum := sha256.Sum256(body)
	contentType := r.URL.Query().Get("declaredContentType")
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	profile := r.URL.Query().Get("profile")
	if profile == "" {
		profile = "document"
	}
	filename := r.URL.Query().Get("filename")
	if filename == "" {
		filename = "upload.bin"
	}

	record := custd.FileRecord{
		FileID:              fileID,
		CurrentVersionID:    versionID,
		Profile:             profile,
		CreatedBySubject:    "client:fake-app-server",
		CreatedAt:           now,
		UpdatedAt:           now,
		CompanyID:           f.companyID,
		ProjectID:           f.projectID,
		EnvironmentID:       f.environmentID,
		OrganisationID:      orgID,
		OriginalFilename:    filename,
		ByteSize:            int64(len(body)),
		SHA256Hex:           hex.EncodeToString(sum[:]),
		DeclaredContentType: contentType,
		DetectedContentType: contentType,
	}
	if f.filesByOrg[orgID] == nil {
		f.filesByOrg[orgID] = make(map[string]*StoredFile)
	}
	f.filesByOrg[orgID][fileID] = &StoredFile{
		Record:         record,
		Content:        slices.Clone(body),
		IdempotencyKey: idemKey,
	}
	if idemKey != "" {
		if f.filesByIdempotency[orgID] == nil {
			f.filesByIdempotency[orgID] = make(map[string]string)
		}
		f.filesByIdempotency[orgID][idemKey] = fileID
	}
	writeJSON(w, http.StatusCreated, record)
}

func (f *FakeCustd) handleFileReplaceContent(w http.ResponseWriter, r *http.Request, orgID, fileID string, body []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()

	stored, ok := f.filesByOrg[orgID][fileID]
	if !ok {
		writeProblem(w, http.StatusNotFound, "file_not_found", "file not found", r.Method, r.URL.Path)
		return
	}
	sum := sha256.Sum256(body)
	stored.Content = slices.Clone(body)
	stored.Record.ByteSize = int64(len(body))
	stored.Record.SHA256Hex = hex.EncodeToString(sum[:])
	stored.Record.CurrentVersionID = f.nextUUIDLocked("01950000-0000-7000-8200")
	stored.Record.UpdatedAt = f.now().UTC()
	if filename := r.URL.Query().Get("filename"); filename != "" {
		stored.Record.OriginalFilename = filename
	}
	if ct := r.URL.Query().Get("declaredContentType"); ct != "" {
		stored.Record.DeclaredContentType = ct
		stored.Record.DetectedContentType = ct
	}
	writeJSON(w, http.StatusOK, stored.Record)
}

func (f *FakeCustd) handleFileList(w http.ResponseWriter, r *http.Request, orgID string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	profileFilter := r.URL.Query().Get("profile")
	records := make([]custd.FileRecord, 0, len(f.filesByOrg[orgID]))
	for _, stored := range f.filesByOrg[orgID] {
		if profileFilter != "" && stored.Record.Profile != profileFilter {
			continue
		}
		records = append(records, stored.Record)
	}
	slices.SortFunc(records, func(a, b custd.FileRecord) int {
		return strings.Compare(a.FileID, b.FileID)
	})
	total := int64(len(records))
	offset := parseQueryInt(r.URL.Query().Get("offset"))
	limit := parseQueryInt(r.URL.Query().Get("limit"))
	if offset > 0 {
		if offset >= len(records) {
			records = []custd.FileRecord{}
		} else {
			records = records[offset:]
		}
	}
	if limit > 0 && limit < len(records) {
		records = records[:limit]
	}
	writeJSON(w, http.StatusOK, custd.ListFilesResponse{Files: records, Total: total})
}

func (f *FakeCustd) handleFileLookupIdempotency(w http.ResponseWriter, orgID string, body []byte) {
	var req custd.LookupIdempotencyKeysRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "invalid lookup payload", http.MethodPost, "/lookup-idempotency")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	matches := make([]custd.IdempotencyFileMatch, 0)
	for _, key := range req.Keys {
		if fileID, ok := f.filesByIdempotency[orgID][key]; ok {
			if stored, exists := f.filesByOrg[orgID][fileID]; exists {
				matches = append(matches, custd.IdempotencyFileMatch{
					IdempotencyKey: key,
					File:           stored.Record,
				})
			}
		}
	}
	writeJSON(w, http.StatusOK, custd.LookupIdempotencyKeysResponse{Matches: matches})
}

func (f *FakeCustd) handleFileGet(w http.ResponseWriter, orgID, fileID string) {
	f.mu.Lock()
	stored, ok := f.filesByOrg[orgID][fileID]
	f.mu.Unlock()
	if !ok {
		writeProblem(w, http.StatusNotFound, "file_not_found", "file not found", http.MethodGet, "/api/v1/files/organisations/"+orgID+"/files/"+fileID)
		return
	}
	writeJSON(w, http.StatusOK, stored.Record)
}

func (f *FakeCustd) handleFileDelete(w http.ResponseWriter, orgID, fileID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	stored, ok := f.filesByOrg[orgID][fileID]
	if !ok {
		writeProblem(w, http.StatusNotFound, "file_not_found", "file not found", http.MethodDelete, "/api/v1/files/organisations/"+orgID+"/files/"+fileID)
		return
	}
	if stored.IdempotencyKey != "" {
		delete(f.filesByIdempotency[orgID], stored.IdempotencyKey)
	}
	delete(f.filesByOrg[orgID], fileID)
	w.WriteHeader(http.StatusNoContent)
}

func (f *FakeCustd) handleFileCreateGrant(w http.ResponseWriter, orgID, fileID string, body []byte) {
	var req custd.CreateDownloadGrantRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "invalid grant payload", http.MethodPost, "/grants")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.filesByOrg[orgID][fileID]; !ok {
		writeProblem(w, http.StatusNotFound, "file_not_found", "file not found", http.MethodPost, "/grants")
		return
	}
	ttl := req.TTLSeconds
	if ttl <= 0 {
		ttl = 300
	}
	disposition := req.Disposition
	if disposition == "" {
		disposition = "attachment"
	}
	f.seq++
	token := fmt.Sprintf("fake-grant-%d", f.seq)
	expiresAt := f.now().UTC().Add(time.Duration(ttl) * time.Second)
	f.downloadGrants[token] = storedDownloadGrant{
		orgID:       orgID,
		fileID:      fileID,
		disposition: disposition,
		expiresAt:   expiresAt,
	}
	writeJSON(w, http.StatusCreated, custd.FileDownloadGrant{
		GrantToken:  token,
		DownloadURL: "/api/v1/files/downloads/" + token,
		Disposition: disposition,
		ExpiresAt:   expiresAt,
	})
}

func (f *FakeCustd) handleFileDownload(w http.ResponseWriter, grantToken string) {
	f.mu.Lock()
	grant, ok := f.downloadGrants[grantToken]
	var stored *StoredFile
	if ok {
		stored = f.filesByOrg[grant.orgID][grant.fileID]
	}
	f.mu.Unlock()

	if !ok || stored == nil {
		writeProblem(w, http.StatusNotFound, "grant_not_found", "download grant not found", http.MethodGet, "/api/v1/files/downloads/"+grantToken)
		return
	}
	w.Header().Set("Content-Type", stored.Record.DetectedContentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(grant.disposition, map[string]string{"filename": stored.Record.OriginalFilename}))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(stored.Content)
}

func (f *FakeCustd) handleNotifications(w http.ResponseWriter, r *http.Request, body []byte) {
	rel := strings.TrimPrefix(r.URL.Path, "/v1/notifications/environments/")
	parts := splitPath(rel)
	if len(parts) < 2 {
		writeUnsupportedRoute(w, r.Method, r.URL.Path)
		return
	}
	envID := parts[0]
	switch {
	case len(parts) == 2 && parts[1] == "send" && r.Method == http.MethodPost:
		f.handleNotificationSend(w, envID, body)
	case len(parts) == 2 && parts[1] == "cancel" && r.Method == http.MethodPost:
		f.handleNotificationCancel(w, envID, body)
	case len(parts) == 3 && parts[1] == "deliveries" && r.Method == http.MethodGet:
		f.handleNotificationStatus(w, envID, parts[2])
	case len(parts) == 2 && parts[1] == "captured-messages" && r.Method == http.MethodGet:
		f.handleCapturedMessagesList(w, envID)
	case len(parts) == 2 && parts[1] == "captured-messages" && r.Method == http.MethodDelete:
		f.handleCapturedMessagesClear(w, envID)
	case len(parts) == 3 && parts[1] == "captured-messages" && r.Method == http.MethodGet:
		f.handleCapturedMessageGet(w, envID, parts[2])
	default:
		f.handleNotificationsSteps3To4(w, r, envID, parts, body)
	}
}

func (f *FakeCustd) handleCapturedMessagesList(w http.ResponseWriter, envID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	msgs := make([]custd.CapturedMessage, 0, len(f.notificationOrder))
	for _, key := range f.notificationOrder {
		rec := f.notificationsByKey[key]
		if rec == nil || rec.AppSlug != envID {
			continue
		}
		msgs = append(msgs, fakeCapturedMessage(rec))
	}
	writeJSON(w, http.StatusOK, custd.ListCapturedMessagesResponse{Messages: msgs})
}

func (f *FakeCustd) handleCapturedMessageGet(w http.ResponseWriter, envID, messageID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, key := range f.notificationOrder {
		rec := f.notificationsByKey[key]
		if rec != nil && rec.AppSlug == envID && rec.MessageUUID == messageID {
			writeJSON(w, http.StatusOK, fakeCapturedMessage(rec))
			return
		}
	}
	writeProblem(w, http.StatusNotFound, "captured_message_not_found", "captured message not found", http.MethodGet, "/v1/notifications/environments/"+envID+"/captured-messages/"+messageID)
}

func (f *FakeCustd) handleCapturedMessagesClear(w http.ResponseWriter, envID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	deleted := int64(0)
	kept := make([]string, 0, len(f.notificationOrder))
	for _, key := range f.notificationOrder {
		rec := f.notificationsByKey[key]
		if rec != nil && rec.AppSlug == envID {
			delete(f.notificationsByKey, key)
			deleted++
			continue
		}
		kept = append(kept, key)
	}
	f.notificationOrder = kept
	writeJSON(w, http.StatusOK, custd.ClearCapturedMessagesResult{DeletedCount: deleted})
}

func fakeCapturedMessage(rec *SentNotification) custd.CapturedMessage {
	recipient := rec.RecipientEmail
	if recipient == "" {
		recipient = rec.RecipientPhone
	}
	return custd.CapturedMessage{
		ID:            rec.MessageUUID,
		EnvironmentID: rec.AppSlug,
		Channel:       rec.Channel,
		Recipient:     recipient,
		TemplateKey:   rec.TemplateKey,
		SourceKey:     rec.SourceKey,
		CreatedAt:     rec.CreatedAt,
		ExpiresAt:     rec.CreatedAt.Add(24 * time.Hour),
	}
}

func (f *FakeCustd) handleNotificationSend(w http.ResponseWriter, envID string, body []byte) {
	var req custd.SendAppNotificationRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "invalid notification send payload", http.MethodPost, "/v1/notifications/environments/"+envID+"/send")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	now := f.now().UTC()
	channel := "email"
	if strings.TrimSpace(req.RecipientPhone) != "" && strings.TrimSpace(req.RecipientEmail) == "" {
		channel = "sms"
	}
	state := "sent"
	if req.ScheduledAt != nil {
		state = "scheduled"
	}
	version := int64(1)
	if req.Version != nil && *req.Version > 0 {
		version = *req.Version
	}
	msgUUID := f.nextUUIDLocked("01950000-0000-7000-8300")
	delUUID := f.nextUUIDLocked("01950000-0000-7000-8400")
	storeKey := envID + ":" + req.SourceKey

	record := &SentNotification{
		AppSlug:        envID,
		SourceKey:      req.SourceKey,
		MessageUUID:    msgUUID,
		DeliveryUUID:   delUUID,
		Channel:        channel,
		TemplateKey:    req.TemplateKey,
		TemplateVer:    version,
		RecipientEmail: req.RecipientEmail,
		RecipientPhone: req.RecipientPhone,
		Variables:      req.Variables,
		State:          state,
		ScheduledAt:    req.ScheduledAt,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if _, existed := f.notificationsByKey[storeKey]; !existed {
		f.notificationOrder = append(f.notificationOrder, storeKey)
	}
	f.notificationsByKey[storeKey] = record

	writeJSON(w, http.StatusAccepted, custd.AppNotificationSendResult{
		MessageUUID:     msgUUID,
		DeliveryUUID:    delUUID,
		SourceKey:       req.SourceKey,
		Channel:         channel,
		TemplateKey:     req.TemplateKey,
		TemplateVersion: version,
		State:           state,
		ScheduledAt:     req.ScheduledAt,
	})
}

func (f *FakeCustd) handleNotificationStatus(w http.ResponseWriter, envID, sourceKey string) {
	f.mu.Lock()
	record, ok := f.notificationsByKey[envID+":"+sourceKey]
	f.mu.Unlock()
	if !ok {
		writeProblem(w, http.StatusNotFound, "notification_not_found", "notification not found", http.MethodGet, "/v1/notifications/environments/"+envID+"/deliveries/"+sourceKey)
		return
	}
	attempts := int64(0)
	var sentAt *time.Time
	if record.State == "sent" {
		attempts = 1
		ts := record.CreatedAt
		sentAt = &ts
	}
	writeJSON(w, http.StatusOK, custd.AppNotificationDeliveryStatus{
		MessageUUID:   record.MessageUUID,
		DeliveryUUID:  record.DeliveryUUID,
		SourceKey:     record.SourceKey,
		EnvironmentID: record.AppSlug,
		Channel:       record.Channel,
		State:         record.State,
		AttemptCount:  attempts,
		CreatedAt:     record.CreatedAt,
		UpdatedAt:     record.UpdatedAt,
		ScheduledAt:   record.ScheduledAt,
		CancelledAt:   record.CancelledAt,
		SentAt:        sentAt,
	})
}

func (f *FakeCustd) handleNotificationCancel(w http.ResponseWriter, envID string, body []byte) {
	var req custd.CancelAppNotificationRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "invalid cancel payload", http.MethodPost, "/v1/notifications/environments/"+envID+"/cancel")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	record, ok := f.notificationsByKey[envID+":"+req.SourceKey]
	if !ok {
		writeProblem(w, http.StatusNotFound, "notification_not_found", "notification not found", http.MethodPost, "/v1/notifications/environments/"+envID+"/cancel")
		return
	}
	now := f.now().UTC()
	record.State = "cancelled"
	record.CancelledAt = &now
	record.UpdatedAt = now
	writeJSON(w, http.StatusOK, custd.AppNotificationCancelResult{
		MessageUUID:  record.MessageUUID,
		DeliveryUUID: record.DeliveryUUID,
		SourceKey:    record.SourceKey,
		State:        record.State,
		CancelledAt:  now,
	})
}

func (f *FakeCustd) handleProcessing(w http.ResponseWriter, r *http.Request, body []byte) {
	rel := strings.TrimPrefix(r.URL.Path, "/api/v1/processing/environments/")
	parts := splitPath(rel)
	if len(parts) == 2 && parts[1] == "status" && r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, custd.AppProcessingStatus{
			EnvironmentID: parts[0],
			Status:        "ready",
			WorkerCount:   1,
		})
		return
	}
	f.handleProcessingStep6(w, r, parts, body)
}

func (f *FakeCustd) handleRealtime(w http.ResponseWriter, r *http.Request, body []byte) {
	rel := strings.TrimPrefix(r.URL.Path, "/api/v1/realtime/environments/")
	parts := splitPath(rel)
	if len(parts) != 2 {
		writeUnsupportedRoute(w, r.Method, r.URL.Path)
		return
	}
	slug, action := parts[0], parts[1]
	switch {
	case action == "changes" && r.Method == http.MethodPost:
		var batch custd.AppRealtimePublishBatch
		if err := json.Unmarshal(body, &batch); err != nil {
			writeProblem(w, http.StatusBadRequest, "invalid_request", "invalid realtime batch", r.Method, r.URL.Path)
			return
		}
		f.mu.Lock()
		now := f.now().UTC()
		f.realtimeBatches = append(f.realtimeBatches, PublishedRealtimeBatch{
			AppSlug:     slug,
			Changes:     slices.Clone(batch.Changes),
			PublishedAt: now,
		})
		f.realtimeLastPublish[slug] = now
		f.realtimeAccepted[slug] += int64(len(batch.Changes))
		f.mu.Unlock()
		writeJSON(w, http.StatusAccepted, custd.AppRealtimePublishResult{Accepted: len(batch.Changes)})

	case action == "grants" && r.Method == http.MethodPost:
		var req custd.AppRealtimeGrantRequest
		if err := json.Unmarshal(body, &req); err != nil {
			writeProblem(w, http.StatusBadRequest, "invalid_request", "invalid realtime grant request", r.Method, r.URL.Path)
			return
		}
		ttl := req.TTLSeconds
		if ttl <= 0 {
			ttl = 300
		}
		f.mu.Lock()
		f.seq++
		token := fmt.Sprintf("v1.fake-realtime-grant-%d", f.seq)
		expiresAt := f.now().UTC().Add(time.Duration(ttl) * time.Second)
		f.realtimeGrants = append(f.realtimeGrants, IssuedRealtimeGrant{
			AppSlug:   slug,
			Channels:  slices.Clone(req.Channels),
			Token:     token,
			ExpiresAt: expiresAt,
		})
		f.mu.Unlock()
		writeJSON(w, http.StatusCreated, custd.AppRealtimeGrant{Token: token, ExpiresAt: expiresAt})

	case action == "status" && r.Method == http.MethodGet:
		f.mu.Lock()
		accepted := f.realtimeAccepted[slug]
		lastPub, hasPub := f.realtimeLastPublish[slug]
		f.mu.Unlock()
		state := custd.AppRealtimeStateIdle
		var lastPubPtr *time.Time
		if hasPub {
			state = custd.AppRealtimeStateLive
			ts := lastPub
			lastPubPtr = &ts
		}
		writeJSON(w, http.StatusOK, custd.AppRealtimeStatus{
			State:           state,
			LastPublishedAt: lastPubPtr,
			Accepted:        custd.AppRealtimeWindowCounts{LastHour: accepted, Last24Hours: accepted},
			RateLimited:     custd.AppRealtimeWindowCounts{},
			Refused:         custd.AppRealtimeWindowCounts{},
			Connections:     0,
			Subscriptions:   0,
			Limits: custd.AppRealtimeLimits{
				ChangesPerBatch:         100,
				PublishRatePerApp:       20,
				PublishBurstPerApp:      40,
				PublishRatePerTenant:    200,
				GrantRatePerApp:         50,
				ChannelsPerGrant:        16,
				MinGrantTTLSeconds:      60,
				MaxGrantTTLSeconds:      900,
				MaxChannelSubscriptions: 1000,
			},
		})

	default:
		writeUnsupportedRoute(w, r.Method, r.URL.Path)
	}
}

func (f *FakeCustd) handleAuditEvents(w http.ResponseWriter, r *http.Request, body []byte) {
	var batch custd.AppAuditEventBatch
	if err := json.Unmarshal(body, &batch); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "invalid audit batch", r.Method, r.URL.Path)
		return
	}
	scope := extractScopeSegment(r.URL.Path)
	f.mu.Lock()
	var recorded, duplicates int64
	for _, ev := range batch.Events {
		key := scope + ":" + ev.EventID
		if _, seen := f.auditSeen[key]; seen {
			duplicates++
			continue
		}
		f.auditSeen[key] = struct{}{}
		f.auditEvents = append(f.auditEvents, RecordedAuditEvent{Scope: scope, Event: ev})
		recorded++
	}
	f.mu.Unlock()
	writeJSON(w, http.StatusOK, custd.AppWriteResult{Recorded: recorded, Duplicates: duplicates})
}

func (f *FakeCustd) handleUsage(w http.ResponseWriter, r *http.Request, body []byte) {
	var batch custd.AppUsageBatch
	if err := json.Unmarshal(body, &batch); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "invalid usage batch", r.Method, r.URL.Path)
		return
	}
	scope := extractScopeSegment(r.URL.Path)
	f.mu.Lock()
	var recorded, duplicates int64
	for _, fact := range batch.Facts {
		key := fmt.Sprintf("%s:%d", scope, fact.Sequence)
		if _, seen := f.usageSeen[key]; seen {
			duplicates++
			continue
		}
		f.usageSeen[key] = struct{}{}
		f.usageFacts = append(f.usageFacts, RecordedUsageFact{Scope: scope, Fact: fact})
		recorded++
	}
	f.mu.Unlock()
	writeJSON(w, http.StatusOK, custd.AppWriteResult{Recorded: recorded, Duplicates: duplicates})
}

func (f *FakeCustd) nextUUIDLocked(prefix string) string {
	f.seq++
	return fmt.Sprintf("%s-%012d", prefix, f.seq)
}

func deriveAudienceGroup(environmentID, audience string) string {
	slug := audience
	if len(audience) > 48 {
		sum := sha256.Sum256([]byte(audience))
		slug = strings.Trim(audience[:48], "-") + "-" + hex.EncodeToString(sum[:4])
	}
	return "custd-group-" + strings.ToLower(environmentID) + "-" + slug
}

func splitPath(rel string) []string {
	trimmed := strings.Trim(rel, "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}

func extractScopeSegment(path string) string {
	parts := splitPath(path)
	if len(parts) >= 2 {
		return parts[len(parts)-2]
	}
	return ""
}

func parseQueryInt(raw string) int {
	if raw == "" {
		return 0
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeUnsupportedRoute(w http.ResponseWriter, method, path string) {
	writeProblem(
		w,
		http.StatusNotFound,
		UnsupportedRouteCode,
		fmt.Sprintf("FakeCustd does not implement %s %s", method, path),
		method,
		path,
	)
}

func writeProblem(w http.ResponseWriter, status int, code, detail, method, path string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type":   "https://custd.com/problems/" + code,
		"title":  "Unsupported fake Custd route",
		"status": status,
		"code":   code,
		"detail": detail,
		"method": method,
		"path":   path,
	})
}
