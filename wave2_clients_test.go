package custd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAppNotificationsUseRootV1PathNotAPIV1(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"templates":[]}`)
	client := newAdminTestClient(t, doer, "https://custd.example.com")

	if _, err := client.AppNotifications.ListAppNotificationTemplates(t.Context(), "env-1"); err != nil {
		t.Fatalf("ListAppNotificationTemplates: %v", err)
	}
	want := "https://custd.example.com/v1/notifications/environments/env-1/templates"
	if got := doer.requests[0].URL; got != want {
		t.Fatalf("URL = %q, want %q", got, want)
	}
}

func TestAppNotificationsFixturesDecode(t *testing.T) {
	var fx struct {
		Template        AppNotificationTemplate         `json:"template"`
		PreviewResponse RenderedAppNotificationTemplate `json:"previewResponse"`
		SMSProviderView AppSMSProviderView              `json:"smsProviderView"`
		SendResult      AppNotificationSendResult       `json:"sendResult"`
		CancelResult    AppNotificationCancelResult     `json:"cancelResult"`
		DeliveryStatus  AppNotificationDeliveryStatus   `json:"deliveryStatus"`
	}
	if err := json.Unmarshal(readContractFixture(t, "app-notifications.json"), &fx); err != nil {
		t.Fatalf("decode app-notifications.json: %v", err)
	}
	if fx.Template.TemplateKey != "appointment_reminder" || fx.SendResult.SourceKey != "appt-123-24h" ||
		fx.CancelResult.State != "cancelled" || fx.DeliveryStatus.EnvironmentID != "01950000-0000-7000-8000-000000000030" ||
		fx.SMSProviderView.ProviderSlug != "bulksms" || fx.PreviewResponse.Channel != "email" {
		t.Fatalf("unexpected fixture decode: %+v", fx)
	}
}

func TestFilesUploadAndReplaceSendHeadersAndQueryParams(t *testing.T) {
	doer := newCaptureDoer(http.StatusCreated, `{"fileId":"file-1","originalFilename":"doc.pdf"}`)
	client := newAdminTestClient(t, doer, "https://custd.example.com")

	const digest = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if _, err := client.Files.UploadFile(t.Context(), "org-1", bytes.NewReader([]byte("hello")), UploadFileOptions{
		Profile:             "document",
		Filename:            "doc.pdf",
		DeclaredContentType: "application/pdf",
		IdempotencyKey:      "idem-123",
		SHA256Hex:           digest,
	}); err != nil {
		t.Fatalf("UploadFile: %v", err)
	}
	req := doer.requests[0]
	if req.Method != http.MethodPost {
		t.Fatalf("method = %s, want POST", req.Method)
	}
	for _, part := range []string{
		"/api/v1/files/organisations/org-1/files?",
		"profile=document",
		"filename=doc.pdf",
		"declaredContentType=application%2Fpdf",
	} {
		if !strings.Contains(req.URL, part) {
			t.Fatalf("URL %q missing %q", req.URL, part)
		}
	}
	if req.Header("Idempotency-Key") != "idem-123" {
		t.Fatalf("Idempotency-Key = %q", req.Header("Idempotency-Key"))
	}
	if req.Header("X-Content-SHA256") != digest {
		t.Fatalf("X-Content-SHA256 = %q", req.Header("X-Content-SHA256"))
	}
	if req.Header("Content-Type") != "application/octet-stream" {
		t.Fatalf("Content-Type = %q", req.Header("Content-Type"))
	}
	if string(req.Body) != "hello" {
		t.Fatalf("body = %q, want hello", string(req.Body))
	}

	if _, err := client.Files.ReplaceFileContent(t.Context(), "org-1", "file-1", bytes.NewReader([]byte("world")), ReplaceFileContentOptions{
		Filename:            "doc-v2.pdf",
		DeclaredContentType: "application/pdf",
		SHA256Hex:           digest,
	}); err != nil {
		t.Fatalf("ReplaceFileContent: %v", err)
	}
	rep := doer.requests[1]
	if rep.Method != http.MethodPut || !strings.Contains(rep.URL, "/files/file-1/content?") ||
		rep.Header("X-Content-SHA256") != digest || string(rep.Body) != "world" {
		t.Fatalf("unexpected replace request: %+v", rep)
	}
}

func TestFilesDownloadAndExportStreamBytesAndRespectAuthFlag(t *testing.T) {
	var seenAuth []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = append(seenAuth, r.Header.Get("Authorization"))
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/v1/files/downloads/tok-ok"):
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write([]byte("%PDF-1.7"))
		case strings.HasPrefix(r.URL.Path, "/api/v1/files/downloads/tok-missing"):
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"type":"about:blank","title":"Not Found","status":404,"detail":"grant expired"}`))
		case r.URL.Path == "/api/v1/files/organisations/org-1/export":
			w.Header().Set("Content-Type", "application/gzip")
			_, _ = w.Write([]byte{0x1f, 0x8b, 0x08})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewClient(&ClientConfig{BaseURL: srv.URL, APIKey: "secret-tok"})
	defer func() { _ = client.Close(t.Context()) }()

	dl, err := client.Files.DownloadFile(t.Context(), "tok-ok", DownloadFileOptions{OrganisationID: "org-1"})
	if err != nil {
		t.Fatalf("DownloadFile (unauth): %v", err)
	}
	got, _ := io.ReadAll(dl.Body)
	_ = dl.Body.Close()
	if string(got) != "%PDF-1.7" || dl.ContentType != "application/pdf" {
		t.Fatalf("download = (%q, %q)", string(got), dl.ContentType)
	}

	dlAuth, err := client.Files.DownloadFile(t.Context(), "tok-ok", DownloadFileOptions{SendAuthorization: true})
	if err != nil {
		t.Fatalf("DownloadFile (auth): %v", err)
	}
	_ = dlAuth.Body.Close()

	exp, err := client.Files.ExportOrganisationFiles(t.Context(), "org-1")
	if err != nil {
		t.Fatalf("ExportOrganisationFiles: %v", err)
	}
	expBytes, _ := io.ReadAll(exp.Body)
	_ = exp.Body.Close()
	if len(expBytes) != 3 || exp.ContentType != "application/gzip" {
		t.Fatalf("export = (%x, %q)", expBytes, exp.ContentType)
	}

	if seenAuth[0] != "" || seenAuth[1] != "Bearer secret-tok" || seenAuth[2] != "Bearer secret-tok" {
		t.Fatalf("seen Authorization headers = %#v", seenAuth)
	}

	if _, err := client.Files.DownloadFile(t.Context(), "tok-missing", DownloadFileOptions{}); err == nil {
		t.Fatal("expected error for 404 grant")
	} else if !strings.Contains(err.Error(), "grant expired") {
		t.Fatalf("error = %v, want problem detail", err)
	}
}

