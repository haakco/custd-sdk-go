package custd

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestReportingExportLifecycleUsesAuthenticatedRoutes(t *testing.T) {
	uuid := "123e4567-e89b-42d3-a456-426614174000"
	doer := newCaptureDoer(http.StatusOK, `{"id":"`+uuid+`","state":"queued","queuedAt":"2026-08-13T00:00:00Z","attemptCount":0,"cleanupState":"pending","cleanupAttempts":0}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	if _, err := client.Reporting.CreateExport(context.Background(), ReportExportCreateRequest{DashboardKey: "executive", Formats: []ExportFormat{FormatCSV}, Parameters: ReportExportParameters{}}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Reporting.GetExport(context.Background(), uuid); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Reporting.CancelExport(context.Background(), uuid, "no longer needed"); err != nil {
		t.Fatal(err)
	}
	if got, err := client.Reporting.DownloadExport(context.Background(), uuid, uuid); err != nil || string(got) == "" {
		t.Fatalf("download = %q, %v", got, err)
	}
	want := []string{"/api/v1/reporting/exports", "/api/v1/reporting/exports/" + uuid, "/api/v1/reporting/exports/" + uuid + "/cancel", "/api/v1/reporting/exports/" + uuid + "/artifacts/" + uuid}
	for i, suffix := range want {
		if !strings.HasSuffix(doer.requests[i].URL, suffix) {
			t.Fatalf("request %d URL = %s", i, doer.requests[i].URL)
		}
	}
}

func TestReportingUnavailablePreservesCanonicalProblem(t *testing.T) {
	doer := newCaptureDoer(http.StatusServiceUnavailable, string(readContractFixture(t, "reporting-unavailable-problem.json")))
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	_, err := client.Reporting.Dashboard(context.Background(), "executive")
	var requestErr *RequestError
	if !errors.As(err, &requestErr) || !requestErr.Unavailable() {
		t.Fatalf("error = %#v, want unavailable RequestError", err)
	}
	if requestErr.Problem == nil || requestErr.Problem.Code != "reporting_unavailable" || requestErr.Problem.Retryability != "bounded" || requestErr.Problem.NextAction["action"] != "retry" {
		t.Fatalf("problem = %#v", requestErr.Problem)
	}
}

func TestReportingDashboardReadsGenericPackDashboard(t *testing.T) {
	// The server answers a pack's DashboardDefinition, whose widget kind is a closed union.
	doer := newCaptureDoer(http.StatusOK, `{"key":"security_operations","title":"Security operations",`+
		`"packKey":"security","defaultRange":"14d","refreshSeconds":300,"requiredScopes":["reporting:read"],`+
		`"widgets":[{"key":"security_events_by_severity","title":"Security events by severity","kind":"time_series",`+
		`"template":"security_events","metrics":["event_count"],"dimensions":["severity"]}]}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")

	dashboard, err := client.Reporting.Dashboard(context.Background(), "security_operations")
	if err != nil {
		t.Fatalf("Dashboard returned error: %v", err)
	}
	if dashboard.Key != "security_operations" || dashboard.PackKey != "security" || len(dashboard.Widgets) != 1 {
		t.Fatalf("dashboard = %#v", dashboard)
	}
	if dashboard.DefaultRange != "14d" || dashboard.RefreshSeconds != 300 || !reflect.DeepEqual(dashboard.RequiredScopes, []string{"reporting:read"}) {
		t.Fatalf("dashboard metadata = %#v", dashboard)
	}
	widget := dashboard.Widgets[0]
	if widget.Template != "security_events" || !reflect.DeepEqual(widget.Metrics, []string{"event_count"}) || !reflect.DeepEqual(widget.Dimensions, []string{"severity"}) {
		t.Fatalf("dashboard widget = %#v", widget)
	}
	if doer.requests[0].URL != "http://localhost:8080/api/v1/reporting/dashboards/security_operations" {
		t.Fatalf("url = %s", doer.requests[0].URL)
	}
}

func TestReportingOutputSelectsCanonicalOutput(t *testing.T) {
	uuid := "33333333-3333-4333-8333-333333333333"
	doer := newCaptureDoer(http.StatusOK, `{"outputUuid":"`+uuid+`","tenantSlug":"acme-co","processingState":"ready","availability":"complete","observedAt":"2026-07-18T12:01:00Z","provenance":{"owner":"rollups"},"retryability":"none","nextAction":{"action":"none"}}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	status, err := client.Reporting.Output(context.Background(), uuid)
	if err != nil || status.OutputUUID != uuid {
		t.Fatalf("Output() = %#v, %v", status, err)
	}
	if doer.requests[0].URL != "http://localhost:8080/api/v1/reporting/outputs/"+uuid {
		t.Fatalf("url = %s", doer.requests[0].URL)
	}
}

func TestReportingQueryReturnsTrustDiagnostics(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, string(readContractFixture(t, "reporting-query-rendered.json")))
	client := newAdminTestClient(t, doer, "http://localhost:8080")

	requestFixtureBytes := readContractFixture(t, "reporting-query-security.json")
	var request ReportingQueryRequest
	if err := json.Unmarshal(requestFixtureBytes, &request); err != nil {
		t.Fatalf("decode request fixture: %v", err)
	}
	widget, err := client.Reporting.Query(context.Background(), request)
	if err != nil {
		t.Fatalf("Query returned error: %v", err)
	}
	if widget.Trust == nil || widget.Trust.Status != "healthy" || widget.Trust.RollupState != "complete" {
		t.Fatalf("trust = %#v", widget.Trust)
	}
	if widget.Value.Value != 50 || widget.Value.SampleCount != 50 || !widget.Value.Complete || *widget.Value.Truncated || widget.QueryDurationMs != 42 || *widget.ParquetURICount != 1 || widget.SnapshotAgeMs != 120000 || widget.EventLagP95Ms != 8000 || widget.Delta == nil || widget.Delta.Value != 25 || widget.DeltaPercent == nil || *widget.DeltaPercent != 100 || widget.DeltaLabel != "vs previous period" || widget.SecondaryLabel != "" {
		t.Fatalf("widget metadata = %#v", widget)
	}
	if len(widget.Buckets) != 1 || widget.Buckets[0].Source != "auto" || !widget.Buckets[0].Value.Complete || widget.Buckets[0].QueryDurationMs != 42 || *widget.Buckets[0].ParquetURICount != 1 {
		t.Fatalf("bucket metadata = %#v", widget.Buckets)
	}
	if widget.Trust.Retryability != "none" || widget.Trust.NextAction.Action != "none" || widget.Trust.SchemaVersion != "security-event/1.0.0" || widget.Trust.Coverage != "complete" || widget.Trust.PermissionClass != "reporting.read" || len(widget.Trust.QueryWarnings) != 0 {
		t.Fatalf("trust metadata = %#v", widget.Trust)
	}
	var requestBody map[string]any
	if err := json.Unmarshal(doer.requests[0].Body, &requestBody); err != nil {
		t.Fatalf("decode request body: %v", err)
	}
	var requestFixture map[string]any
	if err := json.Unmarshal(requestFixtureBytes, &requestFixture); err != nil {
		t.Fatalf("decode request fixture: %v", err)
	}
	if !reflect.DeepEqual(requestBody, requestFixture) {
		t.Fatalf("request body = %#v, want %#v", requestBody, requestFixture)
	}
}

func TestReportingQuerySerializesMaxRowsWithoutRowLimit(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, string(readContractFixture(t, "reporting-query-rendered.json")))
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	fixtureBytes := readContractFixture(t, "reporting-query-max-rows.json")
	var request ReportingQueryRequest
	if err := json.Unmarshal(fixtureBytes, &request); err != nil {
		t.Fatalf("decode request fixture: %v", err)
	}
	if _, err := client.Reporting.Query(context.Background(), request); err != nil {
		t.Fatalf("Query returned error: %v", err)
	}
	var body map[string]any
	if err := json.Unmarshal(doer.requests[0].Body, &body); err != nil {
		t.Fatalf("decode request body: %v", err)
	}
	if body["maxRows"] != float64(50) {
		t.Fatalf("maxRows = %#v, want 50", body["maxRows"])
	}
	if _, ok := body["rowLimit"]; ok {
		t.Fatalf("request body contains rowLimit: %#v", body)
	}
}

func TestReportingQueryRejectsUnsafeTrustDiagnostics(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, string(readContractFixture(t, "reporting-query-unsafe-trust.json")))
	client := newAdminTestClient(t, doer, "http://localhost:8080")

	_, err := client.Reporting.Query(context.Background(), ReportingQueryRequest{
		Template:  "awthy_secure_checkout_flow",
		Metrics:   []string{"flow_completion_rate"},
		RangeDays: new(int64(1)),
	})
	if err == nil {
		t.Fatal("Query returned no error for unsafe trust diagnostics")
	}
	message := err.Error()
	if message != "custd: decode reporting response: custd: unsafe reporting trust diagnostics" {
		t.Fatalf("error = %q, want exact generic message", message)
	}
	for _, unsafeValue := range []string{
		"customer@example.test",
		"unknown",
		"failed",
		"none",
		"not_enough_data",
		"enabled",
		"present",
	} {
		if strings.Contains(message, unsafeValue) {
			t.Fatalf("error contains unsafe diagnostic value %q: %q", unsafeValue, message)
		}
	}
}

func TestReportingSubjectInsightUsesClosedRequestAndTypedResponse(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, string(readContractFixture(t, "reporting-subject-insight-response.json")))
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	requestFixture := readContractFixture(t, "reporting-subject-insight-request.json")
	var request SubjectInsightRequest
	if err := json.Unmarshal(requestFixture, &request); err != nil {
		t.Fatalf("decode request fixture: %v", err)
	}
	response, err := client.Reporting.SubjectInsight(context.Background(), request)
	if err != nil {
		t.Fatalf("SubjectInsight returned error: %v", err)
	}
	if response.Data.Value.Unit != "count" || response.Data.Value.Value != 2 || len(response.Data.Buckets) != 1 {
		t.Fatalf("response = %#v", response)
	}
	if doer.requests[0].URL != "http://localhost:8080/api/v1/reporting/insights/subject" {
		t.Fatalf("url = %s", doer.requests[0].URL)
	}
	var body map[string]any
	if err := json.Unmarshal(doer.requests[0].Body, &body); err != nil {
		t.Fatalf("decode request body: %v", err)
	}
	var want map[string]any
	if err := json.Unmarshal(requestFixture, &want); err != nil {
		t.Fatalf("decode expected request: %v", err)
	}
	if !reflect.DeepEqual(body, want) {
		t.Fatalf("request body = %#v, want %#v", body, want)
	}
}

func TestReportingSubjectInsightSerializesDateRange(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, string(readContractFixture(t, "reporting-subject-insight-response.json")))
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	fixture := readContractFixture(t, "reporting-subject-insight-date-range-request.json")
	var request SubjectInsightRequest
	if err := json.Unmarshal(fixture, &request); err != nil {
		t.Fatalf("decode request fixture: %v", err)
	}
	if _, err := client.Reporting.SubjectInsight(context.Background(), request); err != nil {
		t.Fatalf("SubjectInsight returned error: %v", err)
	}
	var got, want map[string]any
	if err := json.Unmarshal(doer.requests[0].Body, &got); err != nil {
		t.Fatalf("decode request body: %v", err)
	}
	if err := json.Unmarshal(fixture, &want); err != nil {
		t.Fatalf("decode expected request: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("request body = %#v, want %#v", got, want)
	}
}

func TestReportingSubjectInsightRejectsInvalidRequest(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")

	fixture := readContractFixture(t, "invalid-reporting-subject-insight-missing-subject.json")
	var request SubjectInsightRequest
	if err := json.Unmarshal(fixture, &request); err != nil {
		t.Fatalf("decode request fixture: %v", err)
	}
	_, err := client.Reporting.SubjectInsight(context.Background(), request)
	if err == nil || !strings.Contains(err.Error(), "subject is required") {
		t.Fatalf("error = %v", err)
	}
	if len(doer.requests) != 0 {
		t.Fatalf("requests = %d, want 0", len(doer.requests))
	}
}

func TestReportingSubjectInsightRejectsMalformedRenderedData(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, string(readContractFixture(t, "invalid-reporting-subject-insight-response.json")))
	client := newAdminTestClient(t, doer, "http://localhost:8080")

	_, err := client.Reporting.SubjectInsight(context.Background(), SubjectInsightRequest{Template: "security_events", Subject: "subject-123", RangeDays: new(int64(7))})
	if err == nil || !strings.Contains(err.Error(), "rendered widget data missing value") {
		t.Fatalf("error = %v", err)
	}
}

func TestReportingSubjectInsightUsesRenderedTrustContract(t *testing.T) {
	responseBody := `{"data":{"buckets":[],"value":{"value":2,"unit":"count","sampleCount":2,"dataSufficiency":"sufficient","complete":true},"queryDurationMs":12,"snapshotAgeMs":1500,"eventLagP95Ms":320,"trust":{"status":"healthy","dataFreshness":"fresh","retryability":"none","nextAction":{"action":"none"},"lastExport":"2026-07-18T00:00:00Z","rollupState":"healthy","coverage":"complete","captureState":"enabled","consentState":"present","exportState":"complete"}}}`
	doer := newCaptureDoer(http.StatusOK, responseBody)
	client := newAdminTestClient(t, doer, "http://localhost:8080")

	response, err := client.Reporting.SubjectInsight(context.Background(), SubjectInsightRequest{Template: "security_events", Subject: "subject-123", RangeDays: new(int64(7))})
	if err != nil {
		t.Fatalf("SubjectInsight returned error: %v", err)
	}
	if response.Data.Trust == nil || response.Data.Trust.LastExport != "2026-07-18T00:00:00Z" {
		t.Fatalf("trust = %#v", response.Data.Trust)
	}

	unsafeDoer := newCaptureDoer(http.StatusOK, strings.Replace(responseBody, `"lastExport":"2026-07-18T00:00:00Z"`, `"token":"unsafe"`, 1))
	unsafeClient := newAdminTestClient(t, unsafeDoer, "http://localhost:8080")
	_, err = unsafeClient.Reporting.SubjectInsight(context.Background(), SubjectInsightRequest{Template: "security_events", Subject: "subject-123", RangeDays: new(int64(7))})
	if err == nil || err.Error() != "custd: decode reporting response: custd: unsafe reporting trust diagnostics" {
		t.Fatalf("unsafe trust error = %v", err)
	}
}

func TestReportingSubjectInsightNativeHTTPPreservesCancellation(t *testing.T) {
	requestStarted := make(chan struct{})
	releaseHandler := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		close(requestStarted)
		<-releaseHandler
	}))
	defer server.Close()
	defer close(releaseHandler)
	client := NewClient(&ClientConfig{BaseURL: server.URL, APIKey: "reporting-token"})
	defer func() { _ = client.Close(context.Background()) }()

	ctx, cancel := context.WithCancel(context.Background())
	errorResult := make(chan error, 1)
	go func() {
		_, err := client.Reporting.SubjectInsight(ctx, SubjectInsightRequest{Template: "security_events", Subject: "subject-123", RangeDays: new(int64(7))})
		errorResult <- err
	}()
	select {
	case <-requestStarted:
	case <-time.After(time.Second):
		t.Fatal("SubjectInsight request did not reach the server")
	}
	cancel()

	select {
	case err := <-errorResult:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("SubjectInsight error = %v, want context canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("SubjectInsight did not return after context cancellation")
	}
}

func TestReportingSubjectInsightNativeHTTPPreservesAuthAndErrors(t *testing.T) {
	var authorization string
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		authorization = request.Header.Get("Authorization")
		http.Error(response, "forbidden", http.StatusForbidden)
	}))
	defer server.Close()
	client := NewClient(&ClientConfig{BaseURL: server.URL, APIKey: "reporting-token"})
	defer func() { _ = client.Close(context.Background()) }()

	_, err := client.Reporting.SubjectInsight(context.Background(), SubjectInsightRequest{Template: "security_events", Subject: "subject-123", RangeDays: new(int64(7))})
	if err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("SubjectInsight error = %v, want propagated 403", err)
	}
	if authorization != "Bearer reporting-token" {
		t.Fatalf("Authorization = %q, want bearer token", authorization)
	}
}

func TestReportingSubjectInsightRejectsMalformedOptionalMetadata(t *testing.T) {
	responseBody := `{"data":{"buckets":[],"value":{"value":2,"unit":"count","sampleCount":2,"dataSufficiency":"sufficient","complete":true},"queryDurationMs":12,"snapshotAgeMs":1500,"eventLagP95Ms":320,"metadata":{}}}`
	doer := newCaptureDoer(http.StatusOK, responseBody)
	client := newAdminTestClient(t, doer, "http://localhost:8080")

	_, err := client.Reporting.SubjectInsight(context.Background(), SubjectInsightRequest{Template: "security_events", Subject: "subject-123", RangeDays: new(int64(7))})
	if err == nil {
		t.Fatal("SubjectInsight accepted malformed empty metadata; want rejection")
	}
	if !strings.Contains(err.Error(), "metadata") {
		t.Fatalf("error = %v, want mention of metadata", err)
	}
}

func TestReportingSubjectInsightRejectsMalformedOptionalSources(t *testing.T) {
	responseBody := `{"data":{"buckets":[],"value":{"value":2,"unit":"count","sampleCount":2,"dataSufficiency":"sufficient","complete":true},"queryDurationMs":12,"snapshotAgeMs":1500,"eventLagP95Ms":320,"sources":[{}]}}`
	doer := newCaptureDoer(http.StatusOK, responseBody)
	client := newAdminTestClient(t, doer, "http://localhost:8080")

	_, err := client.Reporting.SubjectInsight(context.Background(), SubjectInsightRequest{Template: "security_events", Subject: "subject-123", RangeDays: new(int64(7))})
	if err == nil {
		t.Fatal("SubjectInsight accepted malformed empty source entry; want rejection")
	}
	if !strings.Contains(err.Error(), "source") {
		t.Fatalf("error = %v, want mention of source", err)
	}
}

func TestReportingSubjectInsightRejectsMalformedOptionalTrust(t *testing.T) {
	responseBody := `{"data":{"buckets":[],"value":{"value":2,"unit":"count","sampleCount":2,"dataSufficiency":"sufficient","complete":true},"queryDurationMs":12,"snapshotAgeMs":1500,"eventLagP95Ms":320,"trust":{}}}`
	doer := newCaptureDoer(http.StatusOK, responseBody)
	client := newAdminTestClient(t, doer, "http://localhost:8080")

	_, err := client.Reporting.SubjectInsight(context.Background(), SubjectInsightRequest{Template: "security_events", Subject: "subject-123", RangeDays: new(int64(7))})
	if err == nil {
		t.Fatal("SubjectInsight accepted structurally incomplete trust; want rejection")
	}
	if !strings.Contains(err.Error(), "trust") {
		t.Fatalf("error = %v, want mention of trust", err)
	}
}

// TestClientsRecordTheRequestID proves the measurement, reporting, analytics and parser clients
// report the server's request id on the context recorder through a caller's doer and through the
// built-in HTTP client, including on a refusal, which is when a caller needs to quote it.
func TestClientsRecordTheRequestID(t *testing.T) {
	calls := map[string]func(ctx context.Context, client *CustdClient) error{
		"measurement": func(ctx context.Context, client *CustdClient) error {
			_, err := client.Measurement.Overview(ctx)
			return err
		},
		"reporting": func(ctx context.Context, client *CustdClient) error {
			_, err := client.Reporting.Outputs(ctx)
			return err
		},
		"analytics": func(ctx context.Context, client *CustdClient) error {
			_, err := client.Analytics.DashboardSummary(ctx)
			return err
		},
		"parsers": func(ctx context.Context, client *CustdClient) error {
			_, err := client.Parsers.List(ctx)
			return err
		},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(requestIDHeader, "req-http")
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"type":"not_found","status":404}`))
	}))
	t.Cleanup(server.Close)
	for name, call := range calls {
		doer := &captureDoer{status: http.StatusNotFound, body: `{"type":"not_found","status":404}`,
			headers: map[string]string{requestIDHeader: "req-doer"}}
		transports := map[string]*CustdClient{
			"doer": newAdminTestClient(t, doer, "http://localhost:8080"),
			"http": NewClient(&ClientConfig{BaseURL: server.URL, APIKey: "admin-token", FlushInterval: time.Hour}),
		}
		t.Cleanup(func() { _ = transports["http"].Close(context.Background()) })
		for transport, client := range transports {
			var recorder MetadataRecorder
			if err := call(WithMetadataRecorder(context.Background(), &recorder), client); err == nil {
				t.Fatalf("%s via %s: expected the 404", name, transport)
			}
			if want := "req-" + transport; recorder.RequestID != want {
				t.Errorf("%s via %s recorded %q, want %q", name, transport, recorder.RequestID, want)
			}
		}
	}
}

