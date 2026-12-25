package custdtest_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	custd "github.com/haakco/custd-sdk-go/v3"
	"github.com/haakco/custd-sdk-go/v3/custdtest"
)

type fakeTranscriptFixture struct {
	EnvironmentID  string `json:"environmentId"`
	AppSlug        string `json:"appSlug"`
	OrganisationID string `json:"organisationId"`
	PrincipalID    string `json:"principalId"`
	Transcripts    struct {
		JWKS struct {
			Request struct {
				Method string `json:"method"`
				Path   string `json:"path"`
			} `json:"request"`
			Response struct {
				Status  int    `json:"status"`
				KeyType string `json:"keyType"`
				KeyUse  string `json:"keyUse"`
			} `json:"response"`
		} `json:"jwks"`
		UnsupportedRoute struct {
			Request struct {
				Method string `json:"method"`
				Path   string `json:"path"`
			} `json:"request"`
			Response struct {
				Status                 int      `json:"status"`
				ExpectedCode           string   `json:"expectedCode"`
				ExpectedDetailContains []string `json:"expectedDetailContains"`
			} `json:"response"`
		} `json:"unsupportedRoute"`
	} `json:"transcripts"`
}

func loadFakeTranscriptFixture(t *testing.T) fakeTranscriptFixture {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "contract-fixtures", "fake-custd-transcripts.json"))
	if err != nil {
		t.Fatalf("read fake-custd-transcripts.json: %v", err)
	}
	var fx fakeTranscriptFixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("unmarshal fake-custd-transcripts.json: %v", err)
	}
	return fx
}

