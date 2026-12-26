package custd

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

const nativeTestClientID = "custd-app-env-app-native"

func nativeSignInTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	var server *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		writeTestJSON(w, map[string]string{
			"issuer":                        server.URL,
			"authorization_endpoint":        server.URL + "/oauth2/auth",
			"token_endpoint":                server.URL + "/oauth2/token",
			"device_authorization_endpoint": server.URL + "/oauth2/device/auth",
		})
	})
	mux.HandleFunc("/oauth2/device/auth", func(w http.ResponseWriter, _ *http.Request) {
		writeTestJSON(w, map[string]any{
			"device_code": "dc-1", "user_code": "ABCD1234",
			"verification_uri": server.URL + "/device", "expires_in": 600, "interval": 0,
		})
	})
	mux.HandleFunc("/oauth2/token", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		access := "at-" + r.Form.Get("grant_type")
		if r.Form.Get("grant_type") == "refresh_token" {
			access = "at-refreshed"
		}
		writeTestJSON(w, map[string]any{
			"access_token": access, "refresh_token": "rt-new", "token_type": "bearer", "expires_in": 3600,
		})
	})
	server = httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func writeTestJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

func nativeRegistration(issuer string) *AppDiscoveryNativeSignIn {
	return &AppDiscoveryNativeSignIn{
		Issuer:                issuer,
		AuthorizationEndpoint: issuer + "/oauth2/auth",
		TokenEndpoint:         issuer + "/oauth2/token",
		DeviceEndpoint:        issuer + "/oauth2/device/auth",
		ClientID:              nativeTestClientID,
		Audience:              "app-native",
		RedirectURIs:          []string{"http://localhost/callback"},
	}
}

func TestNativeSignInRefreshesStoredCredentialWithoutBrowser(t *testing.T) {
	server := nativeSignInTestServer(t)
	store := &MemoryNativeTokenStore{}
	if err := store.Save(nativeTestClientID, &NativeStoredTokens{
		AccessToken: "stale", RefreshToken: "rt-old", ExpiresAt: 0,
	}); err != nil {
		t.Fatal(err)
	}
	session := NewNativeSignIn(nativeRegistration(server.URL), store)
	access, err := session.SignIn(context.Background(), func(string) {
		t.Error("browser must not open when a refresh works")
	})
	if err != nil || access != "at-refreshed" {
		t.Fatalf("sign in = %q, %v", access, err)
	}
	stored, err := store.Load(nativeTestClientID)
	if err != nil || stored == nil || stored.RefreshToken != "rt-new" {
		t.Fatalf("stored = %+v, %v", stored, err)
	}
}

func TestNativeSignInBrowserLoopbackFlow(t *testing.T) {
	server := nativeSignInTestServer(t)
	store := &MemoryNativeTokenStore{}
	session := NewNativeSignIn(nativeRegistration(server.URL), store)
	announcedCh := make(chan string, 1)
	var once sync.Once
	page := make(chan string, 1)
	go func() {
		defer close(page)
		announced := <-announcedCh
		parsed, err := url.Parse(announced)
		if err != nil {
			t.Errorf("authorization URL: %v", err)
			return
		}
		if parsed.Query().Get("code_challenge") == "" {
			t.Errorf("authorization URL has no PKCE challenge: %s", announced)
		}
		callback := parsed.Query().Get("redirect_uri") + "?code=code-1&state=" + parsed.Query().Get("state")
		response, err := http.Get(callback)
		if err != nil {
			t.Errorf("callback get: %v", err)
			return
		}
		defer response.Body.Close()
		body, _ := io.ReadAll(response.Body)
		page <- string(body)
	}()
	access, err := session.SignIn(context.Background(), func(authorizationURL string) {
		once.Do(func() {
			announcedCh <- authorizationURL
		})
	})
	if err != nil {
		t.Fatalf("browser sign in: %v", err)
	}
	if got := <-page; !strings.Contains(got, "Signed in") {
		t.Fatalf("browser page = %q, want the signed-in page", got)
	}
	if access != "at-authorization_code" {
		t.Fatalf("access = %q", access)
	}
	if signedIn, err := session.IsSignedIn(); err != nil || !signedIn {
		t.Fatalf("signed in = %v, %v", signedIn, err)
	}
}

