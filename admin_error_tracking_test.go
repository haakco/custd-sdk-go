package custd

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestErrorTrackingSiteAndEnvironmentRoutes(t *testing.T) {
	const siteJSON = `{"siteUuid":"site-1","companySlug":"acme","name":"Web","identityMode":"cookieless","environment":"production","allowedOrigins":["https://example.test"],"allowedEnvironments":["production"],"rateLimitPerMinute":60,"retentionDays":30,"enabled":true,"captureErrorMessages":true,"sendDefaultPii":false,"managedByCustd":true,"linkedAppEnvironmentId":"env-1","linkedAppName":"Meridian","linkedEnvironmentName":"production"}`
	envID := "env-1"
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.RequestURI()+" "+string(body))
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/sites/site-1/app-environment":
			_, _ = io.WriteString(w, siteJSON)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sites/app-link-suggestions":
			_, _ = io.WriteString(w, `{"suggestions":[{"siteUuid":"site-1","siteName":"Web","environment":"production","candidates":[{"environmentId":"env-1","appSlug":"meridian","appName":"Meridian","environmentSlug":"prod","environmentName":"production","reason":"domain","score":90}]}]}`)
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/sites/site-1/error-message-capture":
			_, _ = io.WriteString(w, siteJSON)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/admin/environments/env-1/server-error-site":
			_, _ = io.WriteString(w, `{"created":true,"writeKey":"site_pk_test","site":`+siteJSON+`}`)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/admin/environments/env-1/server-error-site/rotate-key":
			_, _ = io.WriteString(w, `{"writeKey":"site_pk_rotated"}`)
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/admin/environments/env-1/server-error-site/enabled":
			_, _ = io.WriteString(w, siteJSON)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/admin/environments/env-1/alert-recipients":
			_, _ = io.WriteString(w, `{"environmentId":"env-1","recipients":[{"userUuid":"u-1","name":"Ada","email":"ada@example.test"}]}`)
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/admin/environments/env-1/alert-recipients":
			_, _ = io.WriteString(w, `{"environmentId":"env-1","recipients":[{"userUuid":"u-1","name":"Ada","email":"ada@example.test"}]}`)
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/admin/environments/env-1/error-message-capture":
			_, _ = io.WriteString(w, `{"updatedCount":2}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.RequestURI())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewClient(&ClientConfig{BaseURL: srv.URL, APIKey: "tok"})
	ctx := context.Background()

	site, err := client.Admin.Sites.SetAppEnvironment(ctx, "acme", "site-1", SiteAppEnvironmentLinkRequest{EnvironmentID: &envID})
	if err != nil || !site.CaptureErrorMessages || !site.ManagedByCustd || site.LinkedAppEnvironmentID != "env-1" {
		t.Fatalf("SetAppEnvironment = (%+v, %v)", site, err)
	}
	if _, err := client.Admin.Sites.SetAppEnvironment(ctx, "acme", "site-1", SiteAppEnvironmentLinkRequest{EnvironmentID: nil}); err != nil {
		t.Fatalf("SetAppEnvironment unlink: %v", err)
	}
	if !strings.Contains(got[1], `"environmentId":null`) {
		t.Fatalf("unlink did not encode null environmentId: %s", got[1])
	}
	sugg, err := client.Admin.Sites.ListAppLinkSuggestions(ctx, "acme")
	if err != nil || len(sugg.Suggestions) != 1 || sugg.Suggestions[0].Candidates[0].Score != 90 {
		t.Fatalf("ListAppLinkSuggestions = (%+v, %v)", sugg, err)
	}
	if _, err := client.Admin.Sites.SetErrorMessageCapture(ctx, "acme", "site-1", ErrorMessageCaptureRequest{Enabled: new(true)}); err != nil {
		t.Fatalf("SetErrorMessageCapture: %v", err)
	}
	ensured, err := client.Admin.ErrorIssues.EnsureEnvironmentServerErrorSite(ctx, "acme", "env-1")
	if err != nil || !ensured.Created || ensured.WriteKey != "site_pk_test" || ensured.Site.SiteUUID != "site-1" {
		t.Fatalf("EnsureEnvironmentServerErrorSite = (%+v, %v)", ensured, err)
	}
	rotated, err := client.Admin.ErrorIssues.RotateEnvironmentServerErrorSiteKey(ctx, "acme", "env-1")
	if err != nil || rotated.WriteKey != "site_pk_rotated" {
		t.Fatalf("RotateEnvironmentServerErrorSiteKey = (%+v, %v)", rotated, err)
	}
	if _, err := client.Admin.ErrorIssues.SetEnvironmentServerErrorSiteEnabled(ctx, "acme", "env-1", ServerErrorSiteEnabledRequest{Enabled: new(false)}); err != nil {
		t.Fatalf("SetEnvironmentServerErrorSiteEnabled: %v", err)
	}
	alerts, err := client.Admin.ErrorIssues.GetEnvironmentAlertRecipients(ctx, "acme", "env-1")
	if err != nil || alerts.EnvironmentID != "env-1" || len(alerts.Recipients) != 1 {
		t.Fatalf("GetEnvironmentAlertRecipients = (%+v, %v)", alerts, err)
	}
	updatedAlerts, err := client.Admin.ErrorIssues.SetEnvironmentAlertRecipients(ctx, "acme", "env-1", AdminSiteAlertDestinationRequest{MemberUUIDs: []string{"u-1"}})
	if err != nil || len(updatedAlerts.Recipients) != 1 {
		t.Fatalf("SetEnvironmentAlertRecipients = (%+v, %v)", updatedAlerts, err)
	}
	capture, err := client.Admin.ErrorIssues.SetEnvironmentErrorMessageCapture(ctx, "acme", "env-1", ErrorMessageCaptureRequest{Enabled: new(true)})
	if err != nil || capture.UpdatedCount != 2 {
		t.Fatalf("SetEnvironmentErrorMessageCapture = (%+v, %v)", capture, err)
	}
	for _, entry := range got {
		if !strings.Contains(entry, "companySlug=acme") {
			t.Errorf("missing companySlug query on %s", entry)
		}
	}
}

func TestErrorTrackingSourceMapsReleasesAndExports(t *testing.T) {
	activeUntil := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parsed, _ := url.Parse(r.URL.RequestURI())
		q := parsed.Query()
		if q.Get("companySlug") != "acme" {
			t.Errorf("missing companySlug on %s", r.URL.RequestURI())
		}
		switch {
		case r.Method == http.MethodGet && parsed.Path == "/api/v1/error-sourcemaps":
			if q.Get("siteUuid") != "site-1" || q.Get("releaseName") != "web@1.0" {
				t.Errorf("unexpected sourcemaps list query: %s", r.URL.RawQuery)
			}
			_, _ = io.WriteString(w, `{"sourceMaps":[{"uuid":"sm-1","siteUuid":"site-1","releaseName":"web@1.0","artifactPath":"app.js.map","contentSha256":"abc","byteSize":123,"createdAt":"2026-12-21T00:00:00Z"}]}`)
		case r.Method == http.MethodPost && parsed.Path == "/api/v1/error-sourcemaps":
			_, _ = io.WriteString(w, `{"uuid":"sm-1","siteUuid":"site-1","releaseName":"web@1.0","artifactPath":"app.js.map","contentSha256":"abc","byteSize":123,"createdAt":"2026-12-21T00:00:00Z"}`)
		case r.Method == http.MethodDelete && parsed.Path == "/api/v1/error-sourcemaps/sm-1":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete && parsed.Path == "/api/v1/error-sourcemaps/releases":
			if q.Get("siteUuid") != "site-1" || q.Get("releaseName") != "web@1.0" {
				t.Errorf("unexpected release delete query: %s", r.URL.RawQuery)
			}
			_, _ = io.WriteString(w, `{"deletedCount":3}`)
		case r.Method == http.MethodPost && parsed.Path == "/api/v1/releases/commits":
			_, _ = io.WriteString(w, `{"repository":"haakco/app","releaseName":"web@1.0","commitSha":"deadbeef","activeUntil":"2027-01-01T00:00:00Z","updatedAt":"2026-12-21T00:00:00Z"}`)
		case r.Method == http.MethodGet && parsed.Path == "/api/v1/error-issues/exports":
			_, _ = io.WriteString(w, `{"exports":[{"uuid":"exp-1","format":"csv","status":"completed","issueCount":7,"createdAt":"2026-12-21T00:00:00Z"}]}`)
		case r.Method == http.MethodPost && parsed.Path == "/api/v1/error-issues/exports":
			_, _ = io.WriteString(w, `{"uuid":"exp-1","format":"csv","status":"pending","issueCount":0,"appEnvironmentId":"env-1","createdAt":"2026-12-21T00:00:00Z"}`)
		case r.Method == http.MethodGet && parsed.Path == "/api/v1/error-issues/exports/exp-1":
			_, _ = io.WriteString(w, `{"uuid":"exp-1","format":"csv","status":"completed","issueCount":7,"createdAt":"2026-12-21T00:00:00Z"}`)
		case r.Method == http.MethodGet && parsed.Path == "/api/v1/error-issues/exports/exp-1/download":
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			_, _ = io.WriteString(w, "uuid,title\niss-1,Boom\n")
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.RequestURI())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewClient(&ClientConfig{BaseURL: srv.URL, APIKey: "tok"})
	ctx := context.Background()

	maps, err := client.Admin.ErrorIssues.ListSourceMaps(ctx, ErrorSourceMapListOptions{CompanySlug: "acme", SiteUUID: "site-1", ReleaseName: "web@1.0"})
	if err != nil || len(maps.SourceMaps) != 1 || maps.SourceMaps[0].UUID != "sm-1" {
		t.Fatalf("ListSourceMaps = (%+v, %v)", maps, err)
	}
	uploaded, err := client.Admin.ErrorIssues.UploadSourceMap(ctx, "acme", ErrorSourceMapUploadRequest{
		SiteUUID: "site-1", ReleaseName: "web@1.0", ArtifactPath: "app.js.map", Content: "{}",
	})
	if err != nil || uploaded.ByteSize != 123 {
		t.Fatalf("UploadSourceMap = (%+v, %v)", uploaded, err)
	}
	if err := client.Admin.ErrorIssues.DeleteSourceMap(ctx, "acme", "sm-1"); err != nil {
		t.Fatalf("DeleteSourceMap: %v", err)
	}
	deleted, err := client.Admin.ErrorIssues.DeleteSourceMapsByRelease(ctx, ErrorSourceMapReleaseDeleteOptions{
		CompanySlug: "acme", SiteUUID: "site-1", ReleaseName: "web@1.0",
	})
	if err != nil || deleted.DeletedCount != 3 {
		t.Fatalf("DeleteSourceMapsByRelease = (%+v, %v)", deleted, err)
	}
	commit, err := client.Admin.ErrorIssues.UpsertReleaseCommit(ctx, "acme", ReleaseCommitRequest{
		Repository: "haakco/app", ReleaseName: "web@1.0", CommitSha: "deadbeef", ActiveUntil: &activeUntil,
	})
	if err != nil || commit.CommitSha != "deadbeef" || commit.ActiveUntil == nil {
		t.Fatalf("UpsertReleaseCommit = (%+v, %v)", commit, err)
	}
	exports, err := client.Admin.ErrorIssues.ListExports(ctx, "acme")
	if err != nil || len(exports.Exports) != 1 || exports.Exports[0].IssueCount != 7 {
		t.Fatalf("ListExports = (%+v, %v)", exports, err)
	}
	created, err := client.Admin.ErrorIssues.CreateExport(ctx, "acme", ErrorIssueExportRequest{
		Format: ErrorIssueExportFormatCSV, AppEnvironmentID: "env-1",
	})
	if err != nil || created.Status != ErrorIssueExportStatusPending {
		t.Fatalf("CreateExport = (%+v, %v)", created, err)
	}
	fetched, err := client.Admin.ErrorIssues.GetExport(ctx, "acme", "exp-1")
	if err != nil || fetched.Status != ErrorIssueExportStatusCompleted {
		t.Fatalf("GetExport = (%+v, %v)", fetched, err)
	}
	var buf bytes.Buffer
	dl, err := client.Admin.ErrorIssues.DownloadExport(ctx, "acme", "exp-1", &buf)
	if err != nil || dl.ContentType != "text/csv; charset=utf-8" || dl.ByteSize != int64(buf.Len()) || !strings.Contains(buf.String(), "iss-1,Boom") {
		t.Fatalf("DownloadExport = (%+v, %q, %v)", dl, buf.String(), err)
	}
}
