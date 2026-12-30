package custd

import (
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"time"
)

// The OTLP numbers of what this SDK sends.
const (
	spanKindServer   = 2
	spanKindClient   = 3
	spanKindConsumer = 5
	spanStatusError  = 2
)

const unmatchedRoute = "unmatched"

// traceMethods are the methods that are sent. Any other is the caller's own text, and becomes OpenTelemetry's _OTHER.
var traceMethods = []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "CONNECT", "TRACE"}

// traceOutcome says what a request or a job was and how it ended.
type traceOutcome struct {
	kind                           int
	name, method, route, errorType string
	statusCode                     int
	hasFailed                      bool
}

// requestOutcome takes an empty route for a request that matched none, and status 0 for one that was not answered.
func requestOutcome(method, route string, statusCode int, errorType string) traceOutcome {
	if !slices.Contains(traceMethods, method) {
		method = "_OTHER"
	}
	if route == "" {
		route = unmatchedRoute
	}
	return traceOutcome{
		kind: spanKindServer, name: method + " " + route, method: method, route: route,
		statusCode: statusCode, hasFailed: statusCode >= 500, errorType: errorType,
	}
}

func jobOutcome(name string, hasFailed bool, errorType string) traceOutcome {
	return traceOutcome{kind: spanKindConsumer, name: name, hasFailed: hasFailed, errorType: errorType}
}

type otlpRequest struct {
	ResourceSpans []otlpResourceSpans `json:"resourceSpans"`
}
type otlpResourceSpans struct {
	Resource   otlpResource     `json:"resource"`
	ScopeSpans []otlpScopeSpans `json:"scopeSpans"`
}
type otlpResource struct {
	Attributes otlpAttributes `json:"attributes"`
}
type otlpScopeSpans struct {
	Spans []otlpSpan `json:"spans"`
}
type otlpSpan struct {
	TraceID           string         `json:"traceId"`
	SpanID            string         `json:"spanId"`
	ParentSpanID      string         `json:"parentSpanId,omitempty"`
	Name              string         `json:"name"`
	Kind              int            `json:"kind"`
	StartTimeUnixNano string         `json:"startTimeUnixNano"`
	EndTimeUnixNano   string         `json:"endTimeUnixNano"`
	Attributes        otlpAttributes `json:"attributes"`
	Status            *otlpStatus    `json:"status,omitempty"`
}
type otlpStatus struct {
	Code int `json:"code"`
}
type otlpAttribute struct {
	Key   string    `json:"key"`
	Value otlpValue `json:"value"`
}
type otlpValue struct {
	StringValue string   `json:"stringValue,omitempty"`
	IntValue    string   `json:"intValue,omitempty"`
	DoubleValue *float64 `json:"doubleValue,omitempty"`
}

type otlpAttributes []otlpAttribute

// text adds an attribute, unless it is empty.
func (a *otlpAttributes) text(key, value string) {
	if value != "" {
		*a = append(*a, otlpAttribute{key, otlpValue{StringValue: value}})
	}
}

func (a *otlpAttributes) count(key string, value int) {
	*a = append(*a, otlpAttribute{key, otlpValue{IntValue: strconv.Itoa(value)}})
}

// encode writes the trace as an OTLP/HTTP JSON request. The trace has ended, so nothing changes it any more.
func (f *finishedTrace) encode(config *TraceConfig, newID func(size int) string) ([]byte, error) {
	var resource otlpAttributes
	resource.text("service.name", config.ServiceName)
	resource.text("service.version", config.Release)
	resource.text("deployment.environment.name", config.Environment)
	resource.text("vcs.ref.head.revision", config.Commit)
	resource.text("telemetry.sdk.name", "custd")
	spans := make([]otlpSpan, 0, 1+len(f.queries))
	spans = append(spans, f.rootSpan())
	for i := range f.queries {
		spans = append(spans, f.querySpan(&f.queries[i], newID(8)))
	}
	return json.Marshal(otlpRequest{[]otlpResourceSpans{{otlpResource{resource}, []otlpScopeSpans{{spans}}}}})
}

func (f *finishedTrace) rootSpan() otlpSpan {
	outcome := &f.outcome
	var attributes otlpAttributes
	attributes.text("http.route", outcome.route)
	attributes.text("http.request.method", outcome.method)
	if outcome.statusCode != 0 {
		attributes.count("http.response.status_code", outcome.statusCode)
	}
	if outcome.hasFailed {
		attributes.text("error.type", outcome.errorType)
	}
	attributes.count("db.query.count", f.queryCount)
	queryMs := math.Round(float64(f.queryTime)/float64(time.Millisecond)*10) / 10
	attributes = append(attributes, otlpAttribute{"db.duration_ms", otlpValue{DoubleValue: &queryMs}})
	span := f.span(outcome.name, outcome.kind, f.startedAt, f.endedAt.Sub(f.startedAt), attributes)
	span.SpanID, span.ParentSpanID = f.ids.SpanID, f.parentSpanID
	if outcome.hasFailed {
		span.Status = &otlpStatus{spanStatusError}
	}
	return span
}

func (f *finishedTrace) querySpan(query *traceQuery, id string) otlpSpan {
	var attributes otlpAttributes
	attributes.text("db.system.name", query.system)
	attributes.text("db.query.text", sqlWithoutValues(query.system, query.sql))
	span := f.span(query.system, spanKindClient, query.startedAt, query.duration, attributes)
	span.SpanID, span.ParentSpanID = id, f.ids.SpanID
	return span
}

func (f *finishedTrace) span(name string, kind int, startedAt time.Time, duration time.Duration, attributes otlpAttributes) otlpSpan {
	attributes.text("custd.trace.kept", f.kept)
	start := startedAt.UnixNano()
	return otlpSpan{
		TraceID: f.ids.TraceID, Name: name, Kind: kind, Attributes: attributes,
		StartTimeUnixNano: strconv.FormatInt(start, 10),
		// Custd refuses a span that ends before it starts, and a clock can be set back.
		EndTimeUnixNano: strconv.FormatInt(start+max(int64(duration), 0), 10),
	}
}
