package custd

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	testAppEnvironment = "01a104c3-fd1a-7f1e-8cf4-442b200c62dc"
	testOtherEnv       = "01a104c3-fd1a-7f2e-9c54-5d3b4a1c9f10"
	testAppAudience    = "meridian-api"
	testPrincipalID    = "0190f1a2-0000-7000-8000-000000000001"
)

// testIssuer serves a JWKS whose keys a test can rotate, and counts reads.
type testIssuer struct {
	server *httptest.Server
	mu     sync.Mutex
	keys   map[string]*rsa.PrivateKey
	reads  atomic.Int32
}

func newTestIssuer(t *testing.T, keyIDs ...string) *testIssuer {
	t.Helper()
	issuer := &testIssuer{keys: map[string]*rsa.PrivateKey{}}
	for _, id := range keyIDs {
		issuer.keys[id] = generateTestKey(t)
	}
	issuer.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		issuer.reads.Add(1)
		issuer.mu.Lock()
		defer issuer.mu.Unlock()
		set := struct {
			Keys []applicationJWK `json:"keys"`
		}{}
		for id, key := range issuer.keys {
			set.Keys = append(set.Keys, applicationJWK{
				KeyType: "RSA", KeyID: id, Use: "sig",
				N: base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
				E: base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
			})
		}
		_ = json.NewEncoder(w).Encode(set)
	}))
	t.Cleanup(issuer.server.Close)
	return issuer
}

// rotate replaces every published key with one new key.
func (i *testIssuer) rotate(t *testing.T, keyID string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.keys = map[string]*rsa.PrivateKey{keyID: generateTestKey(t)}
}

func (i *testIssuer) key(keyID string) *rsa.PrivateKey {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.keys[keyID]
}

func (i *testIssuer) url() string { return i.server.URL + "/" }

func generateTestKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// validClaims is the access token shape Custd's token hook and Hydra issue.
func validClaims(issuer string, now time.Time) map[string]any {
	return map[string]any{
		"iss": issuer, "sub": testPrincipalID, "aud": []string{testAppAudience},
		"exp": now.Add(270 * time.Second).Unix(), "iat": now.Unix(), "nbf": now.Unix(),
		"client_id": "custd-app-" + testAppEnvironment + "-" + testAppAudience,
		"ext": map[string]any{
			"project_id": "0190f1a2-0000-7000-8000-0000000000aa", "environment_id": testAppEnvironment,
			"identity_pool_id": "pool", "organisation_id": "0190f1a2-0000-7000-8000-0000000000bb",
			"principal_kind": "application", "application_principal_id": testPrincipalID,
			"provider_issuer": "directory", "provider_subject": "kratos-subject", "application_role": "clinician",
			"groups":   []string{"custd-group-" + testAppEnvironment + "-" + testAppAudience},
			"audience": []string{testAppAudience}, "scope": []string{"openid"},
			"token_purpose": "application_access",
		},
	}
}