func TestBulkImportFilesChunksLookupSkipsExistingAndBoundsConcurrency(t *testing.T) {
	const totalItems = 505
	var lookupBatches []int
	var uploaded atomic.Int64
	var active atomic.Int64
	var peak atomic.Int64

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/files/organisations/org-1/files/lookup-idempotency":
			var req LookupIdempotencyKeysRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode lookup: %v", err)
			}
			lookupBatches = append(lookupBatches, len(req.Keys))
			var matches []IdempotencyFileMatch
			for _, k := range req.Keys {
				if k == "k-000" || k == "k-501" {
					matches = append(matches, IdempotencyFileMatch{
						IdempotencyKey: k,
						File:           FileRecord{FileID: "existing-" + k},
					})
				}
			}
			_ = json.NewEncoder(w).Encode(LookupIdempotencyKeysResponse{Matches: matches})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/files/organisations/org-1/files":
			cur := active.Add(1)
			for {
				prev := peak.Load()
				if cur <= prev || peak.CompareAndSwap(prev, cur) {
					break
				}
			}
			defer active.Add(-1)
			if r.Header.Get("Idempotency-Key") == "k-003" {
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = w.Write([]byte(`{"type":"about:blank","title":"Invalid","status":422,"detail":"bad file"}`))
				return
			}
			uploaded.Add(1)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"fileId":"uploaded"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewClient(&ClientConfig{BaseURL: srv.URL, APIKey: "tok"})
	defer func() { _ = client.Close(t.Context()) }()

	items := make([]BulkImportItem, 0, totalItems)
	for i := range totalItems {
		key := fmt.Sprintf("k-%03d", i)
		items = append(items, BulkImportItem{
			IdempotencyKey: key,
			Filename:       key + ".bin",
			ContentType:    "application/octet-stream",
			Profile:        "document",
			Open: func() (io.ReadCloser, error) {
				if key == "k-004" {
					return nil, errors.New("disk read error")
				}
				return io.NopCloser(strings.NewReader("payload")), nil
			},
		})
	}

	res, err := client.Files.BulkImportFiles(t.Context(), "org-1", items)
	if err != nil {
		t.Fatalf("BulkImportFiles: %v", err)
	}
	if len(lookupBatches) != 2 || lookupBatches[0] != 500 || lookupBatches[1] != 5 {
		t.Fatalf("lookup batch sizes = %v, want [500 5]", lookupBatches)
	}
	if res.Skipped != 2 || res.Uploaded != totalItems-4 || len(res.Failed) != 2 {
		t.Fatalf("result = %+v, want skipped=2 uploaded=%d failed=2", res, totalItems-4)
	}
	if peak.Load() > 4 {
		t.Fatalf("peak concurrency = %d, want <= 4", peak.Load())
	}
	if res.Duration <= 0 {
		t.Fatalf("duration = %s, want > 0", res.Duration)
	}
}

