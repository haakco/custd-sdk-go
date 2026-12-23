package custd

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestTelemetryReadsBuildTheServerQuery(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	ctx := context.Background()
	from := time.Date(2026, 12, 1, 2, 0, 0, 0, time.FixedZone("CET", 3600))
	if _, err := client.Analytics.TelemetryDependencies(ctx, TelemetryDependenciesOptions{From: from}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Analytics.TelemetryRuntimeHealth(ctx, TelemetryRuntimeHealthOptions{
		Service: "web", Route: "/orders/{id}", WindowHours: 48,
	}); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"from=2026-12-01T01%3A00%3A00Z",
		url.Values{"service": {"web"}, "route": {"/orders/{id}"}, "windowHours": {"48"}}.Encode(),
	}
	for i, query := range want {
		if _, got, _ := strings.Cut(doer.requests[i].URL, "?"); got != query {
			t.Errorf("query = %q, want %q", got, query)
		}
	}
}

func TestTelemetryLogContextSendsWindowInNanoseconds(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	if _, err := client.Analytics.TelemetryLogContext(context.Background(), TelemetryLogContextRequest{
		ServiceName: "web", Anchor: new(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)), Window: new(int64(2 * time.Second)), Limit: new(int64(10)),
	}); err != nil {
		t.Fatal(err)
	}
	assertSentJSON(t, doer, `{"serviceName":"web","anchor":"2026-12-01T00:00:00Z","window":2000000000,"limit":10}`)
}