func signTestToken(t *testing.T, key *rsa.PrivateKey, keyID string, claims map[string]any) string {
	t.Helper()
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": keyID, "typ": "JWT"})
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	signed := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	digest := sha256.Sum256([]byte(signed))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return signed + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func newTestVerifier(t *testing.T, issuer *testIssuer, now *time.Time) *ApplicationTokenVerifier {
	t.Helper()
	verifier, err := NewApplicationTokenVerifier(ApplicationTokenVerifierConfig{
		Issuer: issuer.url(), Audience: testAppAudience, EnvironmentID: testAppEnvironment,
	})
	if err != nil {
		t.Fatal(err)
	}
	verifier.now = func() time.Time { return *now }
	return verifier
}

func TestApplicationTokenVerifierAcceptsItsEnvironmentAndRefusesOthers(t *testing.T) {
	issuer := newTestIssuer(t, "key-1")
	now := time.Now()
	verifier := newTestVerifier(t, issuer, &now)
	key := issuer.key("key-1")

	principal, err := verifier.Verify(context.Background(), signTestToken(t, key, "key-1", validClaims(issuer.url(), now)))
	if err != nil {
		t.Fatalf("valid token refused: %v", err)
	}
	if principal.Subject != testPrincipalID || principal.EnvironmentID != testAppEnvironment ||
		principal.OrganisationID != "0190f1a2-0000-7000-8000-0000000000bb" || principal.Role != "clinician" ||
		len(principal.Roles) != 1 || principal.Roles[0] != "clinician" ||
		len(principal.Permissions) != 0 || principal.ACR != "" || !principal.AuthTime.IsZero() ||
		len(principal.Groups) != 1 || len(principal.AMR) != 0 {
		t.Fatalf("principal = %+v", principal)
	}

	refusals := map[string]func(map[string]any) string{
		"environment mismatch": func(c map[string]any) string {
			ext := c["ext"].(map[string]any)
			ext["environment_id"] = testOtherEnv
			ext["groups"] = []string{"custd-group-" + testOtherEnv + "-" + testAppAudience}
			return signTestToken(t, key, "key-1", c)
		},
		"audience mismatch": func(c map[string]any) string {
			c["aud"] = []string{"other-app"}
			return signTestToken(t, key, "key-1", c)
		},
		"token expired": func(c map[string]any) string {
			c["exp"] = now.Add(-31 * time.Second).Unix()
			return signTestToken(t, key, "key-1", c)
		},
		"token signature is invalid": func(c map[string]any) string {
			return signTestToken(t, generateTestKey(t), "key-1", c)
		},
		"audience group missing": func(c map[string]any) string {
			c["ext"].(map[string]any)["groups"] = []string{"custd-group-" + testAppEnvironment + "-other-app"}
			return signTestToken(t, key, "key-1", c)
		},
		"not an application access token": func(c map[string]any) string {
			c["ext"].(map[string]any)["token_purpose"] = "application_identity"
			return signTestToken(t, key, "key-1", c)
		},
	}
	for name, build := range refusals {
		_, err := verifier.Verify(context.Background(), build(validClaims(issuer.url(), now)))
		if !errors.Is(err, ErrApplicationTokenRefused) || !strings.HasSuffix(err.Error(), name) {
			t.Errorf("err = %v, want refusal %q", err, name)
		}
	}
	if got := issuer.reads.Load(); got != 1 {
		t.Fatalf("JWKS reads = %d, want 1 (keys are cached)", got)
	}
}

func TestApplicationTokenVerifierPicksUpKeyRotationWithoutRestart(t *testing.T) {
	issuer := newTestIssuer(t, "key-1")
	now := time.Now()
	verifier := newTestVerifier(t, issuer, &now)
	if _, err := verifier.Verify(context.Background(), signTestToken(t, issuer.key("key-1"), "key-1", validClaims(issuer.url(), now))); err != nil {
		t.Fatalf("first key refused: %v", err)
	}

	issuer.rotate(t, "key-2")
	now = now.Add(5 * time.Second)
	rotated := signTestToken(t, issuer.key("key-2"), "key-2", validClaims(issuer.url(), now))
	if _, err := verifier.Verify(context.Background(), rotated); err != nil {
		t.Fatalf("rotated key refused: %v", err)
	}
	if got := issuer.reads.Load(); got != 2 {
		t.Fatalf("JWKS reads = %d, want 2", got)
	}
	// Unknown key IDs within the refetch floor do not reach the issuer again.
	_, err := verifier.Verify(context.Background(), signTestToken(t, generateTestKey(t), "junk", validClaims(issuer.url(), now)))
	if !errors.Is(err, ErrApplicationTokenRefused) || issuer.reads.Load() != 2 {
		t.Fatalf("junk kid: err = %v, reads = %d", err, issuer.reads.Load())
	}
}

func TestApplicationAudienceGroupMatchesCustdDerivation(t *testing.T) {
	long := "meridian-clinical-records-application-audience-for-staff-portal"
	want := "custd-group-" + testAppEnvironment + "-meridian-clinical-records-application-audience-f-b20dcd93"
	if got := applicationAudienceGroup(testAppEnvironment, long); got != want {
		t.Fatalf("group = %q, want %q", got, want)
	}
}

func TestApplicationTokenMiddleware(t *testing.T) {
	issuer := newTestIssuer(t, "key-1")
	now := time.Now()
	verifier := newTestVerifier(t, issuer, &now)
	handler := verifier.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		principal, ok := ApplicationPrincipalFromContext(r.Context())
		if !ok {
			t.Error("principal missing from context")
		}
		_, _ = w.Write([]byte(principal.Subject))
	}))
	valid := signTestToken(t, issuer.key("key-1"), "key-1", validClaims(issuer.url(), now))

	for name, tc := range map[string]struct {
		header string
		status int
	}{
		"valid token":   {"Bearer " + valid, http.StatusOK},
		"missing token": {"", http.StatusUnauthorized},
		"refused token": {"Bearer " + valid + "x", http.StatusUnauthorized},
	} {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		if tc.header != "" {
			request.Header.Set("Authorization", tc.header)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != tc.status {
			t.Errorf("%s: status = %d, want %d", name, recorder.Code, tc.status)
		}
		if tc.status == http.StatusOK && recorder.Body.String() != testPrincipalID {
			t.Errorf("%s: body = %q", name, recorder.Body.String())
		}
		if tc.status == http.StatusUnauthorized && recorder.Header().Get("WWW-Authenticate") == "" {
			t.Errorf("%s: no WWW-Authenticate challenge", name)
		}
	}
}

