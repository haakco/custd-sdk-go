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

func TestTelemetryMetricQuerySendsItsFiltersAndReadsEachLine(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"data":{"metric":"system.cpu.time","kind":"counter","aggregate":"rate",
		"start":"2026-12-25T09:00:00Z","end":"2026-12-25T10:00:00Z","stepSeconds":60,"omittedLines":3,
		"lines":[{"labels":{"state":"user"},"series":4,"points":[{"time":"2026-12-25T09:00:00Z","value":0}]}]},
		"count":1,"hasMore":true,"source":"postgres_raw"}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	answer, err := client.Analytics.QueryTelemetryMetric(t.Context(), TelemetryMetricQuery{
		Metric: "system.cpu.time", Aggregate: TelemetryMetricAggregateRate, GroupBy: []string{"state"},
		Filters: []TelemetryMetricLabelMatch{{Label: "host.name", Value: "web-1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertSentJSON(t, doer, `{"metric":"system.cpu.time","aggregate":"rate","filters":[{"label":"host.name","value":"web-1"}],"groupBy":["state"]}`)
	line := answer.Data.Lines[0]
	if !answer.HasMore || answer.Data.OmittedLines != 3 || line.Labels["state"] != "user" || line.Points[0].Value != 0 {
		t.Fatalf("answer = %+v", answer)
	}
}

func TestTelemetrySystemUsageKeepsAMissingPeakApartFromZero(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"system":{"id":"s1","kind":"host","name":"web-1","state":"partial","lastSeenAt":"2026-12-25T10:00:00Z"},
		"peaks":{"cpuCores":0},"usage":{"source":"own_system","range":"7d","parts":null,"events":null},"omittedParts":0}`)
	usage, err := newAdminTestClient(t, doer, "http://localhost:8080").Analytics.TelemetrySystemUsage(t.Context(), "s1", ResourceUsageRangeWeek)
	if err != nil {
		t.Fatal(err)
	}
	if usage.Peaks.CPUCores == nil || *usage.Peaks.CPUCores != 0 || usage.Peaks.MemoryBytes != nil {
		t.Fatalf("peaks = %+v", usage.Peaks)
	}
	if usage.Usage.Source != ResourceUsageSourceOwnSystem || usage.System.FirstSeenAt != nil {
		t.Fatalf("usage = %+v", usage)
	}
}
