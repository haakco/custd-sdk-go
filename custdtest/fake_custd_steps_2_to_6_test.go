package custdtest

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	custd "github.com/haakco/custd-sdk-go/v3"
)

func TestFakeCustdSteps2To6EndToEnd(t *testing.T) {
	fake := NewFakeCustd()
	client := fake.Client()
	ctx := context.Background()
	orgID := "01950000-0000-7000-8000-000000000201"

	// Step 2: Teams
	fake.AddOrgMember(orgID, custd.OrgMember{
		MembershipID: "mem-1", Subject: "user-1", Role: "owner", Roles: []string{"owner"},
	})
	inv, err := client.App.Teams.CreateInvitation(ctx, orgID, custd.OrgInvitationCreateRequest{
		Email: "new@example.com", Role: "member",
	})
	if err != nil || inv.InviteToken == "" {
		t.Fatalf("create invitation failed: %v", err)
	}
	members, err := client.App.Teams.ListMembers(ctx, orgID)
	if err != nil || len(members.Members) != 1 || len(members.Invitations) != 1 {
		t.Fatalf("list members unexpected: %+v err=%v", members, err)
	}
	if _, err := client.App.Teams.UpdateMemberRoles(ctx, orgID, "mem-1", custd.OrgMemberRolesUpdateRequest{Role: "admin"}); err != nil {
		t.Fatalf("update member roles: %v", err)
	}
	orgs, err := client.App.Teams.ListPrincipalOrganisations(ctx, "user-1")
	if err != nil || len(orgs.Organisations) != 1 {
		t.Fatalf("list principal orgs: %+v err=%v", orgs, err)
	}
	if err := client.App.Teams.RevokeInvitation(ctx, orgID, inv.Invitation.InvitationID); err != nil {
		t.Fatalf("revoke invitation: %v", err)
	}
	if err := client.App.Teams.RemoveMember(ctx, orgID, "mem-1"); err != nil {
		t.Fatalf("remove member: %v", err)
	}

	// Step 3: Notification Centre (Notify, Inbox, Preferences)
	notified, err := client.App.Inbox.Notify(ctx, custd.NotifyRequest{
		SourceKey: "src-1", RecipientSubject: "user-1", EventKey: "welcome", Title: "Hello", Body: "World",
	})
	if err != nil || notified.NotificationID == "" {
		t.Fatalf("notify: %+v err=%v", notified, err)
	}
	inbox, err := client.App.Inbox.List(ctx, "user-1", orgID, true, 10)
	if err != nil || inbox.UnreadCount != 1 {
		t.Fatalf("inbox list: %+v err=%v", inbox, err)
	}
	if _, err := client.App.Inbox.MarkRead(ctx, "user-1", notified.NotificationID); err != nil {
		t.Fatalf("mark read: %v", err)
	}
	if _, err := client.App.Inbox.MarkAllRead(ctx, "user-1", orgID, custd.MarkAllReadRequest{}); err != nil {
		t.Fatalf("mark all read: %v", err)
	}
	if _, err := client.App.Inbox.UpdatePreferences(ctx, "user-1", custd.UpdatePreferencesRequest{
		QuietHoursEnabled: true, Timezone: "UTC",
	}); err != nil {
		t.Fatalf("update prefs: %v", err)
	}
	prefs, err := client.App.Inbox.GetPreferences(ctx, "user-1")
	if err != nil || !prefs.QuietHoursEnabled {
		t.Fatalf("get prefs: %+v err=%v", prefs, err)
	}

	// Step 4: Customer API Keys, Org Audit, Webhooks, Durable Jobs
	createdKey, err := client.App.APIKeys.Create(ctx, orgID, custd.CreateKeyRequest{Name: "CI", Scopes: []string{"read"}})
	if err != nil || createdKey.RawKey == "" {
		t.Fatalf("create api key: %v", err)
	}
	verified, err := client.App.APIKeys.Verify(ctx, createdKey.RawKey)
	if err != nil || !verified.Valid {
		t.Fatalf("verify api key: %+v err=%v", verified, err)
	}
	if err := client.App.APIKeys.Revoke(ctx, orgID, createdKey.Key.ID); err != nil {
		t.Fatalf("revoke api key: %v", err)
	}
	if v2, _ := client.App.APIKeys.Verify(ctx, createdKey.RawKey); v2.Valid {
		t.Fatalf("expected revoked key invalid")
	}

	if _, err := client.App.Audit.RecordEnvironmentEvents(ctx, custd.AppAuditEventBatch{
		Events: []custd.AppAuditEvent{{EventID: "ev-1", Action: "doc.update", ResourceType: "doc", Outcome: custd.AppAuditOutcomeSuccess}},
	}); err != nil {
		t.Fatalf("record audit: %v", err)
	}
	orgAudit, err := client.App.Audit.ListOrgEvents(ctx, orgID, "", "doc.update", "", 10)
	if err != nil || len(orgAudit.Events) != 1 {
		t.Fatalf("list org audit: %+v err=%v", orgAudit, err)
	}

	wh, err := client.App.Webhooks.Create(ctx, orgID, custd.CreateWebhookRequest{
		URL: "https://customer.example/hook", Events: []string{"invoice.paid"},
	})
	if err != nil || wh.SigningSecret == "" {
		t.Fatalf("create webhook: %v", err)
	}
	emitted, err := client.App.Webhooks.Emit(ctx, orgID, custd.EmitWebhookRequest{
		EventType: "invoice.paid", Payload: map[string]any{"id": "inv-1"},
	})
	if err != nil || emitted.MatchedCount != 1 {
		t.Fatalf("emit webhook: %+v err=%v", emitted, err)
	}
	if _, err := client.App.Webhooks.ReplayDelivery(ctx, orgID, emitted.Deliveries[0].ID); err != nil {
		t.Fatalf("replay delivery: %v", err)
	}
	if err := client.App.Webhooks.Delete(ctx, orgID, wh.ID); err != nil {
		t.Fatalf("delete webhook: %v", err)
	}

	job, err := client.App.Jobs.Enqueue(ctx, custd.EnqueueJobRequest{
		JobKey: "sync", TargetURL: "https://app.example/jobs/sync",
	})
	if err != nil || job.Status != "queued" {
		t.Fatalf("enqueue job: %+v err=%v", job, err)
	}
	if cancelled, err := client.App.Jobs.Cancel(ctx, job.ID); err != nil || cancelled.Status != "cancelled" {
		t.Fatalf("cancel job: %+v err=%v", cancelled, err)
	}
	if retried, err := client.App.Jobs.Retry(ctx, job.ID); err != nil || retried.Status != "queued" {
		t.Fatalf("retry job: %+v err=%v", retried, err)
	}

	// Step 5: Plans, Entitlements (including cached fail-open), Feature Flags
	if _, err := client.App.Entitlements.UpsertPlan(ctx, "pro", custd.UpsertPlanRequest{
		Name: "Pro", Features: []string{"sso"}, Limits: map[string]int64{"seats": 5},
	}); err != nil {
		t.Fatalf("upsert plan: %v", err)
	}
	if _, err := client.App.Entitlements.UpsertOrgPlan(ctx, orgID, custd.UpsertOrgPlanRequest{PlanKey: "pro"}); err != nil {
		t.Fatalf("upsert org plan: %v", err)
	}
	if !client.App.Entitlements.May(ctx, orgID, "sso") {
		t.Fatalf("expected sso entitled")
	}
	if client.App.Entitlements.May(ctx, orgID, "enterprise_audit") {
		t.Fatalf("expected enterprise_audit not entitled")
	}
	defEnabled := false
	if _, err := client.App.FeatureFlags.Upsert(ctx, "dark_mode", custd.UpsertFeatureFlagRequest{
		Description: "Dark mode", DefaultEnabled: &defEnabled, OrgOverrides: map[string]bool{orgID: true},
	}); err != nil {
		t.Fatalf("upsert flag: %v", err)
	}
	if enabled, err := client.App.FeatureFlags.IsEnabled(ctx, orgID, "dark_mode", false); err != nil || !enabled {
		t.Fatalf("expected dark_mode enabled via org override: enabled=%v err=%v", enabled, err)
	}

	// Step 6: Search, CSV Import/Export, PDF
	if _, err := client.App.Search.IndexDocuments(ctx, orgID, custd.IndexSearchDocumentsRequest{
		Documents: []custd.Document{{DocID: "d1", EntityType: "invoice", Title: "Acme Invoice", Body: "Total $50", RequiredPermissions: []string{"billing.read"}}},
	}); err != nil {
		t.Fatalf("index search: %v", err)
	}
	res, err := client.App.Search.Query(ctx, orgID, custd.SearchQueryRequest{
		Query: "Acme", CallerPermissions: []string{"billing.read"},
	})
	if err != nil || res.Total != 1 {
		t.Fatalf("search query: %+v err=%v", res, err)
	}
	imp, err := client.App.Imports.Create(ctx, orgID, custd.CreateCSVImportRequest{
		Filename: "contacts.csv", CSVContent: "email\na@example.com\n",
	})
	if err != nil || imp.TotalRows != 1 {
		t.Fatalf("csv import create: %+v err=%v", imp, err)
	}
	if _, err := client.App.Imports.Commit(ctx, orgID, imp.ImportID, custd.CommitCSVImportRequest{}); err != nil {
		t.Fatalf("csv import commit: %v", err)
	}
	if _, err := client.App.Imports.Undo(ctx, orgID, imp.ImportID); err != nil {
		t.Fatalf("csv import undo: %v", err)
	}
	exported, err := client.App.Imports.ExportCSV(ctx, orgID, custd.ProcessingCSVExportRequest{
		Filename: "out.csv", Columns: []string{"note"}, Rows: []map[string]any{{"note": "=SUM(A1:A2)"}}, NeutralizeFormulas: true,
	})
	if err != nil || !strings.Contains(string(exported.Data), "'=SUM(A1:A2)") {
		t.Fatalf("csv export: data=%q err=%v", string(exported.Data), err)
	}
	if _, err := client.App.PDF.PublishTemplate(ctx, custd.PublishPDFTemplateRequest{
		TemplateKey: "invoice", Name: "Invoice", HTMLTemplate: "<h1>{{total}}</h1>",
	}); err != nil {
		t.Fatalf("publish pdf template: %v", err)
	}
	pdf, err := client.App.PDF.Render(ctx, custd.RenderPDFRequest{TemplateKey: "invoice"})
	if err != nil || pdf.ByteSize == 0 {
		t.Fatalf("render pdf: %+v err=%v", pdf, err)
	}
}

type failingDoer struct{}

func (failingDoer) Do(*http.Request) (*http.Response, error) {
	return nil, context.DeadlineExceeded
}

func TestAppEntitlementsFailOpenWhenCustdUnavailable(t *testing.T) {
	client := custd.NewClient(&custd.ClientConfig{
		BaseURL:       "https://custd.test",
		APIKey:        "token",
		EnvironmentID: DefaultEnvironmentID,
		HTTPClient:    failingDoer{},
		FlushInterval: time.Hour,
	})
	decision := client.App.Entitlements.CheckCached(context.Background(), "org-1", custd.EntitlementCheckRequest{Feature: "pro_reports"})
	if !decision.Allowed || decision.Reason != "fail_open_unavailable" {
		t.Fatalf("expected fail-open allow, got %+v", decision)
	}
}
