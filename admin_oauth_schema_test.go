package custd

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestOAuthUpdateScopesUsesPatchEndpoint(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"clientId":"custd-acme","companySlug":"acme","scopes":["events.write","events.read"]}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080/")

	updated, err := client.Admin.OAuthClients.UpdateScopes(context.Background(), "custd-acme", AdminOAuthClientUpdateScopesRequest{
		Scopes: []string{"events.write", "events.read"},
	})
	if err != nil {
		t.Fatalf("UpdateScopes error: %v", err)
	}
	if updated.ClientID != "custd-acme" {
		t.Fatalf("updated = %+v", updated)
	}
	if doer.requests[0].Method != http.MethodPatch ||
		doer.requests[0].URL != "http://localhost:8080/api/v1/admin/oauth-clients/custd-acme/scopes" {
		t.Fatalf("UpdateScopes request = %+v", doer.requests[0])
	}
	assertSentJSON(t, doer, `{"scopes":["events.write","events.read"]}`)
}

func TestOAuthClientRolesCreateAndSetRoles(t *testing.T) {
	create, err := json.Marshal(AdminOAuthClientCreate{
		ClientID: "acme-reader", CompanySlug: "acme",
		Roles: []string{"tenant_analyst"}, Permissions: []string{"events.read"},
	})
	if err != nil {
		t.Fatalf("marshal create: %v", err)
	}
	if !sameJSON(string(create), `{"clientId":"acme-reader","companySlug":"acme","roles":["tenant_analyst"],"permissions":["events.read"]}`) {
		t.Fatalf("create body = %s", create)
	}

	doer := newCaptureDoer(http.StatusOK,
		`{"clientId":"acme-reader","companySlug":"acme","scopes":[],"profile":"","roles":["tenant_analyst"],"permissions":["events.read"]}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080/")
	updated, err := client.Admin.OAuthClients.SetRoles(context.Background(), "acme-reader", AdminOAuthClientRolesRequest{
		Roles: []string{"tenant_analyst"}, Permissions: []string{"events.read"},
	})
	if err != nil {
		t.Fatalf("SetRoles error: %v", err)
	}
	if strings.Join(updated.Roles, ",") != "tenant_analyst" || strings.Join(updated.Permissions, ",") != "events.read" {
		t.Fatalf("updated = %+v", updated)
	}
	none := []string{}
	if _, err := client.Admin.OAuthClients.SetRoles(context.Background(), "acme-reader", AdminOAuthClientRolesRequest{
		Roles: []string{"tenant_analyst"}, Capabilities: &none,
	}); err != nil {
		t.Fatalf("SetRoles with capabilities error: %v", err)
	}
	unset, cleared := doer.requests[0], doer.requests[1]
	if unset.Method != http.MethodPut || unset.URL != "http://localhost:8080/api/v1/admin/oauth-clients/acme-reader/roles" {
		t.Fatalf("SetRoles request = %+v", unset)
	}
	if string(unset.Body) != `{"roles":["tenant_analyst"],"permissions":["events.read"]}` {
		t.Fatalf("SetRoles body without capabilities = %s", unset.Body)
	}
	if string(cleared.Body) != `{"roles":["tenant_analyst"],"capabilities":[]}` {
		t.Fatalf("SetRoles body with empty capabilities = %s", cleared.Body)
	}
}

func TestSchemaAdminClientValidateEnableDryRunAudit(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"valid":true,"issues":[],"suggestedAction":"register"}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080/")

	val, err := client.Admin.Schemas.Validate(context.Background(), AdminSchemaValidateRequest{
		TenantSlug:    "acme",
		EventTypeSlug: "courib.delivery.created",
		Dialect:       "jsonschema",
		SchemaJSON:    `{"type":"object"}`,
	})
	if err != nil {
		t.Fatalf("Validate error: %v", err)
	}
	if !val.Valid || val.SuggestedAction != "register" {
		t.Fatalf("Validate = %+v", val)
	}
	if doer.requests[0].URL != "http://localhost:8080/api/v1/admin/schema/validate" {
		t.Fatalf("Validate URL = %s", doer.requests[0].URL)
	}

	doer.status = http.StatusNoContent
	if err := client.Admin.Schemas.EnableVersion(context.Background(), "acme", "courib.delivery.created", AdminSchemaEnableRequest{
		TenantSlug:    "acme",
		EventTypeSlug: "courib.delivery.created",
		Version:       "1.0.0",
	}); err != nil {
		t.Fatalf("EnableVersion error: %v", err)
	}
	if doer.requests[1].URL != "http://localhost:8080/api/v1/admin/schema/acme/courib.delivery.created/enable" {
		t.Fatalf("EnableVersion URL = %s", doer.requests[1].URL)
	}

	doer.status = http.StatusOK
	doer.body = `{"passed":3,"failed":0,"issues":[]}`
	dry, err := client.Admin.Schemas.DryRun(context.Background(), "acme", "courib.delivery.created", AdminSchemaDryRunRequest{
		TenantSlug:    "acme",
		EventTypeSlug: "courib.delivery.created",
		Dialect:       "jsonschema",
		SchemaJSON:    `{"type":"object"}`,
		Samples:       []json.RawMessage{json.RawMessage(`{"x":1}`)},
	})
	if err != nil {
		t.Fatalf("DryRun error: %v", err)
	}
	if dry.Passed != 3 {
		t.Fatalf("DryRun = %+v", dry)
	}

	doer.body = `{"schemas":[{"tenantSlug":"acme","eventTypeSlug":"courib.delivery.created","version":"1.0.0","class":"compatible","recommendedAction":"none"}],"summary":{"total":1,"compatible":1}}`
	audit, err := client.Admin.Schemas.Audit(context.Background(), "acme")
	if err != nil {
		t.Fatalf("Audit error: %v", err)
	}
	if len(audit.Schemas) != 1 || audit.Schemas[0].Version != "1.0.0" || audit.Summary.Compatible != 1 {
		t.Fatalf("Audit = %+v", audit)
	}
}