func TestSecretBearingTypesRedactInStringAndLogValue(t *testing.T) {
	const secret = "sk-super-secret-value-never-log"

	cases := []struct {
		name string
		val  any
		lv   slog.Value
	}{
		{
			name: "PutProjectSecretRequest",
			val:  PutProjectSecretRequest{CompanyID: "co-1", Purpose: "vision", Value: secret},
			lv:   PutProjectSecretRequest{CompanyID: "co-1", Purpose: "vision", Value: secret}.LogValue(),
		},
		{
			name: "IssuedBucketCredential",
			val:  IssuedBucketCredential{CredentialID: "c-1", AccessKeyHint: "AKIA...", SecretAccessKey: secret},
			lv:   IssuedBucketCredential{CredentialID: "c-1", AccessKeyHint: "AKIA...", SecretAccessKey: secret}.LogValue(),
		},
		{
			name: "AppSMSProviderView",
			val:  AppSMSProviderView{ID: "p-1", EnvironmentID: "env-1", ProviderSlug: "bulksms", CallbackToken: secret},
			lv:   AppSMSProviderView{ID: "p-1", EnvironmentID: "env-1", ProviderSlug: "bulksms", CallbackToken: secret}.LogValue(),
		},
		{
			name: "PrincipalImportRow",
			val:  PrincipalImportRow{Email: "a@example.com", PasswordHash: secret},
			lv:   PrincipalImportRow{Email: "a@example.com", PasswordHash: secret}.LogValue(),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := fmt.Sprint(tc.val); strings.Contains(got, secret) || !strings.Contains(got, "[REDACTED]") {
				t.Fatalf("String() = %q", got)
			}
			if got := tc.lv.String(); strings.Contains(got, secret) || !strings.Contains(got, "[REDACTED]") {
				t.Fatalf("LogValue() = %q", got)
			}
		})
	}
}

