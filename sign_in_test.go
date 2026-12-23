package custd

import (
	"context"
	"encoding/json"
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