func TestNativeSignInDeviceFlowStoresToken(t *testing.T) {
	server := nativeSignInTestServer(t)
	store := &MemoryNativeTokenStore{}
	session := NewNativeSignIn(nativeRegistration(server.URL), store)
	var instructions NativeDeviceInstructions
	access, err := session.SignInDevice(context.Background(), func(got NativeDeviceInstructions) {
		instructions = got
	})
	if err != nil {
		t.Fatalf("device sign in: %v", err)
	}
	if instructions.UserCode != "ABCD1234" || access != "at-urn:ietf:params:oauth:grant-type:device_code" {
		t.Fatalf("instructions=%+v access=%q", instructions, access)
	}
}

func TestNativeSignInAccessTokenRefreshAndSignOut(t *testing.T) {
	server := nativeSignInTestServer(t)
	store := &MemoryNativeTokenStore{}
	now := time.Now()
	if err := store.Save(nativeTestClientID, &NativeStoredTokens{
		AccessToken: "fresh", RefreshToken: "rt-1", ExpiresAt: now.Add(time.Hour).Unix(),
	}); err != nil {
		t.Fatal(err)
	}
	session := NewNativeSignIn(nativeRegistration(server.URL), store)
	if access, err := session.AccessToken(context.Background()); err != nil || access != "fresh" {
		t.Fatalf("fresh access = %q, %v", access, err)
	}
	if err := store.Save(nativeTestClientID, &NativeStoredTokens{
		AccessToken: "expiring", RefreshToken: "rt-1", ExpiresAt: now.Add(10 * time.Second).Unix(),
	}); err != nil {
		t.Fatal(err)
	}
	if access, err := session.AccessToken(context.Background()); err != nil || access != "at-refreshed" {
		t.Fatalf("refreshed access = %q, %v", access, err)
	}
	if err := session.SignOut(); err != nil {
		t.Fatalf("sign out: %v", err)
	}
	if _, err := session.AccessToken(context.Background()); err == nil {
		t.Fatal("access token after sign-out accepted")
	}
}

func TestOpenNativeSignInReadsDiscovery(t *testing.T) {
	var server *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/custd.json", func(w http.ResponseWriter, _ *http.Request) {
		writeTestJSON(w, map[string]any{
			"apiBaseUrl": "https://api.custd.test", "host": "app.apps.custd.test",
			"siteUuid": "s-1", "browserKey": "site_pk_x", "environment": "prod",
			"nativeSignIn": map[string]any{
				"issuer": server.URL, "authorizationEndpoint": server.URL + "/oauth2/auth",
				"tokenEndpoint": server.URL + "/oauth2/token", "clientId": nativeTestClientID,
				"audience": "app-native", "redirectUris": []string{"http://localhost/callback"},
				"customScheme": "donewhen",
			},
		})
	})
	server = httptest.NewServer(mux)
	t.Cleanup(server.Close)
	session, err := OpenNativeSignInWithStore(context.Background(), server.URL, &MemoryNativeTokenStore{})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if session.Registration().ClientID != nativeTestClientID || session.Registration().CustomScheme != "donewhen" {
		t.Fatalf("registration = %+v", session.Registration())
	}
}

