package custd

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type tokenVerifierFixture struct {
	Issuer            string          `json:"issuer"`
	EnvironmentID     string          `json:"environmentId"`
	Audience          string          `json:"audience"`
	LongAudience      string          `json:"longAudience"`
	LongAudienceGroup string          `json:"longAudienceGroup"`
	NowUnix           int64           `json:"nowUnix"`
	LeewaySeconds     int64           `json:"leewaySeconds"`
	JWKS              json.RawMessage `json:"jwks"`
	Cases             map[string]struct {
		Audience          string `json:"audience"`
		Token             string `json:"token"`
		ExpectValid       bool   `json:"expectValid"`
		ExpectedRefusal   string `json:"expectedRefusal"`
		ExpectedPrincipal *struct {
			Subject        string   `json:"subject"`
			EnvironmentID  string   `json:"environmentId"`
			OrganisationID string   `json:"organisationId"`
			Role           string   `json:"role"`
			Roles          []string `json:"roles"`
			Permissions    []string `json:"permissions"`
			ACR            string   `json:"acr"`
			AuthTimeUnix   int64    `json:"authTimeUnix"`
			AMR            []string `json:"amr"`
			Groups         []string `json:"groups"`
			ExpiresAtUnix  int64    `json:"expiresAtUnix"`
		} `json:"expectedPrincipal"`
	} `json:"cases"`
}

func TestApplicationTokenVerifierContractFixture(t *testing.T) {
	var fx tokenVerifierFixture
	if err := json.Unmarshal(readContractFixture(t, "application-token-verifier.json"), &fx); err != nil {
		t.Fatalf("decode application-token-verifier.json: %v", err)
	}
	if got := applicationAudienceGroup(fx.EnvironmentID, fx.LongAudience); got != fx.LongAudienceGroup {
		t.Fatalf("long audience group = %q, want %q", got, fx.LongAudienceGroup)
	}

	jwksServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fx.JWKS)
	}))
	t.Cleanup(jwksServer.Close)

	now := time.Unix(fx.NowUnix, 0).UTC()
	for name, tc := range fx.Cases {
		t.Run(name, func(t *testing.T) {
			verifier, err := NewApplicationTokenVerifier(ApplicationTokenVerifierConfig{
				Issuer:        fx.Issuer,
				Audience:      tc.Audience,
				EnvironmentID: fx.EnvironmentID,
				JWKSURL:       jwksServer.URL + "/.well-known/jwks.json",
				Leeway:        time.Duration(fx.LeewaySeconds) * time.Second,
			})
			if err != nil {
				t.Fatalf("NewApplicationTokenVerifier: %v", err)
			}
			verifier.now = func() time.Time { return now }

			principal, err := verifier.Verify(context.Background(), tc.Token)
			if tc.ExpectValid {
				if err != nil {
					t.Fatalf("case %s refused unexpectedly: %v", name, err)
				}
				want := tc.ExpectedPrincipal
				if want == nil {
					t.Fatalf("case %s missing expectedPrincipal in fixture", name)
				}
				if principal.Subject != want.Subject ||
					principal.EnvironmentID != want.EnvironmentID ||
					principal.OrganisationID != want.OrganisationID ||
					principal.Role != want.Role ||
					!slices.Equal(principal.Roles, want.Roles) ||
					!slices.Equal(principal.Permissions, want.Permissions) ||
					principal.ACR != want.ACR ||
					principal.AuthTime.Unix() != want.AuthTimeUnix ||
					!slices.Equal(principal.AMR, want.AMR) ||
					!slices.Equal(principal.Groups, want.Groups) ||
					principal.ExpiresAt.Unix() != want.ExpiresAtUnix {
					t.Fatalf("principal = %+v, want %+v", principal, *want)
				}
				return
			}

			if !errors.Is(err, ErrApplicationTokenRefused) {
				t.Fatalf("case %s: err = %v, want ErrApplicationTokenRefused", name, err)
			}
			if tc.ExpectedRefusal != "" && !strings.HasSuffix(err.Error(), tc.ExpectedRefusal) {
				t.Fatalf("case %s: err = %q, want suffix %q", name, err.Error(), tc.ExpectedRefusal)
			}
		})
	}
}

