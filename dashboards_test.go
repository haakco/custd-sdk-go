package custd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type dashboardsTestDoer struct {
	seen    []*http.Request
	bodies  []string
	answers []string
}

func (d *dashboardsTestDoer) Do(req *http.Request) (*http.Response, error) {
	d.seen = append(d.seen, req)
	var b []byte
	if req.Body != nil {
		b, _ = io.ReadAll(req.Body)
	}
	d.bodies = append(d.bodies, string(b))
	body := d.answers[len(d.seen)-1]
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}, nil
}

func TestCreatedDashboardShareRedactsToken(t *testing.T) {
	created := CreatedDashboardShare{
		Share: DashboardShare{UUID: "share-1", DashboardUUID: "dash-1", Label: "Status", TokenPrefix: "dsh_abc"},
		Token: "dsh_super_secret_token",
	}
	for _, out := range []string{fmt.Sprint(created), fmt.Sprintf("%#v", created), created.LogValue().String()} {
		if strings.Contains(out, "dsh_super_secret_token") {
			t.Fatalf("share token leaked in output: %s", out)
		}
		if !strings.Contains(out, hiddenSecret) {
			t.Fatalf("expected redaction marker in output: %s", out)
		}
	}
}

func TestDashboardsSharedHeaderAndStage4TelemetryContracts(t *testing.T) {
	doer := &dashboardsTestDoer{
		answers: []string{
			`{"dashboard":{"panels":[],"uuid":"dash-1","slug":"ops","title":"Ops","description":"","folder":"","tags":[],"visibility":"company","isBuiltin":false,"defaultRange":"6h","refreshSeconds":30,"variables":[],"version":1,"createdAt":"2026-12-31T00:00:00Z","updatedAt":"2026-12-31T00:00:00Z"},"policy":{"lockedVariables":{"service":"api"},"allowRangeChange":false}}`,
			`{"defaultDays":30,"effectiveLogsDays":90,"effectiveTracesDays":90,"enforcementEnabled":true,"legalHold":false,"activeAllowances":[],"upgradeOffers":[]}`,
			`{"data":{"metric":"http.server.duration","kind":"gauge","aggregate":"p95","start":"2026-12-31T00:00:00Z","end":"2026-12-31T01:00:00Z","stepSeconds":60,"omittedLines":0,"lastObservedAt":"2026-12-31T00:59:00Z","lines":[]},"count":0,"hasMore":false,"source":"postgres_raw"}`,
			`{"data":[],"count":0,"hasMore":false,"source":"postgres_raw"}`,
			`{"routes":[{"serviceName":"api","route":"/api/v1/dashboards","telemetryCoverage":"full","requestCount":42,"serverErrors":0,"slowRequests":1}]}`,
		},
	}
	client := NewClient(&ClientConfig{
		BaseURL:       "http://localhost:8080",
		APIKey:        "secret-bearer",
		HTTPClient:    doer,
		FlushInterval: time.Hour,
	})
	t.Cleanup(func() { _ = client.Close(context.Background()) })

	shared, err := client.GetSharedDashboard(context.Background(), "dsh_public_tok")
	if err != nil {
		t.Fatalf("GetSharedDashboard error = %v", err)
	}
	if shared.Dashboard.Slug != "ops" {
		t.Fatalf("unexpected shared slug: %q", shared.Dashboard.Slug)
	}
	if got := doer.seen[0].Header.Get("X-Dashboard-Share-Token"); got != "dsh_public_tok" {
		t.Fatalf("X-Dashboard-Share-Token = %q", got)
	}
	if got := doer.seen[0].Header.Get("Authorization"); got != "" {
		t.Fatalf("expected no Authorization header on public shared dashboard call, got %q", got)
	}

	retention, err := client.Admin.Retention.GetTelemetryRetention(context.Background(), "acme")
	if err != nil {
		t.Fatalf("GetTelemetryRetention error = %v", err)
	}
	if retention.EffectiveLogsDays != 90 || !retention.EnforcementEnabled {
		t.Fatalf("unexpected retention posture: %+v", retention)
	}

	metric, err := client.Analytics.QueryTelemetryMetric(context.Background(), TelemetryMetricQuery{
		Metric:    "http.server.duration",
		Aggregate: TelemetryMetricAggregateP95,
		Filters:   []TelemetryMetricLabelMatch{{Label: "http.route", Prefixes: []string{"/api/"}}},
	})
	if err != nil {
		t.Fatalf("QueryTelemetryMetric error = %v", err)
	}
	if metric.Data.LastObservedAt == nil {
		t.Fatalf("expected LastObservedAt to decode")
	}
	var metricPayload map[string]any
	if err := json.Unmarshal([]byte(doer.bodies[2]), &metricPayload); err != nil {
		t.Fatalf("unmarshal metric payload: %v", err)
	}
	if metricPayload["aggregate"] != "p95" {
		t.Fatalf("unexpected aggregate: %v", metricPayload["aggregate"])
	}

	_, err = client.Analytics.SearchTelemetryLogs(context.Background(), TelemetryLogFilter{
		Environment:       "production",
		Attributes:        map[string]string{"tenant": "acme"},
		AttributeIn:       map[string][]string{"http.method": {"GET", "POST"}},
		AttributePrefixes: map[string]string{"http.route": "/api/"},
	})
	if err != nil {
		t.Fatalf("SearchTelemetryLogs error = %v", err)
	}
	if !strings.Contains(doer.bodies[3], `"environment":"production"`) || !strings.Contains(doer.bodies[3], `"attributePrefixes"`) {
		t.Fatalf("unexpected log search body: %s", doer.bodies[3])
	}

	health, err := client.Analytics.TelemetryRuntimeHealth(context.Background(), TelemetryRuntimeHealthLookup{
		Routes: []TelemetryRoute{{Route: "/api/v1/dashboards"}},
	})
	if err != nil {
		t.Fatalf("TelemetryRuntimeHealth error = %v", err)
	}
	if health.Routes[0].RequestCount == nil || *health.Routes[0].RequestCount != 42 {
		t.Fatalf("unexpected requestCount: %+v", health.Routes[0].RequestCount)
	}
}