func TestClientReleaseOperationsSendTheirRoutes(t *testing.T) {
	const base = "http://localhost:8080/api/v1/admin/auth-projects/project-1/environments/environment-1/client-releases"
	options := AuthProjectRequestOptions{OwningUserUUID: authProjectOwningUser}
	tests := []struct {
		name   string
		body   string
		call   func(*AuthProjectAdminClient) error
		method string
		url    string
	}{
		{
			name: "list", body: `{"releases":[{"releaseId":"r1","version":"1.4.2","state":"verified","fileCount":1,"totalBytes":3,"createdAt":"2026-12-12T00:00:00Z"}]}`,
			call: func(c *AuthProjectAdminClient) error {
				list, err := c.ListClientReleases(context.Background(), "project-1", "environment-1", 5, options)
				if err == nil && (len(list.Releases) != 1 || list.Releases[0].Version != "1.4.2") {
					t.Fatalf("list = %+v", list)
				}
				return err
			},
			method: http.MethodGet, url: base + "?limit=5",
		},
		{
			name: "create", body: `{"releaseId":"r1","version":"1.4.2","state":"pending"}`,
			call: func(c *AuthProjectAdminClient) error {
				_, err := c.CreateClientRelease(context.Background(), "project-1", "environment-1", CreateClientReleaseRequest{
					Version: "1.4.2",
					Files:   []ClientReleaseFile{{OS: "macos", Arch: "arm64", Name: "App.dmg", SHA256: "ab", Size: 3}},
				}, options)
				return err
			},
			method: http.MethodPost, url: base,
		},
		{
			name: "upload", body: `{"os":"macos","arch":"arm64","name":"App.dmg","size":3,"sha256":"ab"}`,
			call: func(c *AuthProjectAdminClient) error {
				_, err := c.UploadClientReleaseFile(context.Background(), "project-1", "environment-1", "r1", "macos", "arm64", "App.dmg", []byte("abc"), options)
				return err
			},
			method: http.MethodPost, url: base + "/r1/files/macos/arm64/App.dmg",
		},
		{
			name: "verify", body: `{"releaseId":"r1","state":"verified"}`,
			call: func(c *AuthProjectAdminClient) error {
				_, err := c.VerifyClientRelease(context.Background(), "project-1", "environment-1", "r1", options)
				return err
			},
			method: http.MethodPost, url: base + "/r1/verify",
		},
		{
			name: "withdraw", body: `{"releaseId":"r1","state":"withdrawn"}`,
			call: func(c *AuthProjectAdminClient) error {
				_, err := c.WithdrawClientRelease(context.Background(), "project-1", "environment-1", "r1", options)
				return err
			},
			method: http.MethodPost, url: base + "/r1/withdraw",
		},
		{
			name: "native-sign-in", body: `{"slug":"done-when"}`,
			call: func(c *AuthProjectAdminClient) error {
				_, err := c.SetAppNativeSignIn(context.Background(), "done-when", AppNativeSignInRequest{
					Enabled: new(true), CustomScheme: "donewhen", ExpectedRevision: 3,
				}, AuthProjectRequestOptions{OwningUserUUID: authProjectOwningUser, IdempotencyKey: "native-sign-in-1"})
				return err
			},
			method: http.MethodPost, url: "http://localhost:8080/api/v1/admin/apps/done-when/native-sign-in",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			doer := newCaptureDoer(http.StatusOK, tc.body)
			client := newAdminTestClient(t, doer, "http://localhost:8080")
			if err := tc.call(client.Admin.AuthProjects); err != nil {
				t.Fatalf("call: %v", err)
			}
			req := doer.requests[0]
			if req.Method != tc.method || req.URL != tc.url {
				t.Fatalf("request = %s %s, want %s %s", req.Method, req.URL, tc.method, tc.url)
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestNativeSignInRefreshPreservesTokensOnTransientErrors(t *testing.T) {
	t.Run("network failure", func(t *testing.T) {
		store := &MemoryNativeTokenStore{}
		if err := store.Save(nativeTestClientID, &NativeStoredTokens{
			AccessToken: "expiring", RefreshToken: "rt-1", ExpiresAt: time.Now().Add(-time.Minute).Unix(),
		}); err != nil {
			t.Fatal(err)
		}
		session := NewNativeSignIn(nativeRegistration("https://auth.custd.test"), store)
		session.HTTPClient = &http.Client{
			Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return nil, errors.New("dial tcp: connection refused")
			}),
		}

		if _, err := session.AccessToken(context.Background()); err == nil {
			t.Fatal("AccessToken should fail on network error")
		}
		stored, err := store.Load(nativeTestClientID)
		if err != nil || stored == nil || stored.RefreshToken != "rt-1" {
			t.Fatalf("stored after AccessToken network error = %+v, %v", stored, err)
		}

		if _, err := session.SignIn(context.Background(), func(string) {
			t.Error("browser must not open on transient network error")
		}); err == nil {
			t.Fatal("SignIn should fail on network error")
		}
		stored, err = store.Load(nativeTestClientID)
		if err != nil || stored == nil || stored.RefreshToken != "rt-1" {
			t.Fatalf("stored after SignIn network error = %+v, %v", stored, err)
		}
	})

	for _, tc := range []struct {
		name string
		body string
	}{
		{name: "http 503", body: `{"error":"temporarily_unavailable"}`},
		{name: "http 503 with invalid_grant body", body: `{"error":"invalid_grant"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = io.WriteString(w, tc.body)
			}))
			t.Cleanup(server.Close)

			store := &MemoryNativeTokenStore{}
			if err := store.Save(nativeTestClientID, &NativeStoredTokens{
				AccessToken: "expiring", RefreshToken: "rt-1", ExpiresAt: time.Now().Add(-time.Minute).Unix(),
			}); err != nil {
				t.Fatal(err)
			}
			session := NewNativeSignIn(nativeRegistration(server.URL), store)

			if _, err := session.AccessToken(context.Background()); err == nil {
				t.Fatal("AccessToken should fail on 503")
			}
			stored, err := store.Load(nativeTestClientID)
			if err != nil || stored == nil || stored.RefreshToken != "rt-1" {
				t.Fatalf("stored after AccessToken 503 = %+v, %v", stored, err)
			}

			if _, err := session.SignIn(context.Background(), func(string) {
				t.Error("browser must not open on 503")
			}); err == nil {
				t.Fatal("SignIn should fail on 503")
			}
			stored, err = store.Load(nativeTestClientID)
			if err != nil || stored == nil || stored.RefreshToken != "rt-1" {
				t.Fatalf("stored after SignIn 503 = %+v, %v", stored, err)
			}
		})
	}
}

func TestNativeSignInRefreshClearsTokensOnInvalidGrant(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":"invalid_grant"}`)
	}))
	t.Cleanup(server.Close)

	store := &MemoryNativeTokenStore{}
	if err := store.Save(nativeTestClientID, &NativeStoredTokens{
		AccessToken: "expiring", RefreshToken: "rt-1", ExpiresAt: time.Now().Add(-time.Minute).Unix(),
	}); err != nil {
		t.Fatal(err)
	}
	session := NewNativeSignIn(nativeRegistration(server.URL), store)

	if _, err := session.AccessToken(context.Background()); err == nil {
		t.Fatal("AccessToken should fail on invalid_grant")
	}
	stored, err := store.Load(nativeTestClientID)
	if err != nil || stored != nil {
		t.Fatalf("stored after invalid_grant = %+v, %v; want nil", stored, err)
	}
}

