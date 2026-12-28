package custd

import "context"

var steps2To6SurfaceRows = []surfaceRow{
	{id: "admin-api DELETE /api/v1/admin/environments/{environmentId}/feature-flags/{flagKey}", path: "/api/v1/admin/environments/e1/feature-flags/dark_mode", call: func(e *surfaceEnv) error {
		return e.client.Admin.AuthProjects.DeleteEnvironmentFeatureFlag(context.Background(), "e1", "dark_mode", AuthProjectRequestOptions{})
	}},
	{id: "admin-api DELETE /api/v1/admin/environments/{environmentId}/organisations/{organisationId}/api-keys/{keyId}", path: "/api/v1/admin/environments/e1/organisations/o1/api-keys/k1", call: func(e *surfaceEnv) error {
		return e.client.Admin.AuthProjects.RevokeEnvironmentOrgAPIKey(context.Background(), "e1", "o1", "k1", "u1", AuthProjectRequestOptions{})
	}},
	{id: "admin-api DELETE /api/v1/admin/environments/{environmentId}/organisations/{organisationId}/invitations/{invitationId}", path: "/api/v1/admin/environments/e1/organisations/o1/invitations/i1", call: func(e *surfaceEnv) error {
		return e.client.Admin.AuthProjects.RevokeEnvironmentOrgInvitation(context.Background(), "e1", "o1", "i1", "u1", AuthProjectRequestOptions{})
	}},
	{id: "admin-api DELETE /api/v1/admin/environments/{environmentId}/organisations/{organisationId}/members/{membershipId}", path: "/api/v1/admin/environments/e1/organisations/o1/members/m1", call: func(e *surfaceEnv) error {
		return e.client.Admin.AuthProjects.RemoveEnvironmentOrgMember(context.Background(), "e1", "o1", "m1", "u1", AuthProjectRequestOptions{})
	}},
	{id: "admin-api DELETE /api/v1/admin/environments/{environmentId}/plans/{planKey}", path: "/api/v1/admin/environments/e1/plans/pro", call: func(e *surfaceEnv) error {
		return e.client.Admin.AuthProjects.DeleteEnvironmentPlan(context.Background(), "e1", "pro", AuthProjectRequestOptions{})
	}},
	{id: "admin-api GET /api/v1/admin/environments/{environmentId}/feature-flags", path: "/api/v1/admin/environments/e1/feature-flags", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.ListEnvironmentFeatureFlags(context.Background(), "e1", AuthProjectRequestOptions{})
		return err
	}},
	{id: "admin-api GET /api/v1/admin/environments/{environmentId}/organisations/{organisationId}/api-keys", path: "/api/v1/admin/environments/e1/organisations/o1/api-keys", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.ListEnvironmentOrgAPIKeys(context.Background(), "e1", "o1", AuthProjectRequestOptions{})
		return err
	}},
	{id: "admin-api GET /api/v1/admin/environments/{environmentId}/organisations/{organisationId}/audit-events", path: "/api/v1/admin/environments/e1/organisations/o1/audit-events", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.ListEnvironmentOrgAuditEvents(context.Background(), "e1", "o1", "u1", "item.create", "item", 20, AuthProjectRequestOptions{})
		return err
	}},
	{id: "admin-api GET /api/v1/admin/environments/{environmentId}/organisations/{organisationId}/feature-flags", path: "/api/v1/admin/environments/e1/organisations/o1/feature-flags", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.ListEnvironmentOrgFeatureFlags(context.Background(), "e1", "o1", AuthProjectRequestOptions{})
		return err
	}},
	{id: "admin-api GET /api/v1/admin/environments/{environmentId}/organisations/{organisationId}/members", path: "/api/v1/admin/environments/e1/organisations/o1/members", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.ListEnvironmentOrgMembers(context.Background(), "e1", "o1", AuthProjectRequestOptions{})
		return err
	}},
	{id: "admin-api GET /api/v1/admin/environments/{environmentId}/organisations/{organisationId}/plan", path: "/api/v1/admin/environments/e1/organisations/o1/plan", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.GetEnvironmentOrgPlan(context.Background(), "e1", "o1", AuthProjectRequestOptions{})
		return err
	}},
	{id: "admin-api GET /api/v1/admin/environments/{environmentId}/plans", path: "/api/v1/admin/environments/e1/plans", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.ListEnvironmentPlans(context.Background(), "e1", AuthProjectRequestOptions{})
		return err
	}},
	{id: "admin-api GET /api/v1/admin/environments/{environmentId}/principals/{subject}/organisations", path: "/api/v1/admin/environments/e1/principals/u1/organisations", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.ListEnvironmentPrincipalOrganisations(context.Background(), "e1", "u1", AuthProjectRequestOptions{})
		return err
	}},
	{id: "admin-api POST /api/v1/admin/environments/{environmentId}/api-keys/verify", path: "/api/v1/admin/environments/e1/api-keys/verify", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.VerifyEnvironmentAPIKey(context.Background(), "e1", VerifyKeyRequest{Key: "ck_live_0123456789abcdef"}, AuthProjectRequestOptions{})
		return err
	}},
	{id: "admin-api POST /api/v1/admin/environments/{environmentId}/organisations/{organisationId}/api-keys", path: "/api/v1/admin/environments/e1/organisations/o1/api-keys", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.CreateEnvironmentOrgAPIKey(context.Background(), "e1", "o1", CreateKeyRequest{Name: "CI", Scopes: []string{"read"}}, AuthProjectRequestOptions{})
		return err
	}},
	{id: "admin-api POST /api/v1/admin/environments/{environmentId}/organisations/{organisationId}/entitlements/check", path: "/api/v1/admin/environments/e1/organisations/o1/entitlements/check", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.CheckEnvironmentOrgEntitlement(context.Background(), "e1", "o1", EntitlementCheckRequest{Feature: "sso"}, AuthProjectRequestOptions{})
		return err
	}},
	{id: "admin-api POST /api/v1/admin/environments/{environmentId}/organisations/{organisationId}/invitations", path: "/api/v1/admin/environments/e1/organisations/o1/invitations", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.CreateEnvironmentOrgInvitation(context.Background(), "e1", "o1", OrgInvitationCreateRequest{Email: "a@example.com", Role: "member"}, AuthProjectRequestOptions{})
		return err
	}},
	{id: "admin-api PUT /api/v1/admin/environments/{environmentId}/feature-flags/{flagKey}", path: "/api/v1/admin/environments/e1/feature-flags/dark_mode", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.UpsertEnvironmentFeatureFlag(context.Background(), "e1", "dark_mode", UpsertFeatureFlagRequest{Description: "Dark mode"}, AuthProjectRequestOptions{})
		return err
	}},
	{id: "admin-api PUT /api/v1/admin/environments/{environmentId}/organisations/{organisationId}/members/{membershipId}/roles", path: "/api/v1/admin/environments/e1/organisations/o1/members/m1/roles", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.UpdateEnvironmentOrgMemberRoles(context.Background(), "e1", "o1", "m1", OrgMemberRolesUpdateRequest{Role: "admin"}, AuthProjectRequestOptions{})
		return err
	}},
	{id: "admin-api PUT /api/v1/admin/environments/{environmentId}/organisations/{organisationId}/plan", path: "/api/v1/admin/environments/e1/organisations/o1/plan", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.UpsertEnvironmentOrgPlan(context.Background(), "e1", "o1", UpsertOrgPlanRequest{PlanKey: "pro"}, AuthProjectRequestOptions{})
		return err
	}},
	{id: "admin-api PUT /api/v1/admin/environments/{environmentId}/plans/{planKey}", path: "/api/v1/admin/environments/e1/plans/pro", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.UpsertEnvironmentPlan(context.Background(), "e1", "pro", UpsertPlanRequest{Name: "Pro"}, AuthProjectRequestOptions{})
		return err
	}},
	{id: "notification-api DELETE /v1/notifications/environments/{environmentId}/organisations/{organisationId}/webhooks/{webhookId}", path: "/v1/notifications/environments/e1/organisations/o1/webhooks/w1", call: func(e *surfaceEnv) error {
		return e.client.AppNotifications.DeleteCustomerWebhook(context.Background(), "e1", "o1", "w1")
	}},
	{id: "notification-api GET /v1/notifications/environments/{environmentId}/inbox/{recipientSubject}", path: "/v1/notifications/environments/e1/inbox/u1", call: func(e *surfaceEnv) error {
		_, err := e.client.AppNotifications.ListRecipientInbox(context.Background(), "e1", "u1", "o1", true, 25)
		return err
	}},
	{id: "notification-api GET /v1/notifications/environments/{environmentId}/jobs", path: "/v1/notifications/environments/e1/jobs", call: func(e *surfaceEnv) error {
		_, err := e.client.AppNotifications.ListDurableJobs(context.Background(), "e1", ListDurableJobsStatusQueued, "o1", "sync", 20)
		return err
	}},
	{id: "notification-api GET /v1/notifications/environments/{environmentId}/jobs/{jobId}", path: "/v1/notifications/environments/e1/jobs/j1", call: func(e *surfaceEnv) error {
		_, err := e.client.AppNotifications.GetDurableJob(context.Background(), "e1", "j1")
		return err
	}},
	{id: "notification-api GET /v1/notifications/environments/{environmentId}/organisations/{organisationId}/webhooks", path: "/v1/notifications/environments/e1/organisations/o1/webhooks", call: func(e *surfaceEnv) error {
		_, err := e.client.AppNotifications.ListCustomerWebhooks(context.Background(), "e1", "o1")
		return err
	}},
	{id: "notification-api GET /v1/notifications/environments/{environmentId}/organisations/{organisationId}/webhooks/{webhookId}/deliveries", path: "/v1/notifications/environments/e1/organisations/o1/webhooks/w1/deliveries", call: func(e *surfaceEnv) error {
		_, err := e.client.AppNotifications.ListCustomerWebhookDeliveries(context.Background(), "e1", "o1", "w1", 20)
		return err
	}},
	{id: "notification-api GET /v1/notifications/environments/{environmentId}/preferences/{recipientSubject}", path: "/v1/notifications/environments/e1/preferences/u1", call: func(e *surfaceEnv) error {
		_, err := e.client.AppNotifications.GetNotificationPreferences(context.Background(), "e1", "u1")
		return err
	}},
	{id: "notification-api PATCH /v1/notifications/environments/{environmentId}/organisations/{organisationId}/webhooks/{webhookId}", path: "/v1/notifications/environments/e1/organisations/o1/webhooks/w1", call: func(e *surfaceEnv) error {
		_, err := e.client.AppNotifications.UpdateCustomerWebhook(context.Background(), "e1", "o1", "w1", UpdateWebhookRequest{URL: "https://example.com/hook"})
		return err
	}},
	{id: "notification-api POST /v1/notifications/environments/{environmentId}/inbox/{recipientSubject}/read-all", path: "/v1/notifications/environments/e1/inbox/u1/read-all", call: func(e *surfaceEnv) error {
		_, err := e.client.AppNotifications.MarkAllInboxNotificationsRead(context.Background(), "e1", "u1", "o1", MarkAllReadRequest{OrganisationID: "o1"})
		return err
	}},
	{id: "notification-api POST /v1/notifications/environments/{environmentId}/inbox/{recipientSubject}/{notificationId}/read", path: "/v1/notifications/environments/e1/inbox/u1/n1/read", call: func(e *surfaceEnv) error {
		_, err := e.client.AppNotifications.MarkInboxNotificationRead(context.Background(), "e1", "u1", "n1")
		return err
	}},
	{id: "notification-api POST /v1/notifications/environments/{environmentId}/jobs", path: "/v1/notifications/environments/e1/jobs", call: func(e *surfaceEnv) error {
		_, err := e.client.AppNotifications.EnqueueDurableJob(context.Background(), "e1", EnqueueJobRequest{JobKey: "sync", TargetURL: "https://example.com/jobs/sync"})
		return err
	}},
	{id: "notification-api POST /v1/notifications/environments/{environmentId}/jobs/{jobId}/cancel", path: "/v1/notifications/environments/e1/jobs/j1/cancel", call: func(e *surfaceEnv) error {
		_, err := e.client.AppNotifications.CancelDurableJob(context.Background(), "e1", "j1")
		return err
	}},
	{id: "notification-api GET /v1/notifications/environments/{environmentId}/jobs/signing-secret", path: "/v1/notifications/environments/e1/jobs/signing-secret", call: func(e *surfaceEnv) error {
		_, err := e.client.AppNotifications.GetDurableJobSigningSecret(context.Background(), "e1")
		return err
	}},
	{id: "notification-api POST /v1/notifications/environments/{environmentId}/jobs/signing-secret/rotate", path: "/v1/notifications/environments/e1/jobs/signing-secret/rotate", call: func(e *surfaceEnv) error {
		_, err := e.client.AppNotifications.RotateDurableJobSigningSecret(context.Background(), "e1", RotateSigningSecretRequest{})
		return err
	}},
	{id: "notification-api POST /v1/notifications/environments/{environmentId}/jobs/{jobId}/retry", path: "/v1/notifications/environments/e1/jobs/j1/retry", call: func(e *surfaceEnv) error {
		_, err := e.client.AppNotifications.RetryDurableJob(context.Background(), "e1", "j1")
		return err
	}},
	{id: "notification-api POST /v1/notifications/environments/{environmentId}/notify", path: "/v1/notifications/environments/e1/notify", call: func(e *surfaceEnv) error {
		_, err := e.client.AppNotifications.NotifyRecipient(context.Background(), "e1", NotifyRequest{SourceKey: "s1", RecipientSubject: "u1", EventKey: "welcome", Title: "Hi", Body: "Welcome"})
		return err
	}},
	{id: "notification-api POST /v1/notifications/environments/{environmentId}/organisations/{organisationId}/webhooks", path: "/v1/notifications/environments/e1/organisations/o1/webhooks", call: func(e *surfaceEnv) error {
		_, err := e.client.AppNotifications.CreateCustomerWebhook(context.Background(), "e1", "o1", CreateWebhookRequest{URL: "https://example.com/hook", Events: []string{"order.created"}})
		return err
	}},
	{id: "notification-api POST /v1/notifications/environments/{environmentId}/organisations/{organisationId}/webhooks/deliveries/{deliveryId}/replay", path: "/v1/notifications/environments/e1/organisations/o1/webhooks/deliveries/d1/replay", call: func(e *surfaceEnv) error {
		_, err := e.client.AppNotifications.ReplayCustomerWebhookDelivery(context.Background(), "e1", "o1", "d1")
		return err
	}},
	{id: "notification-api POST /v1/notifications/environments/{environmentId}/organisations/{organisationId}/webhooks/emit", path: "/v1/notifications/environments/e1/organisations/o1/webhooks/emit", call: func(e *surfaceEnv) error {
		_, err := e.client.AppNotifications.EmitCustomerWebhookEvent(context.Background(), "e1", "o1", EmitWebhookRequest{EventType: "order.created", Payload: map[string]any{"id": "1"}})
		return err
	}},
	{id: "notification-api PUT /v1/notifications/environments/{environmentId}/preferences/{recipientSubject}", path: "/v1/notifications/environments/e1/preferences/u1", call: func(e *surfaceEnv) error {
		_, err := e.client.AppNotifications.UpdateNotificationPreferences(context.Background(), "e1", "u1", UpdatePreferencesRequest{QuietHoursEnabled: false, Timezone: "UTC"})
		return err
	}},
	{id: "processing-api DELETE /api/v1/processing/environments/{environmentId}/organisations/{organisationId}/search/documents/{docId}", path: "/api/v1/processing/environments/e1/organisations/o1/search/documents/doc1", call: func(e *surfaceEnv) error {
		return e.client.Admin.AuthProjects.DeleteProcessingSearchDocument(context.Background(), "e1", "o1", "doc1", AuthProjectRequestOptions{})
	}},
	{id: "processing-api GET /api/v1/processing/environments/{environmentId}/organisations/{organisationId}/imports/{importId}", path: "/api/v1/processing/environments/e1/organisations/o1/imports/imp1", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.GetProcessingCSVImport(context.Background(), "e1", "o1", "imp1", 25, 1, true, AuthProjectRequestOptions{})
		return err
	}},
	{id: "processing-api GET /api/v1/processing/environments/{environmentId}/pdf/templates", path: "/api/v1/processing/environments/e1/pdf/templates", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.ListProcessingPdfTemplates(context.Background(), "e1", "invoice", AuthProjectRequestOptions{})
		return err
	}},
	{id: "processing-api PATCH /api/v1/processing/environments/{environmentId}/organisations/{organisationId}/imports/{importId}/rows", path: "/api/v1/processing/environments/e1/organisations/o1/imports/imp1/rows", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.PatchProcessingCSVImportRows(context.Background(), "e1", "o1", "imp1", PatchCSVRowsRequest{Rows: []RowPatch{{RowNumber: 1, Values: map[string]string{"email": "a@example.com"}}}}, AuthProjectRequestOptions{})
		return err
	}},
	{id: "processing-api POST /api/v1/processing/environments/{environmentId}/organisations/{organisationId}/exports/csv", path: "/api/v1/processing/environments/e1/organisations/o1/exports/csv", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.ExportProcessingCSV(context.Background(), "e1", "o1", ProcessingCSVExportRequest{Columns: []string{"name"}, Rows: []map[string]any{{"name": "Ada"}}, NeutralizeFormulas: true}, AuthProjectRequestOptions{})
		return err
	}},
	{id: "processing-api POST /api/v1/processing/environments/{environmentId}/organisations/{organisationId}/imports", path: "/api/v1/processing/environments/e1/organisations/o1/imports", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.CreateProcessingCSVImport(context.Background(), "e1", "o1", CreateCSVImportRequest{Filename: "contacts.csv", CSVContent: "email\na@example.com\n"}, AuthProjectRequestOptions{})
		return err
	}},
	{id: "processing-api POST /api/v1/processing/environments/{environmentId}/organisations/{organisationId}/imports/{importId}/commit", path: "/api/v1/processing/environments/e1/organisations/o1/imports/imp1/commit", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.CommitProcessingCSVImport(context.Background(), "e1", "o1", "imp1", CommitCSVImportRequest{}, AuthProjectRequestOptions{})
		return err
	}},
	{id: "processing-api POST /api/v1/processing/environments/{environmentId}/organisations/{organisationId}/imports/{importId}/undo", path: "/api/v1/processing/environments/e1/organisations/o1/imports/imp1/undo", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.UndoProcessingCSVImport(context.Background(), "e1", "o1", "imp1", AuthProjectRequestOptions{})
		return err
	}},
	{id: "processing-api POST /api/v1/processing/environments/{environmentId}/organisations/{organisationId}/search/query", path: "/api/v1/processing/environments/e1/organisations/o1/search/query", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.QueryProcessingSearch(context.Background(), "e1", "o1", SearchQueryRequest{Query: "invoice"}, AuthProjectRequestOptions{})
		return err
	}},
	{id: "processing-api POST /api/v1/processing/environments/{environmentId}/pdf/render", path: "/api/v1/processing/environments/e1/pdf/render", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.RenderProcessingPdf(context.Background(), "e1", RenderPDFRequest{TemplateKey: "invoice"}, AuthProjectRequestOptions{})
		return err
	}},
	{id: "processing-api POST /api/v1/processing/environments/{environmentId}/pdf/templates", path: "/api/v1/processing/environments/e1/pdf/templates", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.PublishProcessingPdfTemplate(context.Background(), "e1", PublishPDFTemplateRequest{TemplateKey: "invoice", Name: "Invoice", HTMLTemplate: "<h1>Hi</h1>"}, AuthProjectRequestOptions{})
		return err
	}},
	{id: "processing-api PUT /api/v1/processing/environments/{environmentId}/organisations/{organisationId}/imports/{importId}/mapping", path: "/api/v1/processing/environments/e1/organisations/o1/imports/imp1/mapping", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.UpdateProcessingCSVImportMapping(context.Background(), "e1", "o1", "imp1", UpdateCSVMappingRequest{Mapping: map[string]string{"col": "email"}}, AuthProjectRequestOptions{})
		return err
	}},
	{id: "processing-api PUT /api/v1/processing/environments/{environmentId}/organisations/{organisationId}/search/documents", path: "/api/v1/processing/environments/e1/organisations/o1/search/documents", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.AuthProjects.IndexProcessingSearchDocuments(context.Background(), "e1", "o1", IndexSearchDocumentsRequest{Documents: []Document{{DocID: "doc1", EntityType: "invoice", Title: "Inv", Body: "Total", RequiredPermissions: []string{}}}}, AuthProjectRequestOptions{})
		return err
	}},
}
