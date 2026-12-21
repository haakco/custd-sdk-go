package custd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

type captureDoer struct {
	requests []*fakeRequest
	status   int
	body     string
	headers  map[string]string
}

func (d *captureDoer) Do(req *fakeRequest) (*fakeResponse, error) {
	d.requests = append(d.requests, req)
	return &fakeResponse{StatusCode: d.status, Body: []byte(d.body), Headers: d.headers}, nil
}

func TestAdminTenantsCreateUsesAdminAPI(t *testing.T) {
	doer := newCaptureDoer(http.StatusCreated, `{"slug":"acme","companyName":"Acme Inc","enabled":true}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080/")

	tenant, err := client.Admin.Tenants.Create(context.Background(), AdminTenantCreate{
		Slug:        "acme",
		CompanyName: "Acme Inc",
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if tenant.Slug != "acme" || tenant.CompanyName != "Acme Inc" || !tenant.Enabled {
		t.Fatalf("unexpected tenant: %+v", tenant)
	}
	assertTenantCreateRequest(t, doer.requests[0])
}

func assertTenantCreateRequest(t *testing.T, req *fakeRequest) {
	t.Helper()
	if req.Method != http.MethodPost {
		t.Fatalf("method = %s", req.Method)
	}
	if req.URL != "http://localhost:8080/api/v1/admin/tenants" {
		t.Fatalf("url = %s", req.URL)
	}
	if req.Header("Authorization") != "Bearer admin-token" {
		t.Fatalf("authorization header = %q", req.Header("Authorization"))
	}
	var body map[string]string
	if err := json.Unmarshal(req.Body, &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["slug"] != "acme" || body["companyName"] != "Acme Inc" {
		t.Fatalf("body = %+v", body)
	}
}

func TestAdminOAuthClientsReturnSecretOnlyFromSecretEndpoints(t *testing.T) {
	doer := newCaptureDoer(http.StatusCreated, `{"clientId":"custd-acme","companySlug":"acme","scopes":["events.write"],"clientSecret":"secret"}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")

	created, err := createAcmeOAuthClient(client)
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if created.ClientSecret != "secret" {
		t.Fatalf("clientSecret = %q", created.ClientSecret)
	}
	req := doer.requests[0]
	if req.URL != "http://localhost:8080/api/v1/admin/oauth-clients" {
		t.Fatalf("url = %s", req.URL)
	}
	assertOAuthClientListDecodes(t, client, doer)
}

func TestAdminSitesManageBrowserSites(t *testing.T) {
	doer := newCaptureDoer(http.StatusCreated, `{"siteUuid":"site-123","companySlug":"acme","name":"Docs","identityMode":"cookieless","allowedOrigins":["https://example.com"],"rateLimitPerMinute":600,"retentionDays":365,"enabled":true,"writeKey":"site_pk_test"}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")

	created, err := client.Admin.Sites.Create(context.Background(), AdminSiteCreate{
		CompanySlug:    "acme",
		Name:           "Docs",
		IdentityMode:   "cookieless",
		AllowedOrigins: []string{"https://example.com"},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if created.WriteKey != "site_pk_test" || doer.requests[0].URL != "http://localhost:8080/api/v1/admin/sites" {
		t.Fatalf("created=%+v request=%+v", created, doer.requests[0])
	}
	doer.status = http.StatusOK
	doer.body = `{"writeKey":"site_pk_next"}`
	rotated, err := client.Admin.Sites.RotateWriteKey(context.Background(), "site-123")
	if err != nil {
		t.Fatalf("RotateWriteKey returned error: %v", err)
	}
	if rotated.WriteKey != "site_pk_next" {
		t.Fatalf("writeKey = %q", rotated.WriteKey)
	}
}

// TestAdminSitesCarryTheTypedIngestTarget proves a site create states the one
// destination it writes to using the UUIDs the server validates, that the server's
// resolved codes are read back, and that an update omitting the target leaves the
// existing destination alone instead of clearing it.
func TestAdminSitesCarryTheTypedIngestTarget(t *testing.T) {
	const (
		scopeUUID    = "11111111-1111-4111-8111-111111111111"
		resourceUUID = "22222222-2222-4222-8222-222222222222"
	)
	doer := newCaptureDoer(http.StatusCreated, `{"siteUuid":"site-123","companySlug":"acme","name":"Docs","identityMode":"cookieless","ingestTarget":{"scopeUuid":"`+scopeUUID+`","resourceUuid":"`+resourceUUID+`","scopeCode":"acme-store","resourceCode":"srv-01"},"writeKey":"site_pk_test"}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")

	created, err := client.Admin.Sites.Create(context.Background(), AdminSiteCreate{
		CompanySlug:    "acme",
		Name:           "Docs",
		IdentityMode:   "cookieless",
		Environment:    "prod",
		AllowedOrigins: []string{"https://example.com"},
		IngestTarget: &AdminSiteIngestTarget{
			ScopeUUID:    scopeUUID,
			ResourceUUID: resourceUUID,
		},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if created.IngestTarget == nil ||
		created.IngestTarget.ScopeCode != "acme-store" || created.IngestTarget.ResourceCode != "srv-01" {
		t.Fatalf("ingestTarget = %#v, want the codes the server resolved", created.IngestTarget)
	}
	createBody := decodeSiteRequestBody(t, doer.requests[0])
	target, ok := createBody["ingestTarget"].(map[string]any)
	if !ok || target["scopeUuid"] != scopeUUID || target["resourceUuid"] != resourceUUID {
		t.Fatalf("create body = %#v, want the typed ingest target", createBody)
	}
	if _, present := target["scopeCode"]; present {
		t.Fatalf("create body = %#v, want codes resolved by the server, not the caller", createBody)
	}

	doer.status = http.StatusOK
	doer.body = `{"siteUuid":"site-123","environment":"prod"}`
	if _, err := client.Admin.Sites.Update(context.Background(), "site-123", AdminSiteUpdate{
		IdentityMode:   "cookieless",
		Environment:    "prod",
		AllowedOrigins: []string{"https://example.com"},
	}); err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if updateBody := decodeSiteRequestBody(t, doer.requests[1]); updateBody["ingestTarget"] != nil {
		t.Fatalf("update body = %#v, want no ingestTarget so the destination is unchanged", updateBody)
	}
}

func decodeSiteRequestBody(t *testing.T, request *fakeRequest) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(request.Body, &body); err != nil {
		t.Fatalf("decode %s %s body: %v", request.Method, request.URL, err)
	}
	return body
}

func TestAdminSitesListGetDeleteDoNotExposeWriteKeys(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"sites":[{"siteUuid":"site-123","companySlug":"acme","name":"Docs","identityMode":"cookieless","allowedOrigins":["https://example.com"],"rateLimitPerMinute":600,"retentionDays":365,"enabled":true}]}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")

	list, err := client.Admin.Sites.List(context.Background())
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if len(list.Sites) != 1 || list.Sites[0].SiteUUID != "site-123" {
		t.Fatalf("listed sites = %+v, want site response without secret fields", list.Sites)
	}
	doer.body = `{"siteUuid":"site-123","companySlug":"acme","name":"Docs","identityMode":"cookieless","allowedOrigins":["https://example.com"],"rateLimitPerMinute":600,"retentionDays":365,"enabled":true}`
	site, err := client.Admin.Sites.Get(context.Background(), "site-123")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if site.SiteUUID != "site-123" {
		t.Fatalf("get site = %+v, want site response without secret fields", site)
	}
	doer.status = http.StatusNoContent
	doer.body = ""
	if err := client.Admin.Sites.Delete(context.Background(), "site-123"); err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
	assertSiteRequests(t, doer.requests[0:], []string{
		"GET http://localhost:8080/api/v1/admin/sites",
		"GET http://localhost:8080/api/v1/admin/sites/site-123",
		"DELETE http://localhost:8080/api/v1/admin/sites/site-123",
	})
}

func TestAdminSchemasRegister(t *testing.T) {
	doer := newCaptureDoer(http.StatusCreated, `{"eventTypeSlug":"courib.delivery.created","version":"1.0.0","jsonSchema":{"type":"object"}}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")

	registered, err := client.Admin.Schemas.Register(
		context.Background(), "acme", "courib.delivery.created", AdminSchemaRegister{
			TenantSlug:    "acme",
			EventTypeSlug: "courib.delivery.created",
			Version:       "1.0.0",
			SchemaJSON:    `{"type":"object"}`,
			Dialect:       "jsonschema",
			Checksum:      strings.Repeat("a", 64),
			Enabled:       true,
		},
	)
	if err != nil {
		t.Fatalf("Register returned error: %v", err)
	}
	if registered.Version != "1.0.0" {
		t.Fatalf("registered=%+v", registered)
	}
	assertSiteRequests(t, doer.requests, []string{
		"POST http://localhost:8080/api/v1/admin/schema/acme/courib.delivery.created/register",
	})
}

func assertSiteRequests(t *testing.T, requests []*fakeRequest, want []string) {
	t.Helper()
	if len(requests) != len(want) {
		t.Fatalf("requests = %d, want %d", len(requests), len(want))
	}
	for i := range want {
		got := requests[i].Method + " " + requests[i].URL
		if got != want[i] {
			t.Fatalf("request[%d] = %s, want %s", i, got, want[i])
		}
	}
}

func assertOAuthClientListDecodes(t *testing.T, client *CustdClient, doer *captureDoer) {
	t.Helper()
	doer.status = http.StatusOK
	doer.body = `{"clients":[{"clientId":"custd-acme","companySlug":"acme","scopes":["events.write"]}]}`
	list, err := client.Admin.OAuthClients.List(context.Background())
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if len(list.Clients) != 1 || list.Clients[0].ClientID != "custd-acme" {
		t.Fatalf("clients = %+v", list.Clients)
	}
}

func newCaptureDoer(status int, body string) *captureDoer {
	return &captureDoer{status: status, body: body}
}

func newAdminTestClient(t *testing.T, doer *captureDoer, baseURL string) *CustdClient {
	t.Helper()
	client := NewClient(&ClientConfig{
		BaseURL:       baseURL,
		APIKey:        "admin-token",
		HTTPClient:    fakeTransport(doer),
		FlushInterval: time.Hour,
	})
	t.Cleanup(func() { _ = client.Close(context.Background()) })
	return client
}

func createAcmeOAuthClient(client *CustdClient) (*AdminOAuthClientCreateResponse, error) {
	key, err := NewIdempotencyKey()
	if err != nil {
		return nil, err
	}
	return client.Admin.OAuthClients.Create(context.Background(), AdminOAuthClientCreate{
		ClientID:    "custd-acme",
		CompanySlug: "acme",
		Scopes:      []string{"events.write"},
	}, OAuthClientRequestOptions{IdempotencyKey: key})
}

// TestNullableAnswersKeepWhatTheServerSaid proves a tenant on Custd's relay reads as a nil relay
// and an exception reported as not handled keeps its explicit false.
func TestNullableAnswersKeepWhatTheServerSaid(t *testing.T) {
	var view EmailRelayView
	if err := json.Unmarshal([]byte(`{"relay":null,"effective":{"relay":"custd"}}`), &view); err != nil {
		t.Fatal(err)
	}
	if view.Relay != nil {
		t.Fatalf("relay = %+v, want nil for Custd's relay", view.Relay)
	}
	var exception ErrorIssueException
	if err := json.Unmarshal([]byte(`{"type":"Error","handled":false}`), &exception); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(exception)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"handled":false`) {
		t.Fatalf("re-encoded exception %s lost handled=false", encoded)
	}
}

func TestErrorIssueAppFieldsAndFilter(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"openCount":2,"issues":[{"uuid":"iss-1","siteUuid":"site-1","siteName":"App","fingerprint":"fp-1","title":"Boom","exceptionType":"Error","culprit":"handler.go","platform":"go","state":"open","eventCount":5,"environments":["production"],"firstSeenAt":"2026-12-21T00:00:00Z","lastSeenAt":"2026-12-21T01:00:00Z","firstRelease":"1.0.0","lastRelease":"1.0.1","appEnvironmentId":"env-123","appName":"Meridian","environmentName":"production","affectedUsers":42},{"uuid":"iss-2","siteUuid":"site-1","siteName":"App","fingerprint":"fp-2","title":"Old","exceptionType":"Error","culprit":"old.go","platform":"go","state":"open","eventCount":1,"environments":["staging"],"firstSeenAt":"2026-12-21T00:00:00Z","lastSeenAt":"2026-12-21T01:00:00Z","firstRelease":"1.0.0","lastRelease":"1.0.0","appEnvironmentId":null,"appName":null,"environmentName":null,"affectedUsers":null}]}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	resp, err := client.Admin.ErrorIssues.List(context.Background(), ErrorIssueListOptions{
		AppEnvironmentID: "env-123",
	})
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(doer.requests) != 1 {
		t.Fatalf("got %d requests, want 1", len(doer.requests))
	}
	parsed, err := url.Parse(doer.requests[0].URL)
	if err != nil {
		t.Fatal(err)
	}
	if got := parsed.Query().Get("appEnvironmentId"); got != "env-123" {
		t.Fatalf("appEnvironmentId query = %q, want env-123", got)
	}
	if len(resp.Issues) != 2 {
		t.Fatalf("got %d issues, want 2", len(resp.Issues))
	}
	first := resp.Issues[0]
	if first.AppEnvironmentID != "env-123" || first.AppName != "Meridian" || first.EnvironmentName != "production" || first.AffectedUsers != 42 {
		t.Fatalf("unexpected first issue app fields: %+v", first)
	}
	second := resp.Issues[1]
	if second.AppEnvironmentID != "" || second.AppName != "" || second.EnvironmentName != "" || second.AffectedUsers != 0 {
		t.Fatalf("unexpected second issue defaults: %+v", second)
	}
}