func TestNativeSignInRefreshReloadsBeforeClearingOnInvalidGrant(t *testing.T) {
	t.Run("concurrently rotated refresh token", func(t *testing.T) {
		store := &MemoryNativeTokenStore{}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if err := store.Save(nativeTestClientID, &NativeStoredTokens{
				AccessToken:  "at-from-peer",
				RefreshToken: "rt-2",
				ExpiresAt:    time.Now().Add(time.Hour).Unix(),
			}); err != nil {
				t.Errorf("peer save: %v", err)
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid_grant"}`)
		}))
		t.Cleanup(server.Close)

		if err := store.Save(nativeTestClientID, &NativeStoredTokens{
			AccessToken: "expiring", RefreshToken: "rt-1", ExpiresAt: time.Now().Add(-time.Minute).Unix(),
		}); err != nil {
			t.Fatal(err)
		}
		session := NewNativeSignIn(nativeRegistration(server.URL), store)

		access, err := session.AccessToken(context.Background())
		if err != nil || access != "at-from-peer" {
			t.Fatalf("AccessToken = %q, %v; want at-from-peer", access, err)
		}
		stored, err := store.Load(nativeTestClientID)
		if err != nil || stored == nil || stored.AccessToken != "at-from-peer" || stored.RefreshToken != "rt-2" {
			t.Fatalf("stored = %+v, %v", stored, err)
		}

		// Reset to expiring rt-1 and verify SignIn also returns the peer-rotated token without opening a browser.
		if err := store.Save(nativeTestClientID, &NativeStoredTokens{
			AccessToken: "expiring", RefreshToken: "rt-1", ExpiresAt: time.Now().Add(-time.Minute).Unix(),
		}); err != nil {
			t.Fatal(err)
		}
		access, err = session.SignIn(context.Background(), func(string) {
			t.Error("browser must not open when a peer already rotated the refresh token")
		})
		if err != nil || access != "at-from-peer" {
			t.Fatalf("SignIn = %q, %v; want at-from-peer", access, err)
		}
		stored, err = store.Load(nativeTestClientID)
		if err != nil || stored == nil || stored.RefreshToken != "rt-2" {
			t.Fatalf("stored after SignIn = %+v, %v", stored, err)
		}
	})

	t.Run("concurrently refreshed valid token beyond expiry margin", func(t *testing.T) {
		store := &MemoryNativeTokenStore{}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if err := store.Save(nativeTestClientID, &NativeStoredTokens{
				AccessToken:  "at-fresh-same-rt",
				RefreshToken: "rt-1",
				ExpiresAt:    time.Now().Add(time.Hour).Unix(),
			}); err != nil {
				t.Errorf("peer save: %v", err)
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid_grant"}`)
		}))
		t.Cleanup(server.Close)

		if err := store.Save(nativeTestClientID, &NativeStoredTokens{
			AccessToken: "expiring", RefreshToken: "rt-1", ExpiresAt: time.Now().Add(-time.Minute).Unix(),
		}); err != nil {
			t.Fatal(err)
		}
		session := NewNativeSignIn(nativeRegistration(server.URL), store)

		access, err := session.AccessToken(context.Background())
		if err != nil || access != "at-fresh-same-rt" {
			t.Fatalf("AccessToken = %q, %v; want at-fresh-same-rt", access, err)
		}
		stored, err := store.Load(nativeTestClientID)
		if err != nil || stored == nil || stored.AccessToken != "at-fresh-same-rt" {
			t.Fatalf("stored = %+v, %v", stored, err)
		}
	})
}

