package custd

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type realtimeDoerFunc func(*http.Request) (*http.Response, error)

func (f realtimeDoerFunc) Do(req *http.Request) (*http.Response, error) { return f(req) }

func realtimeJSONResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func appRealtimeFixture(t *testing.T, key string) string {
	t.Helper()
	return recordedFixture(t, "app-realtime.json", key)
}

func TestAppRealtimeRoutesFollowWireContract(t *testing.T) {
	ctx := t.Context()

	t.Run("publish changes", func(t *testing.T) {
		doer := newCaptureDoer(http.StatusAccepted, appRealtimeFixture(t, "publishResult"))
		client := newAdminTestClient(t, doer, "http://localhost:8080")

		var batch AppRealtimePublishBatch
		if err := json.Unmarshal([]byte(appRealtimeFixture(t, "publishRequest")), &batch); err != nil {
			t.Fatalf("unmarshal publishRequest fixture: %v", err)
		}
		res, err := client.Admin.AuthProjects.PublishAppRealtimeChanges(ctx, "done when", batch)
		if err != nil {
			t.Fatalf("PublishAppRealtimeChanges: %v", err)
		}
		if res.Accepted != 1 {
			t.Fatalf("accepted = %d, want 1", res.Accepted)
		}
		req := doer.requests[0]
		if req.Method != http.MethodPost || req.URL != "http://localhost:8080/api/v1/realtime/environments/done%20when/changes" {
			t.Fatalf("request = %s %s", req.Method, req.URL)
		}
		var sent AppRealtimePublishBatch
		if err := json.Unmarshal(req.Body, &sent); err != nil {
			t.Fatalf("unmarshal sent body: %v", err)
		}
		if len(sent.Changes) != 1 || sent.Changes[0].Channel != "run.42" || sent.Changes[0].Revision != 1 {
			t.Fatalf("sent = %+v", sent)
		}
	})

	t.Run("publish applies short default timeout when context has no deadline", func(t *testing.T) {
		var seenDeadline time.Time
		var hasDeadline bool
		doer := realtimeDoerFunc(func(req *http.Request) (*http.Response, error) {
			seenDeadline, hasDeadline = req.Context().Deadline()
			return realtimeJSONResponse(http.StatusAccepted, appRealtimeFixture(t, "publishResult")), nil
		})
		client := NewClient(&ClientConfig{
			BaseURL:       "http://localhost:8080",
			APIKey:        "admin-token",
			HTTPClient:    doer,
			FlushInterval: time.Hour,
		})
		t.Cleanup(func() { _ = client.Close(context.Background()) })
		before := time.Now()
		_, err := client.Admin.AuthProjects.PublishAppRealtimeChanges(
			context.Background(),
			"done-when",
			AppRealtimePublishBatch{Changes: []AppRealtimeChange{{Channel: "run.42", Revision: 1}}},
		)
		if err != nil {
			t.Fatalf("PublishAppRealtimeChanges: %v", err)
		}
		if !hasDeadline {
			t.Fatal("expected PublishAppRealtimeChanges to attach a default deadline")
		}
		remaining := seenDeadline.Sub(before)
		if remaining <= 0 || remaining > AppRealtimePublishDefaultTimeout+500*time.Millisecond {
			t.Fatalf("default deadline delta = %v, want <= %v", remaining, AppRealtimePublishDefaultTimeout)
		}
	})

	t.Run("publish honors caller context deadline", func(t *testing.T) {
		callerDeadline := time.Now().Add(150 * time.Millisecond)
		callCtx, cancel := context.WithDeadline(ctx, callerDeadline)
		defer cancel()

		var seenDeadline time.Time
		doer := realtimeDoerFunc(func(req *http.Request) (*http.Response, error) {
			seenDeadline, _ = req.Context().Deadline()
			return realtimeJSONResponse(http.StatusAccepted, appRealtimeFixture(t, "publishResult")), nil
		})
		client := NewClient(&ClientConfig{
			BaseURL:       "http://localhost:8080",
			APIKey:        "admin-token",
			HTTPClient:    doer,
			FlushInterval: time.Hour,
		})
		t.Cleanup(func() { _ = client.Close(context.Background()) })
		_, err := client.Admin.AuthProjects.PublishAppRealtimeChanges(
			callCtx,
			"done-when",
			AppRealtimePublishBatch{Changes: []AppRealtimeChange{{Channel: "run.42", Revision: 1}}},
		)
		if err != nil {
			t.Fatalf("PublishAppRealtimeChanges: %v", err)
		}
		if !seenDeadline.Equal(callerDeadline) {
			t.Fatalf("deadline = %v, want caller deadline %v", seenDeadline, callerDeadline)
		}
	})

	t.Run("create grant", func(t *testing.T) {
		doer := newCaptureDoer(http.StatusOK, appRealtimeFixture(t, "grant"))
		client := newAdminTestClient(t, doer, "http://localhost:8080")

		var reqBody AppRealtimeGrantRequest
		if err := json.Unmarshal([]byte(appRealtimeFixture(t, "grantRequest")), &reqBody); err != nil {
			t.Fatalf("unmarshal grantRequest fixture: %v", err)
		}
		grant, err := client.Admin.AuthProjects.CreateAppRealtimeGrant(ctx, "done-when", reqBody)
		if err != nil {
			t.Fatalf("CreateAppRealtimeGrant: %v", err)
		}
		if grant.Token != "v1.eyJjaGFubmVscyI6WyJydW4uNDIiXX0.c2lnbmF0dXJl" ||
			grant.ExpiresAt.Format(time.RFC3339) != "2026-12-15T18:00:00Z" {
			t.Fatalf("grant = %+v", grant)
		}
		req := doer.requests[0]
		if req.Method != http.MethodPost || req.URL != "http://localhost:8080/api/v1/realtime/environments/done-when/grants" {
			t.Fatalf("request = %s %s", req.Method, req.URL)
		}
	})

	t.Run("get live status", func(t *testing.T) {
		doer := newCaptureDoer(http.StatusOK, appRealtimeFixture(t, "statusLive"))
		client := newAdminTestClient(t, doer, "http://localhost:8080")
		client.config.ActingCompanySlug = "acme"

		status, err := client.Admin.AuthProjects.GetAppRealtimeStatus(
			ctx,
			"done-when",
			AuthProjectRequestOptions{OwningUserUUID: authProjectOwningUser},
		)
		if err != nil {
			t.Fatalf("GetAppRealtimeStatus: %v", err)
		}
		if status.State != AppRealtimeStateLive || status.LastPublishedAt == nil ||
			status.LastPublishedAt.Format(time.RFC3339) != "2026-12-15T17:55:00Z" ||
			status.Accepted.LastHour != 120 || status.Accepted.Last24Hours != 940 ||
			status.RateLimited.Last24Hours != 2 || status.Connections != 14 || status.Subscriptions != 28 ||
			status.Limits.ChangesPerBatch != 100 || status.Limits.MaxGrantTTLSeconds != 900 ||
			status.Limits.MaxChannelSubscriptions != 1000 {
			t.Fatalf("status = %+v", status)
		}
		req := doer.requests[0]
		if req.Method != http.MethodGet || req.URL != "http://localhost:8080/api/v1/realtime/environments/done-when/status?companySlug=acme" {
			t.Fatalf("request = %s %s", req.Method, req.URL)
		}
		if req.Header("X-Custd-Owning-User-UUID") != authProjectOwningUser {
			t.Fatalf("owning user header = %q", req.Header("X-Custd-Owning-User-UUID"))
		}
	})

	t.Run("get idle status omits lastPublishedAt", func(t *testing.T) {
		doer := newCaptureDoer(http.StatusOK, appRealtimeFixture(t, "statusIdle"))
		client := newAdminTestClient(t, doer, "http://localhost:8080")

		status, err := client.Admin.AuthProjects.GetAppRealtimeStatus(ctx, "done-when")
		if err != nil {
			t.Fatalf("GetAppRealtimeStatus: %v", err)
		}
		if status.State != AppRealtimeStateIdle || status.LastPublishedAt != nil {
			t.Fatalf("status = %+v", status)
		}
	})
}