func TestFakeCustdMatchesContractTranscriptsAndEndToEndSDK(t *testing.T) {
	fx := loadFakeTranscriptFixture(t)
	fake := custdtest.NewFakeCustd(custdtest.Options{
		EnvironmentID: fx.EnvironmentID,
		Audience:      "meridian-api",
	})
	client := fake.Client()
	t.Cleanup(func() { _ = client.Close(context.Background()) })

	ctx := context.Background()

	// 1. JWKS & offline ApplicationTokenVerifier against real RS256 signed token.
	jwksReq, err := http.NewRequestWithContext(ctx, fx.Transcripts.JWKS.Request.Method, fake.Issuer()+fx.Transcripts.JWKS.Request.Path, nil)
	if err != nil {
		t.Fatal(err)
	}
	jwksResp, err := fake.Do(jwksReq)
	if err != nil {
		t.Fatal(err)
	}
	if jwksResp.StatusCode != fx.Transcripts.JWKS.Response.Status {
		t.Fatalf("JWKS status = %d, want %d", jwksResp.StatusCode, fx.Transcripts.JWKS.Response.Status)
	}
	var jwksPayload struct {
		Keys []map[string]any `json:"keys"`
	}
	if err := json.NewDecoder(jwksResp.Body).Decode(&jwksPayload); err != nil {
		t.Fatal(err)
	}
	_ = jwksResp.Body.Close()
	if len(jwksPayload.Keys) != 1 || jwksPayload.Keys[0]["kty"] != fx.Transcripts.JWKS.Response.KeyType {
		t.Fatalf("unexpected JWKS payload: %+v", jwksPayload)
	}

	token, err := fake.MintToken(custdtest.FakePrincipal{
		Subject:        fx.PrincipalID,
		OrganisationID: fx.OrganisationID,
		Role:           "clinician",
		Roles:          []string{"clinician", "reviewer"},
		Permissions:    []string{"records.read", "records.write"},
	})
	if err != nil {
		t.Fatalf("MintToken: %v", err)
	}

	verifier, err := client.App.Verifier()
	if err != nil {
		t.Fatalf("App.Verifier(): %v", err)
	}
	principal, err := verifier.Verify(ctx, token)
	if err != nil {
		t.Fatalf("Verify minted token: %v", err)
	}
	if principal.Subject != fx.PrincipalID || principal.OrganisationID != fx.OrganisationID || !principal.HasPermission("records.read") {
		t.Fatalf("principal = %+v", principal)
	}

	// 2. Authority checks: /oauth/authority-check and /api/v1/admin/environments/{envId}/principal-authority.
	tokenDecision, err := client.App.Authority.CheckToken(ctx, custd.ApplicationAuthorityRequest{AccessToken: token})
	if err != nil || !tokenDecision.Authorized || tokenDecision.Reason != "authorized" {
		t.Fatalf("CheckToken allowed: decision=%+v err=%v", tokenDecision, err)
	}
	envDecision, err := client.App.Authority.CheckEnvironmentPrincipal(ctx, custd.AppPrincipalAuthorityRequest{
		OrganisationID: fx.OrganisationID,
		PrincipalID:    fx.PrincipalID,
	})
	if err != nil || !envDecision.Authorized || envDecision.Reason != custd.AppPrincipalAuthorityDecisionReasonAuthorized {
		t.Fatalf("CheckEnvironmentPrincipal allowed: decision=%+v err=%v", envDecision, err)
	}

	fake.RevokeToken(token, "authority_withdrawn")
	revokedTokenDecision, err := client.App.Authority.CheckToken(ctx, custd.ApplicationAuthorityRequest{AccessToken: token})
	if err != nil || revokedTokenDecision.Authorized || revokedTokenDecision.Reason != "authority_withdrawn" {
		t.Fatalf("CheckToken revoked: decision=%+v err=%v", revokedTokenDecision, err)
	}

	suspendedPrincipal := "0190f1a2-0000-7000-8000-000000000002"
	fake.RevokePrincipal(fx.OrganisationID, suspendedPrincipal, custd.AppPrincipalAuthorityDecisionReasonSuspended)
	suspendedDecision, err := client.App.Authority.CheckEnvironmentPrincipal(ctx, custd.AppPrincipalAuthorityRequest{
		OrganisationID: fx.OrganisationID,
		PrincipalID:    suspendedPrincipal,
	})
	if err != nil || suspendedDecision.Authorized || suspendedDecision.Reason != custd.AppPrincipalAuthorityDecisionReasonSuspended {
		t.Fatalf("CheckEnvironmentPrincipal suspended: decision=%+v err=%v", suspendedDecision, err)
	}

	// 3. Files: upload, get, list, download grant, download bytes, delete.
	uploaded, err := client.App.Files.UploadFile(ctx, fx.OrganisationID, strings.NewReader("%PDF-1.7 fake content"), custd.UploadFileOptions{
		Profile:             "document",
		Filename:            "intake.pdf",
		DeclaredContentType: "application/pdf",
		IdempotencyKey:      "upload-1",
	})
	if err != nil {
		t.Fatalf("UploadFile: %v", err)
	}
	if uploaded.OriginalFilename != "intake.pdf" || uploaded.ByteSize != int64(len("%PDF-1.7 fake content")) {
		t.Fatalf("uploaded = %+v", uploaded)
	}
	fetched, err := client.App.Files.GetFile(ctx, fx.OrganisationID, uploaded.FileID)
	if err != nil || fetched.FileID != uploaded.FileID {
		t.Fatalf("GetFile: file=%+v err=%v", fetched, err)
	}
	listed, err := client.App.Files.ListFiles(ctx, fx.OrganisationID, custd.ListFilesOptions{})
	if err != nil || listed.Total != 1 || len(listed.Files) != 1 {
		t.Fatalf("ListFiles: list=%+v err=%v", listed, err)
	}
	grant, err := client.App.Files.CreateDownloadGrant(ctx, fx.OrganisationID, uploaded.FileID, custd.CreateDownloadGrantRequest{
		Disposition: "attachment",
		TTLSeconds:  300,
	})
	if err != nil || grant.GrantToken == "" {
		t.Fatalf("CreateDownloadGrant: grant=%+v err=%v", grant, err)
	}
	download, err := client.App.Files.DownloadFile(ctx, grant.GrantToken, custd.DownloadFileOptions{})
	if err != nil {
		t.Fatalf("DownloadFile: %v", err)
	}
	downloadedBytes, err := io.ReadAll(download.Body)
	_ = download.Body.Close()
	if err != nil || string(downloadedBytes) != "%PDF-1.7 fake content" {
		t.Fatalf("downloaded = %q err=%v", string(downloadedBytes), err)
	}
	if err := client.App.Files.DeleteFile(ctx, fx.OrganisationID, uploaded.FileID); err != nil {
		t.Fatalf("DeleteFile: %v", err)
	}
	afterDelete, err := client.App.Files.ListFiles(ctx, fx.OrganisationID, custd.ListFilesOptions{})
	if err != nil || afterDelete.Total != 0 {
		t.Fatalf("ListFiles after delete: %+v err=%v", afterDelete, err)
	}

	// 4. Notifications: send email (scheduled), send SMS (immediate), status, captured-messages, cancel.
	scheduledAt := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	emailRes, err := client.App.Notifications.SendAppNotification(ctx, fx.EnvironmentID, custd.SendAppNotificationRequest{
		TemplateKey:    "appointment_reminder",
		RecipientEmail: "patient@example.com",
		Variables:      map[string]any{"title": "Checkup", "when": "09:00"},
		SourceKey:      "appt-email-1",
		ScheduledAt:    &scheduledAt,
	})
	if err != nil || emailRes.Channel != "email" || emailRes.State != "scheduled" {
		t.Fatalf("SendAppNotification email: %+v err=%v", emailRes, err)
	}
	smsRes, err := client.App.Notifications.SendAppNotification(ctx, fx.EnvironmentID, custd.SendAppNotificationRequest{
		TemplateKey:    "sms_otp",
		RecipientPhone: "+27820000001",
		Variables:      map[string]any{"code": "123456"},
		SourceKey:      "otp-sms-1",
	})
	if err != nil || smsRes.Channel != "sms" || smsRes.State != "sent" {
		t.Fatalf("SendAppNotification sms: %+v err=%v", smsRes, err)
	}
	status, err := client.App.Notifications.GetAppNotificationStatus(ctx, fx.EnvironmentID, "appt-email-1")
	if err != nil || status.State != "scheduled" || status.Channel != "email" {
		t.Fatalf("GetAppNotificationStatus: %+v err=%v", status, err)
	}
	captured, err := client.App.Notifications.ListCapturedMessages(ctx, fx.EnvironmentID, "", "", time.Time{}, 0)
	if err != nil || len(captured.Messages) != 2 {
		t.Fatalf("ListCapturedMessages: %+v err=%v", captured, err)
	}
	cancelled, err := client.App.Notifications.CancelAppNotification(ctx, fx.EnvironmentID, custd.CancelAppNotificationRequest{
		SourceKey: "appt-email-1",
	})
	if err != nil || cancelled.State != "cancelled" {
		t.Fatalf("CancelAppNotification: %+v err=%v", cancelled, err)
	}
	if got := len(fake.SentNotifications()); got != 2 {
		t.Fatalf("SentNotifications len = %d, want 2", got)
	}

	// 5. Live updates / realtime: publish, grant, status.
	pubRes, err := client.App.Realtime.PublishChanges(ctx, fx.EnvironmentID, custd.AppRealtimePublishBatch{
		Changes: []custd.AppRealtimeChange{{Channel: "run.42", Revision: 1}},
	})
	if err != nil || pubRes.Accepted != 1 {
		t.Fatalf("PublishChanges: %+v err=%v", pubRes, err)
	}
	rtGrant, err := client.App.Realtime.CreateGrant(ctx, fx.EnvironmentID, custd.AppRealtimeGrantRequest{
		Channels:   []string{"run.42"},
		TTLSeconds: 300,
	})
	if err != nil || rtGrant.Token == "" {
		t.Fatalf("CreateGrant: %+v err=%v", rtGrant, err)
	}
	rtStatus, err := client.App.Realtime.GetStatus(ctx, fx.EnvironmentID)
	if err != nil || rtStatus.State != custd.AppRealtimeStateLive || rtStatus.Accepted.LastHour != 1 {
		t.Fatalf("GetStatus: %+v err=%v", rtStatus, err)
	}

	// 6. Audit & usage recording (environment-keyed).
	auditRes, err := client.App.Audit.RecordEnvironmentEvents(ctx, custd.AppAuditEventBatch{
		Events: []custd.AppAuditEvent{{
			EventID:      "evt-1",
			Action:       "record.read",
			ResourceType: "patient_record",
			Outcome:      custd.AppAuditEventOutcomeSuccess,
			OccurredAt:   time.Now().UTC(),
		}},
	})
	if err != nil || auditRes.Recorded != 1 || auditRes.Duplicates != 0 {
		t.Fatalf("RecordEnvironmentEvents: %+v err=%v", auditRes, err)
	}
	usageRes, err := client.App.Usage.RecordEnvironment(ctx, custd.AppUsageBatch{
		Facts: []custd.AppUsageFact{{
			Sequence:   1,
			Meter:      "records_processed",
			Unit:       "count",
			Quantity:   5,
			OccurredAt: time.Now().UTC(),
		}},
	})
	if err != nil || usageRes.Recorded != 1 || len(fake.AuditEvents()) != 1 || len(fake.UsageFacts()) != 1 {
		t.Fatalf("RecordEnvironmentUsage: %+v err=%v", usageRes, err)
	}

	// 7. Unsupported route returns structured 404 naming method and path.
	unsupported := fx.Transcripts.UnsupportedRoute
	req, err := http.NewRequestWithContext(ctx, unsupported.Request.Method, fake.Issuer()+unsupported.Request.Path, bytes.NewReader(nil))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := fake.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != unsupported.Response.Status {
		t.Fatalf("unsupported status = %d, want %d", resp.StatusCode, unsupported.Response.Status)
	}
	var problem map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&problem); err != nil {
		t.Fatal(err)
	}
	if problem["code"] != unsupported.Response.ExpectedCode {
		t.Fatalf("problem code = %v, want %q", problem["code"], unsupported.Response.ExpectedCode)
	}
	detail, _ := problem["detail"].(string)
	for _, needle := range unsupported.Response.ExpectedDetailContains {
		if !strings.Contains(detail, needle) {
			t.Fatalf("problem detail %q missing %q", detail, needle)
		}
	}
}