func TestNativeSignInClearsRevokedUnexpiredCredentialOnInvalidGrant(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		if r.Form.Get("grant_type") == "refresh_token" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid_grant"}`)
			return
		}
		writeTestJSON(w, map[string]any{
			"access_token": "at-from-browser", "refresh_token": "rt-fresh", "token_type": "bearer", "expires_in": 3600,
		})
	}))
	t.Cleanup(server.Close)

	store := &MemoryNativeTokenStore{}
	// Access token is NOT expiring yet, but its refresh token has been revoked.
	if err := store.Save(nativeTestClientID, &NativeStoredTokens{
		AccessToken: "at-revoked-unexpired", RefreshToken: "rt-revoked", ExpiresAt: time.Now().Add(time.Hour).Unix(),
	}); err != nil {
		t.Fatal(err)
	}
	session := NewNativeSignIn(nativeRegistration(server.URL), store)

	browserOpened := false
	announcedCh := make(chan string, 1)
	go func() {
		announced := <-announcedCh
		// Before the browser completes, the revoked credential must already have been cleared.
		if stored, err := store.Load(nativeTestClientID); err != nil || stored != nil {
			t.Errorf("revoked stored credential before browser completion = %+v, %v; want nil", stored, err)
		}
		parsed, err := url.Parse(announced)
		if err != nil {
			t.Errorf("authorization URL: %v", err)
			return
		}
		callback := parsed.Query().Get("redirect_uri") + "?code=code-1&state=" + parsed.Query().Get("state")
		resp, err := http.Get(callback)
		if err != nil {
			t.Errorf("callback get: %v", err)
			return
		}
		_ = resp.Body.Close()
	}()

	access, err := session.SignIn(context.Background(), func(authorizationURL string) {
		browserOpened = true
		announcedCh <- authorizationURL
	})
	if err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	if !browserOpened {
		t.Fatal("SignIn returned the revoked login instead of opening the browser")
	}
	if access != "at-from-browser" {
		t.Fatalf("SignIn access = %q, want at-from-browser", access)
	}
}

