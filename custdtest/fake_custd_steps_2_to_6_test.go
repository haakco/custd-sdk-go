package custdtest

import (
	"context"
	"errors"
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
		MembershipID: "mem-1", Subject: "user-1", Role: "administrator", Roles: []string{"administrator"},
		Permissions: []string{"*"}, Email: "ada@example.com", EmailVerified: true,
	})
	fake.AddOrgMember(orgID, custd.OrgMember{
		MembershipID: "mem-2", Subject: "user-2", Role: "member", Roles: []string{"member"},
		Email: "bob@example.com", EmailVerified: true,
	})
	inv, err := client.App.Teams.CreateInvitation(ctx, orgID, custd.OrgInvitationCreateRequest{
		Email: "new@example.com", Role: "member", ActorSubject: "user-1",
	})
	if err != nil || inv.InviteToken == "" {
		t.Fatalf("create invitation failed: %v", err)
	}
	members, err := client.App.Teams.ListMembers(ctx, orgID)
	if err != nil || len(members.Members) != 2 || len(members.Invitations) != 1 {
		t.Fatalf("list members unexpected: %+v err=%v", members, err)
	}
	if _, err := client.App.Teams.UpdateMemberRoles(ctx, orgID, "mem-2", custd.OrgMemberRolesUpdateRequest{Role: "viewer", ActorSubject: "user-1"}); err != nil {
		t.Fatalf("update member roles: %v", err)
	}
	orgs, err := client.App.Teams.ListPrincipalOrganisations(ctx, "user-1")
	if err != nil || len(orgs.Organisations) != 1 {
		t.Fatalf("list principal orgs: %+v err=%v", orgs, err)
	}
	if err := client.App.Teams.RevokeInvitation(ctx, orgID, inv.Invitation.InvitationID, "user-1"); err != nil {
		t.Fatalf("revoke invitation: %v", err)
	}
	if err := client.App.Teams.RemoveMember(ctx, orgID, "mem-2", "user-1"); err != nil {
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
	createdKey, err := client.App.APIKeys.Create(ctx, orgID, custd.CreateKeyRequest{
		Name: "CI", Scopes: []string{"read"}, ActorSubject: "user-1",
	})
	if err != nil || createdKey.RawKey == "" {
		t.Fatalf("create api key: %v", err)
	}
	verified, err := client.App.APIKeys.Verify(ctx, createdKey.RawKey)
	if err != nil || !verified.Valid {
		t.Fatalf("verify api key: %+v err=%v", verified, err)
	}
	if err := client.App.APIKeys.Revoke(ctx, orgID, createdKey.Key.ID, "user-1"); err != nil {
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
	if err := fake.SetJobStatus(job.ID, "needs_attention"); err != nil {
		t.Fatal(err)
	}
	if retried, err := client.App.Jobs.Retry(ctx, job.ID); err != nil || retried.Status != "queued" {
		t.Fatalf("retry job: %+v err=%v", retried, err)
	}

	// Step 5: Plans, Entitlements, Feature Flags
	if _, err := client.App.Entitlements.UpsertPlan(ctx, "pro", custd.UpsertPlanRequest{
		Name: "Pro", Features: []string{"sso"}, Limits: map[string]int64{"seats": 5},
	}); err != nil {
		t.Fatalf("upsert plan: %v", err)
	}
	if _, err := client.App.Entitlements.UpsertOrgPlan(ctx, orgID, custd.UpsertOrgPlanRequest{PlanKey: "pro"}); err != nil {
		t.Fatalf("upsert org plan: %v", err)
	}
	if allowed, err := client.App.Entitlements.May(ctx, orgID, "sso"); err != nil || !allowed {
		t.Fatalf("expected sso entitled: allowed=%v err=%v", allowed, err)
	}
	if allowed, err := client.App.Entitlements.May(ctx, orgID, "enterprise_audit"); err != nil || allowed {
		t.Fatalf("expected enterprise_audit not entitled: allowed=%v err=%v", allowed, err)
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

func TestAppEntitlementsFailClosedOnColdCacheWhenCustdUnavailable(t *testing.T) {
	client := custd.NewClient(&custd.ClientConfig{
		BaseURL:       "https://custd.test",
		APIKey:        "token",
		EnvironmentID: DefaultEnvironmentID,
		HTTPClient:    failingDoer{},
		FlushInterval: time.Hour,
	})
	decision, err := client.App.Entitlements.CheckCached(context.Background(), "org-1", custd.EntitlementCheckRequest{Feature: "pro_reports"})
	if err == nil || decision.Allowed {
		t.Fatalf("expected cold-cache fail-closed error, got decision=%+v err=%v", decision, err)
	}
}

func TestFakeCustdNotifyRealisticChannelRouting(t *testing.T) {
	fake := NewFakeCustd(Options{
		Now: func() time.Time { return time.Date(2026, 6, 1, 23, 30, 0, 0, time.UTC) },
	})
	client := fake.Client()
	ctx := context.Background()

	// Email missing recipientEmail skips and falls through to SMS, returning status="queued".
	smsFallback, err := client.App.Inbox.Notify(ctx, custd.NotifyRequest{
		SourceKey:         "src-sms-1",
		RecipientSubject:  "patient-1",
		EventKey:          "appointment.reminder",
		Title:             "Reminder",
		Body:              "Appointment tomorrow",
		RecipientPhone:    "+27820001111",
		PreferredChannels: []string{"email", "sms"},
	})
	if err != nil {
		t.Fatalf("sms fallback notify failed: %v", err)
	}
	if smsFallback.Status != "queued" || smsFallback.ChosenChannel != "sms" || smsFallback.NotificationID == "" {
		t.Fatalf("unexpected sms fallback result: %+v", smsFallback)
	}
	if len(smsFallback.Attempts) != 2 ||
		smsFallback.Attempts[0].Channel != "email" || smsFallback.Attempts[0].Outcome != "skipped" || smsFallback.Attempts[0].Reason != "missing_recipient_email" ||
		smsFallback.Attempts[1].Channel != "sms" || smsFallback.Attempts[1].Outcome != "queued" || smsFallback.Attempts[1].DeliveryID != smsFallback.NotificationID {
		t.Fatalf("unexpected sms fallback attempts: %+v", smsFallback.Attempts)
	}

	// Email succeeds with status="queued" and deliveryId matching notificationId.
	emailQueued, err := client.App.Inbox.Notify(ctx, custd.NotifyRequest{
		SourceKey:         "src-email-1",
		RecipientSubject:  "patient-2",
		EventKey:          "appointment.reminder",
		Title:             "Reminder",
		Body:              "Appointment tomorrow",
		RecipientEmail:    "patient@example.com",
		PreferredChannels: []string{"email"},
	})
	if err != nil {
		t.Fatalf("email notify failed: %v", err)
	}
	if emailQueued.Status != "queued" || emailQueued.ChosenChannel != "email" || emailQueued.NotificationID == "" {
		t.Fatalf("unexpected email result: %+v", emailQueued)
	}
	if len(emailQueued.Attempts) != 1 || emailQueued.Attempts[0].Outcome != "queued" || emailQueued.Attempts[0].DeliveryID != emailQueued.NotificationID {
		t.Fatalf("unexpected email attempts: %+v", emailQueued.Attempts)
	}

	// Missing templateKey and body skips both email and sms and returns status="failed" with empty chosenChannel/notificationId.
	failed, err := client.App.Inbox.Notify(ctx, custd.NotifyRequest{
		SourceKey:         "src-fail-1",
		RecipientSubject:  "patient-3",
		EventKey:          "appointment.reminder",
		Title:             "Reminder",
		RecipientEmail:    "patient@example.com",
		RecipientPhone:    "+27820001111",
		PreferredChannels: []string{"email", "sms"},
	})
	if err != nil {
		t.Fatalf("failed notify returned transport error: %v", err)
	}
	if failed.Status != "failed" || failed.ChosenChannel != "" || failed.NotificationID != "" {
		t.Fatalf("expected failed result with empty channel/id, got %+v", failed)
	}
	if len(failed.Attempts) != 2 || failed.Attempts[0].Reason != "missing_template" || failed.Attempts[1].Reason != "missing_template" {
		t.Fatalf("expected missing_template skip reasons, got %+v", failed.Attempts)
	}

	// in_app delivers immediately with deliveryId == notificationId.
	inApp, err := client.App.Inbox.Notify(ctx, custd.NotifyRequest{
		SourceKey:         "src-inapp-1",
		RecipientSubject:  "patient-4",
		EventKey:          "welcome",
		Title:             "Welcome",
		Body:              "Hello",
		PreferredChannels: []string{"in_app"},
	})
	if err != nil {
		t.Fatalf("in_app notify failed: %v", err)
	}
	if inApp.Status != "delivered" || inApp.ChosenChannel != "in_app" || inApp.NotificationID == "" {
		t.Fatalf("unexpected in_app result: %+v", inApp)
	}
	if len(inApp.Attempts) != 1 || inApp.Attempts[0].Outcome != "delivered" || inApp.Attempts[0].DeliveryID != inApp.NotificationID {
		t.Fatalf("unexpected in_app attempts: %+v", inApp.Attempts)
	}

	// Quiet hours (non-urgent) schedules AT MOST ONE external channel (never both email and SMS).
	if _, err := client.App.Inbox.UpdatePreferences(ctx, "patient-quiet", custd.UpdatePreferencesRequest{
		QuietHoursEnabled: true,
		QuietHoursStart:   "22:00",
		QuietHoursEnd:     "07:00",
		Timezone:          "UTC",
	}); err != nil {
		t.Fatalf("update quiet prefs: %v", err)
	}
	quietRes, err := client.App.Inbox.Notify(ctx, custd.NotifyRequest{
		SourceKey:         "src-quiet-1",
		RecipientSubject:  "patient-quiet",
		EventKey:          "appointment.reminder",
		Title:             "Reminder",
		Body:              "See you soon",
		RecipientEmail:    "quiet@example.com",
		RecipientPhone:    "+27820002222",
		PreferredChannels: []string{"email", "sms"},
	})
	if err != nil {
		t.Fatalf("quiet notify failed: %v", err)
	}
	if quietRes.Status != "deferred_quiet_hours" || quietRes.DelayedUntil == nil {
		t.Fatalf("expected deferred_quiet_hours with delayedUntil, got %+v", quietRes)
	}
	deferredCount := 0
	for _, att := range quietRes.Attempts {
		if att.Outcome == "deferred_quiet_hours" {
			deferredCount++
		}
	}
	if deferredCount != 1 || quietRes.ChosenChannel != "email" {
		t.Fatalf("expected exactly one external channel scheduled during quiet hours, got %+v", quietRes)
	}

	// Urgent notification bypasses quiet hours.
	urgentTrue := true
	urgentRes, err := client.App.Inbox.Notify(ctx, custd.NotifyRequest{
		SourceKey:         "src-quiet-urgent",
		RecipientSubject:  "patient-quiet",
		EventKey:          "security.alert",
		Title:             "Urgent",
		Body:              "Immediate action required",
		RecipientEmail:    "quiet@example.com",
		RecipientPhone:    "+27820002222",
		Urgent:            &urgentTrue,
		PreferredChannels: []string{"email", "sms"},
	})
	if err != nil {
		t.Fatalf("urgent notify failed: %v", err)
	}
	if urgentRes.Status != "queued" || urgentRes.ChosenChannel != "email" {
		t.Fatalf("expected urgent notify to bypass quiet hours and queue email, got %+v", urgentRes)
	}
}

func TestSearchRefusesADocumentThatDoesNotSayWhoMaySeeIt(t *testing.T) {
	fake := NewFakeCustd()
	client := fake.Client()
	defer func() { _ = client.Close(context.Background()) }()
	index := func(permissions []string) error {
		_, err := client.App.Search.IndexDocuments(context.Background(), "org-1", custd.IndexSearchDocumentsRequest{
			Documents: []custd.Document{{DocID: "d1", EntityType: "note", Title: "Plan", RequiredPermissions: permissions}},
		})
		return err
	}

	var refused *custd.RequestError
	if err := index(nil); !errors.As(err, &refused) || refused.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("a document without permissions: err = %v, want 422", err)
	}
	if err := index([]string{}); err != nil {
		t.Fatalf("a document for the whole organisation: %v", err)
	}
}

func TestFakeCustdRefusesAnOrganisationChangeThatNamesNobody(t *testing.T) {
	fake := NewFakeCustd()
	fake.AddOrgMember("org-1", custd.OrgMember{MembershipID: "mem-1", Subject: "user-1", Role: "member", Permissions: []string{"read"}})
	app, ctx := fake.Client().App, t.Context()

	_, inviteErr := app.Teams.CreateInvitation(ctx, "org-1", custd.OrgInvitationCreateRequest{Email: "a@example.com"})
	_, rolesErr := app.Teams.UpdateMemberRoles(ctx, "org-1", "mem-1", custd.OrgMemberRolesUpdateRequest{Role: "member"})
	_, keyErr := app.APIKeys.Create(ctx, "org-1", custd.CreateKeyRequest{Name: "CI", Scopes: []string{"read"}})
	_, scopeErr := app.APIKeys.Create(ctx, "org-1", custd.CreateKeyRequest{
		Name: "CI", Scopes: []string{"read", "write"}, ActorSubject: "user-1",
	})
	for name, err := range map[string]error{
		"invite": inviteErr, "roles": rolesErr, "key": keyErr, "key scope": scopeErr,
		"remove": app.Teams.RemoveMember(ctx, "org-1", "mem-1", ""),
	} {
		var apiErr *custd.RequestError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusForbidden {
			t.Errorf("%s: got %v, want a 403", name, err)
		}
	}
	created, err := app.APIKeys.Create(ctx, "org-1", custd.CreateKeyRequest{Name: "CI", Scopes: []string{"read"}, ActorSubject: "user-1"})
	if err != nil || created.Key.CreatedBy != "user-1" {
		t.Fatalf("create key: %+v err=%v", created, err)
	}
}

func TestFakeCustdKeepsAPlanInUseAndRotatesTheJobSecret(t *testing.T) {
	app, ctx := NewFakeCustd().Client().App, t.Context()
	if _, err := app.Entitlements.UpsertPlan(ctx, "pro", custd.UpsertPlanRequest{Name: "Pro"}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Entitlements.UpsertOrgPlan(ctx, "org-1", custd.UpsertOrgPlanRequest{PlanKey: "pro"}); err != nil {
		t.Fatal(err)
	}
	var apiErr *custd.RequestError
	if err := app.Entitlements.DeletePlan(ctx, "pro"); !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusConflict {
		t.Fatalf("delete plan in use: %v", err)
	}
	before, beforeErr := app.Jobs.SigningSecret(ctx)
	rotated, rotateErr := app.Jobs.RotateSigningSecret(ctx)
	after, afterErr := app.Jobs.SigningSecret(ctx)
	if err := errors.Join(beforeErr, rotateErr, afterErr); err != nil {
		t.Fatal(err)
	}
	if before.PreviousSigningSecret != "" || before.PreviousSigningSecretExpiresAt != nil {
		t.Fatalf("before rotation should have no previous secret, got %+v", before)
	}
	if rotated.SigningSecret == before.SigningSecret || after.SigningSecret != rotated.SigningSecret {
		t.Fatal("rotating did not replace the signing secret")
	}
	if rotated.PreviousSigningSecret != before.SigningSecret {
		t.Fatalf("rotated previous secret = %q, want %q", rotated.PreviousSigningSecret, before.SigningSecret)
	}
	if rotated.PreviousSigningSecretExpiresAt == nil {
		t.Fatal("rotated previousSigningSecretExpiresAt is nil, want +24h expiry")
	}
	if remaining := time.Until(*rotated.PreviousSigningSecretExpiresAt); remaining < 23*time.Hour || remaining > 25*time.Hour {
		t.Fatalf("rotated previousSigningSecretExpiresAt remaining = %v, want ~24h", remaining)
	}
	if after.PreviousSigningSecret != rotated.PreviousSigningSecret ||
		after.PreviousSigningSecretExpiresAt == nil ||
		!after.PreviousSigningSecretExpiresAt.Equal(*rotated.PreviousSigningSecretExpiresAt) {
		t.Fatalf("subsequent SigningSecret() did not preserve previous secret window: got %+v, want %+v", after, rotated)
	}
}

func assertPrivilegeEscalationRefused(t *testing.T, label string, err error, wantDetail string) {
	t.Helper()
	var apiErr *custd.RequestError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusForbidden {
		t.Errorf("%s: got %v, want 403 privilege_escalation_refused", label, err)
		return
	}
	if apiErr.Problem == nil || apiErr.Problem.Code != "privilege_escalation_refused" {
		t.Errorf("%s: problem = %+v, want code privilege_escalation_refused", label, apiErr.Problem)
		return
	}
	if wantDetail != "" && apiErr.Problem.Detail != wantDetail {
		t.Errorf("%s: detail = %q, want %q", label, apiErr.Problem.Detail, wantDetail)
	}
}

func TestFakeCustdTeamWriteAuthorization(t *testing.T) {
	const orgID = "01950000-0000-7000-8000-000000000301"

	t.Run("viewer is refused on all team writes including viewer targets", func(t *testing.T) {
		fake := NewFakeCustd()
		fake.AddOrgMember(orgID, custd.OrgMember{MembershipID: "mem-admin", Subject: "admin-1", Role: "administrator"})
		fake.AddOrgMember(orgID, custd.OrgMember{MembershipID: "mem-viewer", Subject: "viewer-1", Role: "viewer"})
		fake.AddOrgMember(orgID, custd.OrgMember{MembershipID: "mem-target-viewer", Subject: "viewer-2", Role: "viewer"})
		app, ctx := fake.Client().App, t.Context()

		viewerInv, err := app.Teams.CreateInvitation(ctx, orgID, custd.OrgInvitationCreateRequest{
			Email: "v@example.com", Role: "viewer", ActorSubject: "admin-1",
		})
		if err != nil {
			t.Fatalf("seed viewer invitation: %v", err)
		}

		_, inviteErr := app.Teams.CreateInvitation(ctx, orgID, custd.OrgInvitationCreateRequest{
			Email: "new-v@example.com", Role: "viewer", ActorSubject: "viewer-1",
		})
		revokeErr := app.Teams.RevokeInvitation(ctx, orgID, viewerInv.Invitation.InvitationID, "viewer-1")
		_, updateErr := app.Teams.UpdateMemberRoles(ctx, orgID, "mem-target-viewer", custd.OrgMemberRolesUpdateRequest{
			Role: "viewer", ActorSubject: "viewer-1",
		})
		removeErr := app.Teams.RemoveMember(ctx, orgID, "mem-target-viewer", "viewer-1")

		assertPrivilegeEscalationRefused(t, "viewer invite viewer", inviteErr, "actor may not manage team")
		assertPrivilegeEscalationRefused(t, "viewer revoke viewer invitation", revokeErr, "actor may not manage team")
		assertPrivilegeEscalationRefused(t, "viewer update viewer roles", updateErr, "actor may not manage team")
		assertPrivilegeEscalationRefused(t, "viewer remove viewer", removeErr, "actor may not manage team")
	})

	t.Run("member without team.manage is refused on member and viewer writes but may manage own API keys", func(t *testing.T) {
		fake := NewFakeCustd()
		fake.AddOrgMember(orgID, custd.OrgMember{MembershipID: "mem-admin", Subject: "admin-1", Role: "administrator"})
		fake.AddOrgMember(orgID, custd.OrgMember{
			MembershipID: "mem-actor", Subject: "member-1", Role: "member", Permissions: []string{"read"},
		})
		fake.AddOrgMember(orgID, custd.OrgMember{MembershipID: "mem-target-member", Subject: "member-2", Role: "member"})
		fake.AddOrgMember(orgID, custd.OrgMember{MembershipID: "mem-target-viewer", Subject: "viewer-1", Role: "viewer"})
		app, ctx := fake.Client().App, t.Context()

		memberInv, err := app.Teams.CreateInvitation(ctx, orgID, custd.OrgInvitationCreateRequest{
			Email: "m@example.com", Role: "member", ActorSubject: "admin-1",
		})
		if err != nil {
			t.Fatalf("seed member invitation: %v", err)
		}
		viewerInv, err := app.Teams.CreateInvitation(ctx, orgID, custd.OrgInvitationCreateRequest{
			Email: "v@example.com", Role: "viewer", ActorSubject: "admin-1",
		})
		if err != nil {
			t.Fatalf("seed viewer invitation: %v", err)
		}

		_, invMemberErr := app.Teams.CreateInvitation(ctx, orgID, custd.OrgInvitationCreateRequest{
			Email: "m2@example.com", Role: "member", ActorSubject: "member-1",
		})
		_, invViewerErr := app.Teams.CreateInvitation(ctx, orgID, custd.OrgInvitationCreateRequest{
			Email: "v2@example.com", Role: "viewer", ActorSubject: "member-1",
		})
		revMemberErr := app.Teams.RevokeInvitation(ctx, orgID, memberInv.Invitation.InvitationID, "member-1")
		revViewerErr := app.Teams.RevokeInvitation(ctx, orgID, viewerInv.Invitation.InvitationID, "member-1")
		_, updMemberErr := app.Teams.UpdateMemberRoles(ctx, orgID, "mem-target-member", custd.OrgMemberRolesUpdateRequest{
			Role: "viewer", ActorSubject: "member-1",
		})
		_, updViewerErr := app.Teams.UpdateMemberRoles(ctx, orgID, "mem-target-viewer", custd.OrgMemberRolesUpdateRequest{
			Role: "member", ActorSubject: "member-1",
		})
		remMemberErr := app.Teams.RemoveMember(ctx, orgID, "mem-target-member", "member-1")
		remViewerErr := app.Teams.RemoveMember(ctx, orgID, "mem-target-viewer", "member-1")

		for name, err := range map[string]error{
			"invite member":            invMemberErr,
			"invite viewer":            invViewerErr,
			"revoke member invitation": revMemberErr,
			"revoke viewer invitation": revViewerErr,
			"update member roles":      updMemberErr,
			"update viewer roles":      updViewerErr,
			"remove member":            remMemberErr,
			"remove viewer":            remViewerErr,
		} {
			assertPrivilegeEscalationRefused(t, name, err, "actor may not manage team")
		}

		key, err := app.APIKeys.Create(ctx, orgID, custd.CreateKeyRequest{
			Name: "member-key", Scopes: []string{"read"}, ActorSubject: "member-1",
		})
		if err != nil {
			t.Fatalf("regular member create bounded API key failed: %v", err)
		}
		if err := app.APIKeys.Revoke(ctx, orgID, key.Key.ID, "member-1"); err != nil {
			t.Fatalf("regular member revoke API key failed: %v", err)
		}
	})

	t.Run("member with team.manage may manage member and viewer but cannot escalate to or modify administrator", func(t *testing.T) {
		fake := NewFakeCustd()
		fake.AddOrgMember(orgID, custd.OrgMember{MembershipID: "mem-admin", Subject: "admin-1", Role: "administrator"})
		fake.AddOrgMember(orgID, custd.OrgMember{
			MembershipID: "mem-mgr", Subject: "mgr-1", Role: "member", Permissions: []string{"team.manage"},
		})
		fake.AddOrgMember(orgID, custd.OrgMember{MembershipID: "mem-target-member", Subject: "member-2", Role: "member"})
		fake.AddOrgMember(orgID, custd.OrgMember{MembershipID: "mem-target-viewer", Subject: "viewer-1", Role: "viewer"})
		app, ctx := fake.Client().App, t.Context()

		adminInv, err := app.Teams.CreateInvitation(ctx, orgID, custd.OrgInvitationCreateRequest{
			Email: "admin2@example.com", Role: "administrator", ActorSubject: "admin-1",
		})
		if err != nil {
			t.Fatalf("seed admin invitation: %v", err)
		}

		// Allowed on member/viewer targets.
		mInv, err := app.Teams.CreateInvitation(ctx, orgID, custd.OrgInvitationCreateRequest{
			Email: "m@example.com", Role: "member", ActorSubject: "mgr-1",
		})
		if err != nil {
			t.Fatalf("mgr invite member: %v", err)
		}
		vInv, err := app.Teams.CreateInvitation(ctx, orgID, custd.OrgInvitationCreateRequest{
			Email: "v@example.com", Role: "viewer", ActorSubject: "mgr-1",
		})
		if err != nil {
			t.Fatalf("mgr invite viewer: %v", err)
		}
		if err := app.Teams.RevokeInvitation(ctx, orgID, mInv.Invitation.InvitationID, "mgr-1"); err != nil {
			t.Fatalf("mgr revoke member invitation: %v", err)
		}
		if err := app.Teams.RevokeInvitation(ctx, orgID, vInv.Invitation.InvitationID, "mgr-1"); err != nil {
			t.Fatalf("mgr revoke viewer invitation: %v", err)
		}
		if _, err := app.Teams.UpdateMemberRoles(ctx, orgID, "mem-target-viewer", custd.OrgMemberRolesUpdateRequest{
			Role: "member", ActorSubject: "mgr-1",
		}); err != nil {
			t.Fatalf("mgr promote viewer to member: %v", err)
		}
		if _, err := app.Teams.UpdateMemberRoles(ctx, orgID, "mem-target-member", custd.OrgMemberRolesUpdateRequest{
			Role: "viewer", ActorSubject: "mgr-1",
		}); err != nil {
			t.Fatalf("mgr demote member to viewer: %v", err)
		}
		if err := app.Teams.RemoveMember(ctx, orgID, "mem-target-viewer", "mgr-1"); err != nil {
			t.Fatalf("mgr remove viewer: %v", err)
		}
		if err := app.Teams.RemoveMember(ctx, orgID, "mem-target-member", "mgr-1"); err != nil {
			t.Fatalf("mgr remove member: %v", err)
		}

		// Refused on administrator grants and targets.
		_, invAdminErr := app.Teams.CreateInvitation(ctx, orgID, custd.OrgInvitationCreateRequest{
			Email: "escalate@example.com", Role: "administrator", ActorSubject: "mgr-1",
		})
		_, invAdminRolesErr := app.Teams.CreateInvitation(ctx, orgID, custd.OrgInvitationCreateRequest{
			Email: "escalate2@example.com", Role: "member", Roles: []string{"member", "administrator"}, ActorSubject: "mgr-1",
		})
		revAdminInvErr := app.Teams.RevokeInvitation(ctx, orgID, adminInv.Invitation.InvitationID, "mgr-1")
		_, promoteSelfErr := app.Teams.UpdateMemberRoles(ctx, orgID, "mem-mgr", custd.OrgMemberRolesUpdateRequest{
			Role: "administrator", ActorSubject: "mgr-1",
		})
		_, demoteAdminErr := app.Teams.UpdateMemberRoles(ctx, orgID, "mem-admin", custd.OrgMemberRolesUpdateRequest{
			Role: "member", ActorSubject: "mgr-1",
		})
		removeAdminErr := app.Teams.RemoveMember(ctx, orgID, "mem-admin", "mgr-1")

		for name, err := range map[string]error{
			"invite administrator":            invAdminErr,
			"invite administrator in roles":   invAdminRolesErr,
			"revoke administrator invitation": revAdminInvErr,
			"promote to administrator":        promoteSelfErr,
			"demote administrator":            demoteAdminErr,
			"remove administrator":            removeAdminErr,
		} {
			assertPrivilegeEscalationRefused(t, name, err, "")
		}
	})

	t.Run("non-member actorSubject is refused on all team writes", func(t *testing.T) {
		fake := NewFakeCustd()
		fake.AddOrgMember(orgID, custd.OrgMember{MembershipID: "mem-admin", Subject: "admin-1", Role: "administrator"})
		fake.AddOrgMember(orgID, custd.OrgMember{MembershipID: "mem-viewer", Subject: "viewer-1", Role: "viewer"})
		app, ctx := fake.Client().App, t.Context()

		inv, err := app.Teams.CreateInvitation(ctx, orgID, custd.OrgInvitationCreateRequest{
			Email: "v@example.com", Role: "viewer", ActorSubject: "admin-1",
		})
		if err != nil {
			t.Fatalf("seed invitation: %v", err)
		}

		_, inviteErr := app.Teams.CreateInvitation(ctx, orgID, custd.OrgInvitationCreateRequest{
			Email: "outsider@example.com", Role: "viewer", ActorSubject: "outsider-1",
		})
		revokeErr := app.Teams.RevokeInvitation(ctx, orgID, inv.Invitation.InvitationID, "outsider-1")
		_, updateErr := app.Teams.UpdateMemberRoles(ctx, orgID, "mem-viewer", custd.OrgMemberRolesUpdateRequest{
			Role: "viewer", ActorSubject: "outsider-1",
		})
		removeErr := app.Teams.RemoveMember(ctx, orgID, "mem-viewer", "outsider-1")

		for name, err := range map[string]error{
			"invite": inviteErr,
			"revoke": revokeErr,
			"update": updateErr,
			"remove": removeErr,
		} {
			assertPrivilegeEscalationRefused(t, "non-member "+name, err, "")
		}
	})

	t.Run("administrator is allowed on all team writes including administrator targets", func(t *testing.T) {
		fake := NewFakeCustd()
		fake.AddOrgMember(orgID, custd.OrgMember{MembershipID: "mem-admin-1", Subject: "admin-1", Role: "administrator"})
		fake.AddOrgMember(orgID, custd.OrgMember{
			MembershipID: "mem-admin-2", Subject: "admin-2", Role: "member", Roles: []string{"member", "administrator"},
		})
		fake.AddOrgMember(orgID, custd.OrgMember{MembershipID: "mem-member", Subject: "member-1", Role: "member"})
		app, ctx := fake.Client().App, t.Context()

		inv, err := app.Teams.CreateInvitation(ctx, orgID, custd.OrgInvitationCreateRequest{
			Email: "new-admin@example.com", Role: "administrator", ActorSubject: "admin-2",
		})
		if err != nil {
			t.Fatalf("admin (via roles slice) invite administrator: %v", err)
		}
		if err := app.Teams.RevokeInvitation(ctx, orgID, inv.Invitation.InvitationID, "admin-1"); err != nil {
			t.Fatalf("admin revoke administrator invitation: %v", err)
		}
		if _, err := app.Teams.UpdateMemberRoles(ctx, orgID, "mem-member", custd.OrgMemberRolesUpdateRequest{
			Role: "administrator", ActorSubject: "admin-1",
		}); err != nil {
			t.Fatalf("admin promote member to administrator: %v", err)
		}
		if _, err := app.Teams.UpdateMemberRoles(ctx, orgID, "mem-admin-2", custd.OrgMemberRolesUpdateRequest{
			Role: "member", ActorSubject: "admin-1",
		}); err != nil {
			t.Fatalf("admin demote administrator: %v", err)
		}
		if err := app.Teams.RemoveMember(ctx, orgID, "mem-member", "admin-1"); err != nil {
			t.Fatalf("admin remove administrator: %v", err)
		}
	})
}