type orgDBRouterFixture struct {
	SchemaVersion int      `json:"schemaVersion"`
	DefaultDir    string   `json:"defaultDir"`
	EnvDirVar     string   `json:"envDirVar"`
	ValidKeys     []string `json:"validKeys"`
	InvalidKeys   []struct {
		Key    string `json:"key"`
		Reason string `json:"reason"`
	} `json:"invalidKeys"`
	ValidMeta                      OrgDatabaseMeta       `json:"validMeta"`
	InvalidMetaSchemaVersion       OrgDatabaseMeta       `json:"invalidMetaSchemaVersion"`
	ValidCredential                OrgDatabaseCredential `json:"validCredential"`
	RotatedCredential              OrgDatabaseCredential `json:"rotatedCredential"`
	InvalidCredentialSchemaVersion OrgDatabaseCredential `json:"invalidCredentialSchemaVersion"`
	RedactedSecrets                []string              `json:"redactedSecrets"`
}

func TestOrgDBRouterContractFixture(t *testing.T) {
	var fx orgDBRouterFixture
	if err := json.Unmarshal(readContractFixture(t, "org-db-router.json"), &fx); err != nil {
		t.Fatalf("decode org-db-router.json: %v", err)
	}
	if fx.SchemaVersion != OrgDatabaseSchemaVersion ||
		fx.DefaultDir != DefaultHostingDatabaseCredentialsDir ||
		fx.EnvDirVar != EnvHostingDatabaseCredentialsDir {
		t.Fatalf("constants mismatch with fixture: %+v", fx)
	}

	for _, key := range fx.ValidKeys {
		if err := ValidateOrgDatabaseKey(key); err != nil {
			t.Errorf("valid key %q rejected: %v", key, err)
		}
	}
	for _, tc := range fx.InvalidKeys {
		if err := ValidateOrgDatabaseKey(tc.Key); !errors.Is(err, ErrOrgDatabaseInvalidKey) {
			t.Errorf("invalid key %q (%s): err = %v, want ErrOrgDatabaseInvalidKey", tc.Key, tc.Reason, err)
		}
	}

	// Valid _meta.json and invalid schemaVersion.
	dir := t.TempDir()
	metaRaw, _ := json.Marshal(fx.ValidMeta)
	writeRawFileAtomic(t, filepath.Join(dir, "_meta.json"), metaRaw)
	meta, err := ReadOrgDatabaseMeta(dir)
	if err != nil || meta.CredentialRevision != fx.ValidMeta.CredentialRevision || !slices.Equal(meta.Keys, fx.ValidMeta.Keys) {
		t.Fatalf("ReadOrgDatabaseMeta valid: meta=%+v err=%v", meta, err)
	}

	badMetaRaw, _ := json.Marshal(fx.InvalidMetaSchemaVersion)
	writeRawFileAtomic(t, filepath.Join(dir, "_meta.json"), badMetaRaw)
	if _, err := ReadOrgDatabaseMeta(dir); !errors.Is(err, ErrOrgDatabaseUnavailable) {
		t.Fatalf("ReadOrgDatabaseMeta invalid schemaVersion: err = %v, want ErrOrgDatabaseUnavailable", err)
	}

	// Credential lifecycle, hot swap, invalid schemaVersion, and secret redaction.
	writeOrgCredentialFile(t, dir, fx.ValidCredential.Key, fx.ValidCredential)
	tracker := &fakeOrgDBTracker{}
	router, err := NewOrgDBRouter(OrgDBRouterConfig{Dir: dir, RefreshInterval: 0}, tracker.open, tracker.close)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = router.Close() })

	h1, err := router.ForOrganisation(context.Background(), fx.ValidCredential.Key)
	if err != nil || h1.version != 1 {
		t.Fatalf("initial open: h=%+v err=%v", h1, err)
	}

	writeOrgCredentialFile(t, dir, fx.RotatedCredential.Key, fx.RotatedCredential)
	h2, err := router.ForOrganisation(context.Background(), fx.RotatedCredential.Key)
	if err != nil || h2.version != 2 || !h1.closed.Load() {
		t.Fatalf("rotated open: h2=%+v h1.closed=%v err=%v", h2, h1.closed.Load(), err)
	}

	writeOrgCredentialFile(t, dir, fx.InvalidCredentialSchemaVersion.Key, fx.InvalidCredentialSchemaVersion)
	_, err = router.ForOrganisation(context.Background(), fx.InvalidCredentialSchemaVersion.Key)
	if !errors.Is(err, ErrOrgDatabaseUnavailable) {
		t.Fatalf("invalid credential schemaVersion: err = %v, want ErrOrgDatabaseUnavailable", err)
	}

	formatted := fx.ValidCredential.String() + " " + fx.ValidCredential.GoString() + " " + err.Error()
	for _, secret := range fx.RedactedSecrets {
		if strings.Contains(formatted, secret) {
			t.Fatalf("secret %q leaked into formatted output/error: %q", secret, formatted)
		}
	}
}