type probeTrackingStore struct {
	inner     *MemoryNativeTokenStore
	mu        sync.Mutex
	onProbe   func()
	onSave    func(*NativeStoredTokens)
	probeDone bool
	saves     []string
	clears    []string
}

func (s *probeTrackingStore) Load(account string) (*NativeStoredTokens, error) {
	return s.inner.Load(account)
}

func (s *probeTrackingStore) Save(account string, tokens *NativeStoredTokens) error {
	s.mu.Lock()
	s.saves = append(s.saves, account)
	if s.onSave != nil {
		s.onSave(tokens)
	}
	trigger := strings.HasPrefix(tokens.AccessToken, "probe") && !s.probeDone && s.onProbe != nil
	if trigger {
		s.probeDone = true
	}
	s.mu.Unlock()
	if err := s.inner.Save(account, tokens); err != nil {
		return err
	}
	if trigger {
		s.onProbe()
	}
	return nil
}

func (s *probeTrackingStore) Clear(account string) error {
	s.mu.Lock()
	s.clears = append(s.clears, account)
	s.mu.Unlock()
	return s.inner.Clear(account)
}

func TestNativeSignInProbeStoreUsesDedicatedKeyAndNeverClobbersConcurrentLogin(t *testing.T) {
	server := nativeSignInTestServer(t)
	inner := &MemoryNativeTokenStore{}
	tracker := &probeTrackingStore{inner: inner}
	tracker.onProbe = func() {
		// Simulate a concurrent login/refresh writing to the real credential key during probeStore.
		_ = inner.Save(nativeTestClientID, &NativeStoredTokens{
			AccessToken:  "at-concurrent-login",
			RefreshToken: "rt-concurrent",
			ExpiresAt:    time.Now().Add(time.Hour).Unix(),
		})
	}
	session := NewNativeSignIn(nativeRegistration(server.URL), tracker)
	if err := session.probeStore(); err != nil {
		t.Fatalf("probeStore: %v", err)
	}
	// The concurrent login on the real account must remain intact.
	stored, err := inner.Load(nativeTestClientID)
	if err != nil || stored == nil || stored.AccessToken != "at-concurrent-login" || stored.RefreshToken != "rt-concurrent" {
		t.Fatalf("real credential after probeStore = %+v, %v; want concurrent login preserved", stored, err)
	}
	// probeStore must never have written or cleared the real account key.
	for _, acct := range tracker.saves {
		if acct == nativeTestClientID {
			t.Fatalf("probeStore saved to the real credential account %q; saves=%v", acct, tracker.saves)
		}
	}
	for _, acct := range tracker.clears {
		if acct == nativeTestClientID {
			t.Fatalf("probeStore cleared the real credential account %q; clears=%v", acct, tracker.clears)
		}
	}
	// And the probe entry itself must be cleaned up.
	if probeEntry, err := inner.Load(nativeTestClientID + "-probe"); err != nil || probeEntry != nil {
		t.Fatalf("probe entry leftover = %+v, %v; want nil", probeEntry, err)
	}
}