func TestApplicationTokenMiddlewareAnswers503WhenKeysCannotBeRead(t *testing.T) {
	issuer := newTestIssuer(t, "key-1")
	now := time.Now()
	verifier := newTestVerifier(t, issuer, &now)
	token := signTestToken(t, issuer.key("key-1"), "key-1", validClaims(issuer.url(), now))
	issuer.server.Close()

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	verifier.Middleware(http.NotFoundHandler()).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", recorder.Code)
	}
}

func TestApplicationPrincipalExtractsRolesPermissionsACRAndAuthTime(t *testing.T) {
	issuer := newTestIssuer(t, "key-1")
	now := time.Now().UTC().Truncate(time.Second)
	authAt := now.Add(-5 * time.Minute)
	verifier := newTestVerifier(t, issuer, &now)

	claims := validClaims(issuer.url(), now)
	claims["acr"] = "aal2"
	claims["auth_time"] = authAt.Unix()
	ext := claims["ext"].(map[string]any)
	ext["application_roles"] = []string{"clinician", "supervisor"}
	ext["permissions"] = []string{"records:read", "records:write"}

	principal, err := verifier.Verify(context.Background(), signTestToken(t, issuer.key("key-1"), "key-1", claims))
	if err != nil {
		t.Fatalf("verify refused valid token: %v", err)
	}
	if len(principal.Roles) != 2 || principal.Roles[0] != "clinician" || principal.Roles[1] != "supervisor" {
		t.Fatalf("Roles = %#v, want [clinician supervisor]", principal.Roles)
	}
	if len(principal.Permissions) != 2 || principal.Permissions[0] != "records:read" || principal.Permissions[1] != "records:write" {
		t.Fatalf("Permissions = %#v, want [records:read records:write]", principal.Permissions)
	}
	if principal.ACR != "aal2" {
		t.Fatalf("ACR = %q, want aal2", principal.ACR)
	}
	if !principal.AuthTime.Equal(authAt) {
		t.Fatalf("AuthTime = %v, want %v", principal.AuthTime, authAt)
	}

	if !principal.HasPermission("records:read") || principal.HasPermission("records:delete") || principal.HasPermission("") {
		t.Fatalf("HasPermission mismatch for %#v", principal.Permissions)
	}
	if !principal.HasAnyPermission("records:delete", "records:write") || principal.HasAnyPermission("records:delete") || principal.HasAnyPermission() {
		t.Fatalf("HasAnyPermission mismatch for %#v", principal.Permissions)
	}
	if !principal.HasAllPermissions("records:read", "records:write") || principal.HasAllPermissions("records:read", "records:delete") {
		t.Fatalf("HasAllPermissions mismatch for %#v", principal.Permissions)
	}
}

func TestApplicationPrincipalExtractsTopLevelPermissionsAndExtensionACRAuthTime(t *testing.T) {
	issuer := newTestIssuer(t, "key-1")
	now := time.Now().UTC().Truncate(time.Second)
	authAt := now.Add(-2 * time.Minute)
	verifier := newTestVerifier(t, issuer, &now)

	claims := validClaims(issuer.url(), now)
	claims["permissions"] = []string{"billing:read"}
	claims["application_roles"] = []string{"billing_viewer"}
	ext := claims["ext"].(map[string]any)
	ext["acr"] = "aal1"
	ext["auth_time"] = authAt.Unix()

	principal, err := verifier.Verify(context.Background(), signTestToken(t, issuer.key("key-1"), "key-1", claims))
	if err != nil {
		t.Fatalf("verify refused valid token: %v", err)
	}
	if len(principal.Roles) != 1 || principal.Roles[0] != "billing_viewer" {
		t.Fatalf("Roles = %#v, want [billing_viewer]", principal.Roles)
	}
	if !principal.HasPermission("billing:read") {
		t.Fatalf("Permissions = %#v, want [billing:read]", principal.Permissions)
	}
	if principal.ACR != "aal1" {
		t.Fatalf("ACR = %q, want aal1", principal.ACR)
	}
	if !principal.AuthTime.Equal(authAt) {
		t.Fatalf("AuthTime = %v, want %v", principal.AuthTime, authAt)
	}
}