func TestFakeCustdRunsAsHTTPTestServerWithFromEnvironment(t *testing.T) {
	fake := custdtest.NewFakeCustd()
	server := fake.StartServer()
	t.Cleanup(fake.Close)

	env := map[string]string{
		"CUSTD_API_URL":              server.URL,
		"CUSTD_TOKEN_URL":            server.URL + "/oauth/token",
		"CUSTD_API_AUDIENCE":         "custd-api",
		"CUSTD_APP_CLIENT_ID":        "app-client-1",
		"CUSTD_APP_CLIENT_SECRET":    "app-secret-1",
		"CUSTD_ENVIRONMENT_ID":       fake.EnvironmentID(),
		"CUSTD_ISSUER":               server.URL,
		"CUSTD_APPLICATION_AUDIENCE": fake.Audience(),
	}
	client, err := custd.FromEnvironmentLookup(func(key string) string { return env[key] })
	if err != nil {
		t.Fatalf("FromEnvironmentLookup: %v", err)
	}
	t.Cleanup(func() { _ = client.Close(context.Background()) })

	token, err := fake.MintToken(custdtest.FakePrincipal{
		Subject:        "person-42",
		OrganisationID: "org-42",
		Role:           "admin",
	})
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := client.App.Verifier()
	if err != nil {
		t.Fatal(err)
	}
	principal, err := verifier.Verify(context.Background(), token)
	if err != nil {
		t.Fatalf("Verify over httptest.Server: %v", err)
	}
	if principal.Subject != "person-42" || principal.OrganisationID != "org-42" {
		t.Fatalf("principal = %+v", principal)
	}

	res, err := client.App.Realtime.PublishChanges(context.Background(), fake.EnvironmentID(), custd.AppRealtimePublishBatch{
		Changes: []custd.AppRealtimeChange{{Channel: "ch.1", Revision: 2}},
	})
	if err != nil || res.Accepted != 1 {
		t.Fatalf("PublishChanges over httptest.Server: %+v err=%v", res, err)
	}
}
