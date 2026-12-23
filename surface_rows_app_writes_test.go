package custd

import "context"

var appWriteSurfaceRows = []surfaceRow{
	{id: "admin-api GET /api/v1/admin/apps/{slug}/server-credentials", path: "/api/v1/admin/apps/a1/server-credentials", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.ListAppServerCredentials(context.Background(), "a1", AuthProjectRequestOptions{})
		return err
	}},
	{id: "admin-api POST /api/v1/admin/apps/{slug}/server-credentials", path: "/api/v1/admin/apps/a1/server-credentials", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.CreateAppServerCredential(context.Background(), "a1", CreateEnvironmentServerCredentialRequest{Services: []string{"files"}}, AuthProjectRequestOptions{})
		return err
	}},
	{id: "admin-api DELETE /api/v1/admin/apps/{slug}/server-credentials/{clientId}", path: "/api/v1/admin/apps/a1/server-credentials/c1", call: func(e *surfaceEnv) error {
		return e.client.Admin.AuthProjects.DeleteAppServerCredential(context.Background(), "a1", "c1", AuthProjectRequestOptions{})
	}},
	{id: "admin-api POST /api/v1/admin/apps/{slug}/server-credentials/{clientId}/replace", path: "/api/v1/admin/apps/a1/server-credentials/c1/replace", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.ReplaceAppServerCredential(context.Background(), "a1", "c1", AuthProjectRequestOptions{})
		return err
	}},
	{id: "admin-api POST /api/v1/admin/apps/{slug}/audit-events", path: "/api/v1/admin/apps/a1/audit-events", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.RecordAppAuditEvents(context.Background(), "a1", AppAuditEventBatch{Events: []AppAuditEvent{{EventID: "e1", Action: "message.read", ResourceType: "message", Outcome: AppAuditOutcomeSuccess}}})
		return err
	}},
	{id: "admin-api POST /api/v1/admin/apps/{slug}/usage", path: "/api/v1/admin/apps/a1/usage", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.RecordAppUsage(context.Background(), "a1", AppUsageBatch{Facts: []AppUsageFact{{Sequence: 1, Meter: "messages_processed", Unit: "count", Quantity: 1}}})
		return err
	}},
	{id: "admin-api POST /api/v1/admin/apps/{slug}/principal-authority", path: "/api/v1/admin/apps/a1/principal-authority", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.CheckAppPrincipalAuthority(context.Background(), "a1", AppPrincipalAuthorityRequest{OrganisationID: "o1", PrincipalID: "p1"})
		return err
	}},
}