// TestReportingPreparedDataRoutes proves the receipt, output catalogue and output query reach the
// reporting API with the caller's body, a stored query document unchanged.
func TestReportingPreparedDataRoutes(t *testing.T) {
	const receipt, output = "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"
	document := `{"template":"count","metrics":["events"],"futureOption":true}`
	cases := []struct {
		name, body, method, path, wantBody string
		call                               func(*CustdClient) error
	}{
		{"receipt", preparedDataReceiptBody, http.MethodGet, "/api/v1/processing/" + receipt, "", func(c *CustdClient) error {
			_, err := c.Reporting.Receipt(context.Background(), receipt)
			return err
		}},
		{"outputs", preparedDataOutputListBody, http.MethodGet, "/api/v1/reporting/outputs", "", func(c *CustdClient) error {
			_, err := c.Reporting.Outputs(context.Background())
			return err
		}},
		{"output", preparedDataOutputBody, http.MethodGet, "/api/v1/reporting/outputs/" + output, "", func(c *CustdClient) error {
			_, err := c.Reporting.Output(context.Background(), output)
			return err
		}},
		{"typed query", preparedDataQueryBody, http.MethodPost, "/api/v1/reporting/outputs/" + output + "/query",
			`{"template":"count","metrics":["events"]}`, func(c *CustdClient) error {
				_, err := c.Reporting.QueryOutput(context.Background(), output, ReportingQueryRequest{Template: "count", Metrics: []string{"events"}})
				return err
			}},
		{"query document", preparedDataQueryBody, http.MethodPost, "/api/v1/reporting/outputs/" + output + "/query",
			document, func(c *CustdClient) error {
				_, err := c.Reporting.QueryOutputDocument(context.Background(), output, json.RawMessage(document))
				return err
			}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			doer := newCaptureDoer(http.StatusOK, testCase.body)
			if err := testCase.call(newAdminTestClient(t, doer, "http://localhost:8080")); err != nil {
				t.Fatalf("call error: %v", err)
			}
			assertPreparedDataRequest(t, doer, testCase.method, testCase.path, testCase.wantBody)
		})
	}
}
