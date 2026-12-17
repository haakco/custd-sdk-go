package custd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type endpointTimingFixture struct {
	EventTypeSlug string `json:"eventTypeSlug"`
	SchemaVersion string `json:"schemaVersion"`
	Valid         struct {
		Input           HTTPEndpointTimingInput `json:"input"`
		ExpectedPayload map[string]any          `json:"expectedPayload"`
	} `json:"valid"`
	Minimal struct {
		Input           HTTPEndpointTimingInput `json:"input"`
		ExpectedPayload map[string]any          `json:"expectedPayload"`
	} `json:"minimal"`
	RouteNormalization []struct {
		Raw      string `json:"raw"`
		Expected string `json:"expected"`
	} `json:"routeNormalization"`
	StatusClasses []struct {
		StatusCode int    `json:"statusCode"`
		Expected   string `json:"expected"`
	} `json:"statusClasses"`
	Rejected []struct {
		Name  string                  `json:"name"`
		Input HTTPEndpointTimingInput `json:"input"`
	} `json:"rejected"`
}

func loadEndpointTimingFixture(t *testing.T) endpointTimingFixture {
	t.Helper()
	var fixture endpointTimingFixture
	if err := json.Unmarshal(readContractFixture(t, "http-endpoint-timing.json"), &fixture); err != nil {
		t.Fatalf("unmarshal http-endpoint-timing fixture: %v", err)
	}
	return fixture
}

func TestHTTPEndpointTimingContractFixture(t *testing.T) {
	fixture := loadEndpointTimingFixture(t)

	for _, tc := range []struct {
		name            string
		input           HTTPEndpointTimingInput
		expectedPayload map[string]any
	}{
		{name: "valid", input: fixture.Valid.Input, expectedPayload: fixture.Valid.ExpectedPayload},
		{name: "minimal", input: fixture.Minimal.Input, expectedPayload: fixture.Minimal.ExpectedPayload},
	} {
		event, err := NewHTTPEndpointTimingEvent(&tc.input)
		if err != nil {
			t.Fatalf("%s: NewHTTPEndpointTimingEvent failed: %v", tc.name, err)
		}
		if event.EventTypeSlug != fixture.EventTypeSlug || event.SchemaVersion != fixture.SchemaVersion {
			t.Fatalf("%s: unexpected event metadata %+v", tc.name, event)
		}
		if event.Context.Device == nil || event.Context.Device.Type != "server" {
			t.Fatalf("%s: expected server device context, got %+v", tc.name, event.Context)
		}
		var gotPayload map[string]any
		if err := json.Unmarshal(event.Payload, &gotPayload); err != nil {
			t.Fatalf("%s: unmarshal payload: %v", tc.name, err)
		}
		wantBytes, _ := json.Marshal(tc.expectedPayload)
		gotBytes, _ := json.Marshal(gotPayload)
		if string(wantBytes) != string(gotBytes) {
			t.Fatalf("%s: payload mismatch:\n got: %s\nwant: %s", tc.name, gotBytes, wantBytes)
		}
	}

	for _, tc := range fixture.RouteNormalization {
		got, err := SanitizeEndpointTimingRoute(tc.Raw)
		if err != nil || got != tc.Expected {
			t.Fatalf("SanitizeEndpointTimingRoute(%q) = %q, %v; want %q", tc.Raw, got, err, tc.Expected)
		}
	}

	longRoute := "/" + strings.Repeat("a", 300)
	bounded, err := SanitizeEndpointTimingRoute(longRoute)
	if err != nil || len(bounded) != HTTPEndpointTimingMaxRouteLength {
		t.Fatalf("long route bounded len = %d, err = %v", len(bounded), err)
	}

	for _, tc := range fixture.StatusClasses {
		if got := StatusClassFromCode(tc.StatusCode); got != tc.Expected {
			t.Fatalf("StatusClassFromCode(%d) = %q, want %q", tc.StatusCode, got, tc.Expected)
		}
	}

	for _, tc := range fixture.Rejected {
		if _, err := NewHTTPEndpointTimingEvent(&tc.Input); err == nil {
			t.Fatalf("expected rejection for %s", tc.Name)
		}
	}
}

func TestHTTPEndpointTimingMiddlewareUsesPatternAndFailsOpen(t *testing.T) {
	var batches []eventBatchRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var batch eventBatchRequest
		if err := json.NewDecoder(r.Body).Decode(&batch); err != nil {
			t.Errorf("decode batch: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		batches = append(batches, batch)
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"success":true,"results":[{"eventUuid":"e","success":true,"status":202}]}`))
	}))
	defer server.Close()

	compressionDisabled := false
	client := NewClient(&ClientConfig{
		BaseURL:            server.URL,
		APIKey:             "test-key",
		Environment:        "production",
		BatchSize:          1,
		CompressionEnabled: &compressionDisabled,
	})
	defer func() { _ = client.Close(context.Background()) }()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("ok"))
	})

	dbQueries := int64(3)
	dbDuration := int64(42)
	slowest := int64(19)
	handler := client.HTTPEndpointTimingMiddleware(HTTPEndpointTimingMiddlewareConfig{
		CompanySlug: "acme",
		Service:     "orders-api",
		DBMetricsFunc: func(*http.Request) (*int64, *int64, *int64) {
			return &dbQueries, &dbDuration, &slowest
		},
	})(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/orders/123?token=secret", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", rec.Code)
	}
	// Requests with no route template and no pattern must fail open without emitting raw URLs.
	noPatternHandler := client.HTTPEndpointTimingMiddleware(HTTPEndpointTimingMiddlewareConfig{
		CompanySlug: "acme",
		Service:     "orders-api",
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	noPatternRec := httptest.NewRecorder()
	noPatternHandler.ServeHTTP(noPatternRec, httptest.NewRequest(http.MethodGet, "/raw/path/123?token=secret", nil))
	if noPatternRec.Code != http.StatusNoContent {
		t.Fatalf("no-pattern status = %d, want 204", noPatternRec.Code)
	}

	if len(batches) != 1 || len(batches[0].Events) != 1 {
		t.Fatalf("expected 1 batch with 1 event, got %+v", batches)
	}
	ev := batches[0].Events[0]
	if ev.Labels[EnvironmentLabelKey] != "production" {
		t.Fatalf("expected environment label, got %+v", ev.Labels)
	}
	var payload HTTPEndpointTimingPayload
	if err := json.Unmarshal(ev.Payload, &payload); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if payload.Route != "/api/v1/orders/{id}" || payload.Method != http.MethodGet || payload.StatusClass != "2xx" ||
		payload.DBQueries == nil || *payload.DBQueries != 3 {
		t.Fatalf("unexpected payload %+v", payload)
	}
}