func TestFromEnvironmentListsAllMissingRequiredVars(t *testing.T) {
	_, err := FromEnvironmentLookup(func(string) string { return "" })
	if err == nil {
		t.Fatal("expected error when all required env vars are missing")
	}
	for _, name := range []string{
		"CUSTD_API_URL",
		"CUSTD_TOKEN_URL",
		"CUSTD_API_AUDIENCE",
		"CUSTD_APP_CLIENT_ID",
		"CUSTD_APP_CLIENT_SECRET",
		"CUSTD_ENVIRONMENT_ID",
	} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q missing required var name %q", err.Error(), name)
		}
	}
}

func TestFromEnvironmentBuildsClientAndAppFacade(t *testing.T) {
	env := map[string]string{
		"CUSTD_API_URL":                     "https://api.custd.test",
		"CUSTD_TOKEN_URL":                   "https://login.custd.test/oauth2/token",
		"CUSTD_API_AUDIENCE":                "custd-api",
		"CUSTD_APP_CLIENT_ID":               "app-client-1",
		"CUSTD_APP_CLIENT_SECRET":           "app-secret-1",
		"CUSTD_ENVIRONMENT_ID":              testAppEnvironment,
		"CUSTD_ISSUER":                      "https://login.custd.test",
		"CUSTD_APPLICATION_AUDIENCE":        "meridian-api",
		"CUSTD_APPLICATION_NATIVE_AUDIENCE": "meridian-native",
		"CUSTD_ERROR_WRITE_KEY":             "err_write_key_1",
	}
	client, err := FromEnvironmentLookup(func(k string) string { return env[k] })
	if err != nil {
		t.Fatalf("FromEnvironmentLookup: %v", err)
	}
	t.Cleanup(func() { _ = client.Close(context.Background()) })

	if client.App == nil ||
		client.App.EnvironmentID != testAppEnvironment ||
		client.App.Issuer != "https://login.custd.test" ||
		client.App.ApplicationAudience != "meridian-api" ||
		client.App.ApplicationNativeAudience != "meridian-native" ||
		client.App.ErrorWriteKey != "err_write_key_1" ||
		client.App.Files == nil ||
		client.App.Notifications == nil ||
		client.App.Realtime == nil ||
		client.App.Processing == nil ||
		client.App.Audit == nil ||
		client.App.Usage == nil ||
		client.App.Authority == nil {
		t.Fatalf("App facade not fully wired: %+v", client.App)
	}

	if _, err := client.App.Verifier(); err != nil {
		t.Fatalf("App.Verifier(): %v", err)
	}
	if _, err := client.App.NativeVerifier(); err != nil {
		t.Fatalf("App.NativeVerifier(): %v", err)
	}
}