func TestProjectSecretsFixturesAndCompanyIDQuery(t *testing.T) {
	var fx struct {
		Metadata       ProjectSecretMetadata              `json:"secretMetadata"`
		DeleteResponse DeleteProjectSecretResponse        `json:"deleteSecretResponse"`
		Binding        ProjectSecretBinding               `json:"bindingMetadata"`
		RevokeResponse RevokeProjectSecretBindingResponse `json:"revokeBindingResponse"`
	}
	if err := json.Unmarshal(readContractFixture(t, "project-secrets.json"), &fx); err != nil {
		t.Fatalf("decode project-secrets.json: %v", err)
	}
	if fx.Metadata.Name != "openai-vision" || fx.Binding.ConsumerService != "processing-api" {
		t.Fatalf("unexpected fixture decode: %+v", fx)
	}

	doer := newCaptureDoer(http.StatusOK, `{"secrets":[]}`)
	client := newAdminTestClient(t, doer, "https://custd.example.com")
	if _, err := client.ProjectSecrets.ListProjectSecrets(t.Context(), "p1", "e1", "co-99"); err != nil {
		t.Fatalf("ListProjectSecrets: %v", err)
	}
	if got := doer.requests[0].URL; got != "https://custd.example.com/api/v1/project-secrets/projects/p1/environments/e1/secrets?companyId=co-99" {
		t.Fatalf("URL = %q", got)
	}
}

func TestAuthTakeoverCSVAndFixtures(t *testing.T) {
	var fx struct {
		ImportResponse PrincipalImportResponse   `json:"importResponse"`
		AccountWebhook AuthProjectAccountWebhook `json:"accountWebhook"`
	}
	if err := json.Unmarshal(readContractFixture(t, "auth-takeover.json"), &fx); err != nil {
		t.Fatalf("decode auth-takeover.json: %v", err)
	}
	if fx.ImportResponse.Created != 1 || fx.AccountWebhook.EndpointURL == "" {
		t.Fatalf("unexpected fixture decode: %+v", fx)
	}

	doer := newCaptureDoer(http.StatusOK, `{"projectId":"p1","environmentId":"e1","total":1,"created":1,"linked":0,"refused":0,"results":[]}`)
	client := newAdminTestClient(t, doer, "https://custd.example.com")
	if _, err := client.Admin.AuthProjects.ImportApplicationPrincipalsCSV(
		t.Context(), "p1", "e1", []byte("email\nalice@example.com\n"),
		AuthProjectRequestOptions{OwningUserUUID: "owner-1"},
	); err != nil {
		t.Fatalf("ImportApplicationPrincipalsCSV: %v", err)
	}
	req := doer.requests[0]
	if req.Method != http.MethodPost || req.Header("Content-Type") != "text/csv" ||
		req.Header(authProjectOwningUserHeader) != "owner-1" ||
		req.URL != "https://custd.example.com/api/v1/admin/auth-projects/p1/environments/e1/principals/import" {
		t.Fatalf("unexpected csv import request: %+v", req)
	}
}

func TestAppProcessingExtendedFixtures(t *testing.T) {
	var fx struct {
		JobMerged AppProcessingJob    `json:"jobMerged"`
		Config    AppProcessingConfig `json:"config"`
		Usage     AppProcessingUsage  `json:"usage"`
	}
	if err := json.Unmarshal(readContractFixture(t, "app-processing.json"), &fx); err != nil {
		t.Fatalf("decode app-processing.json: %v", err)
	}
	if fx.JobMerged.EngineUsed != "tesseract" || fx.JobMerged.FallbackReason != "vision_not_opted_in" ||
		fx.JobMerged.ClassificationStatus != "not_opted_in" || !fx.Config.VisionOptedIn ||
		fx.Usage.MonthKey != "2026-12" {
		t.Fatalf("unexpected fixture decode: %+v", fx)
	}
}
