package custd

import (
	"context"
	"net/http"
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
	if _, got, _ := strings.Cut(doer.requests[0].URL, "?"); got != "from=2026-12-01T01%3A00%3A00Z" {
		t.Errorf("query = %q", got)
	}
}

func TestTelemetryRuntimeHealthLooksUpManyRoutesAtOnce(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"routes":[
		{"serviceName":"web","method":"GET","route":"/orders/{id}","telemetryCoverage":"slow_only","serverErrors":0,
		 "slowRequests":3,"slowSql":[{"shape":"SELECT ?","count":2,"maxMs":900,"meanMs":700}]},
		{"serviceName":"web","route":"/new","telemetryCoverage":"uninstrumented","serverErrors":0,"slowRequests":0}]}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	health, err := client.Analytics.TelemetryRuntimeHealth(context.Background(), TelemetryRuntimeHealthLookup{
		Routes: []TelemetryRoute{{Method: "GET", Route: "/orders/{id}"}, {Route: "/new"}}, ServiceName: "web", WindowHours: new(int64(48)),
	})
	if err != nil {
		t.Fatal(err)
	}
	assertSentJSON(t, doer, `{"routes":[{"method":"GET","route":"/orders/{id}"},{"route":"/new"}],"serviceName":"web","windowHours":48}`)
	slow, unknown := health.Routes[0], health.Routes[1]
	if slow.TelemetryCoverage != TelemetryCoverageSlowOnly || slow.ErrorRate != nil || slow.SlowSQL[0].MaxMS != 900 {
		t.Errorf("slow route = %+v", slow)
	}
	if unknown.TelemetryCoverage != TelemetryCoverageUninstrumented || unknown.P95MS != nil {
		t.Errorf("unknown route = %+v", unknown)
	}
}

func TestTelemetryIncidentListsRouteHealthAndTheCodeOfASpan(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"anchor":"trace",
		"health":[{"serviceName":"web","route":"/cases","telemetryCoverage":"instrumented","serverErrors":2,"slowRequests":0,"errorRate":0}],
		"trace":{"summary":{"traceId":"t-1"},"spans":[{"spanId":"s-1","codePath":"src/cases.go","codeFunction":"Case.Close","codeLine":12,"commitSha":"abc"}]}}`)
	incident, err := newAdminTestClient(t, doer, "http://localhost:8080").Analytics.TelemetryIncidentContext(t.Context(), TelemetryIncidentRequest{TraceID: "t-1"})
	if err != nil {
		t.Fatal(err)
	}
	if health := incident.Health[0]; health.ServerErrors != 2 || health.ErrorRate == nil || *health.ErrorRate != 0 || health.P95MS != nil {
		t.Errorf("health = %+v", health)
	}
	if span := incident.Trace.Spans[0]; span.CodePath != "src/cases.go" || span.CodeFunction != "Case.Close" || *span.CodeLine != 12 || span.CommitSHA != "abc" {
		t.Errorf("span = %+v", span)
	}
}

func TestTelemetryTraceSearchCanNameOneSite(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"data":[],"count":0,"hasMore":false,"source":"postgres_raw"}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	if _, err := client.Analytics.SearchTelemetryTraces(t.Context(), TelemetryTraceFilter{SiteUUID: "site-1"}); err != nil {
		t.Fatal(err)
	}
	assertSentJSON(t, doer, `{"siteUuid":"site-1"}`)
}

func TestTelemetryCredentialSendsOnlyItsPurposeAndSite(t *testing.T) {
	doer := newCaptureDoer(http.StatusCreated, `{}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	_, err := client.Admin.OAuthClients.Create(context.Background(), AdminOAuthClientCreate{
		ClientID: "shop-telemetry", CompanySlug: "acme", PurposeProfile: PurposeTelemetry, SiteUUID: "site-1",
	}, OAuthClientRequestOptions{IdempotencyKey: "key-0001"})
	if err != nil {
		t.Fatal(err)
	}
	assertSentJSON(t, doer, `{"clientId":"shop-telemetry","companySlug":"acme","purposeProfile":"telemetry","siteUuid":"site-1"}`)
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
