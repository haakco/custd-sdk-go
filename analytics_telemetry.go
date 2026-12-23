package custd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Tenant telemetry reads: traces, logs, service dependencies, route health, correlated
// incidents and saved queries. The credential names the tenant.

const telemetrySavedQueriesPath = "/api/v1/telemetry/saved-queries"

// TelemetryEnvelope wraps one telemetry answer. Pass Cursor to the next search when HasMore.
type TelemetryEnvelope[T any] struct {
	Data    T      `json:"data"`
	Count   int    `json:"count"`
	HasMore bool   `json:"hasMore"`
	Cursor  string `json:"cursor,omitempty"`
	Source  string `json:"source"`
}

// TelemetryTraceSummary is one trace in a search.
type TelemetryTraceSummary struct {
	TraceID     string    `json:"traceId"`
	SiteUUID    string    `json:"siteUuid,omitempty"`
	ServiceName string    `json:"serviceName"`
	HTTPRoute   string    `json:"httpRoute,omitempty"`
	StatusCode  int       `json:"statusCode,omitempty"`
	DurationMS  int64     `json:"durationMs"`
	SpanCount   int       `json:"spanCount"`
	ErrorCount  int       `json:"errorCount"`
	StartTime   time.Time `json:"startTime"`
	CommitSHA   string    `json:"commitSha,omitempty"`
	ReleaseName string    `json:"releaseName,omitempty"`
}

// TelemetrySpan is one span of a trace waterfall.
type TelemetrySpan struct {
	SpanID       string    `json:"spanId"`
	ParentSpanID string    `json:"parentSpanId,omitempty"`
	ServiceName  string    `json:"serviceName"`
	Route        string    `json:"route,omitempty"`
	StatusCode   string    `json:"statusCode,omitempty"`
	HTTPStatus   int64     `json:"httpStatus,omitempty"`
	StartTime    time.Time `json:"startTime"`
	DurationMS   int64     `json:"durationMs"`
	DBSystem     string    `json:"dbSystem,omitempty"`
	DBSQLShape   string    `json:"dbSqlShape,omitempty"`
}

// TelemetryTraceDetail is one whole trace waterfall.
type TelemetryTraceDetail struct {
	Summary TelemetryTraceSummary `json:"summary"`
	Spans   []TelemetrySpan       `json:"spans"`
	Source  string                `json:"source"`
}

// TelemetryTraceFilter narrows a trace search. A zero field leaves that filter off.
type TelemetryTraceFilter struct {
	ServiceName   string    `json:"ServiceName"`
	HTTPRoute     string    `json:"HTTPRoute"`
	MinDurationMS int64     `json:"MinDurationMS"`
	ErrorsOnly    bool      `json:"ErrorsOnly"`
	From          time.Time `json:"From"`
	To            time.Time `json:"To"`
	Limit         int       `json:"Limit"`
	Cursor        string    `json:"Cursor"`
}

// TelemetryLogEntry is one scrubbed log record.
type TelemetryLogEntry struct {
	Timestamp   time.Time `json:"timestamp"`
	ServiceName string    `json:"serviceName"`
	Environment string    `json:"environment,omitempty"`
	Severity    string    `json:"severity,omitempty"`
	Route       string    `json:"route,omitempty"`
	TraceID     string    `json:"traceId,omitempty"`
	Body        string    `json:"body"`
	CommitSHA   string    `json:"commitSha,omitempty"`
}

// TelemetryLogFilter narrows a log search. A zero field leaves that filter off.
type TelemetryLogFilter struct {
	ServiceName string    `json:"ServiceName"`
	Severity    string    `json:"Severity"`
	TraceID     string    `json:"TraceID"`
	Route       string    `json:"Route"`
	Contains    string    `json:"Contains"`
	From        time.Time `json:"From"`
	To          time.Time `json:"To"`
	Limit       int       `json:"Limit"`
	Cursor      string    `json:"Cursor"`
}

// TelemetryLogContextRequest selects the logs up to Window either side of Anchor. Window is sent
// as nanoseconds; a zero Anchor or Window takes the server's default.
type TelemetryLogContextRequest struct {
	ServiceName string        `json:"ServiceName"`
	TraceID     string        `json:"TraceID"`
	Anchor      time.Time     `json:"Anchor"`
	Window      time.Duration `json:"Window"`
	Limit       int           `json:"Limit"`
}

// TelemetryServiceDependency is one caller-to-callee edge with its estimated latency percentiles.
type TelemetryServiceDependency struct {
	CallerService string `json:"callerService"`
	CalleeService string `json:"calleeService"`
	CallKind      string `json:"callKind"`
	CallCount     int64  `json:"callCount"`
	ErrorCount    int64  `json:"errorCount"`
	P50MS         int64  `json:"p50Ms"`
	P95MS         int64  `json:"p95Ms"`
	P99MS         int64  `json:"p99Ms"`
}

// TelemetryDependenciesOptions bounds the dependency window. A zero time takes the server's
// default.
type TelemetryDependenciesOptions struct {
	From time.Time
	To   time.Time
}

// TelemetryRuntimeHealthOptions names the service route to read and how many hours to look back;
// the server uses 24 hours for a window outside 1 to 720.
type TelemetryRuntimeHealthOptions struct {
	Service     string
	Route       string
	WindowHours int
}

// TelemetryRuntimeHealth is one service route's recent health and telemetry coverage.
type TelemetryRuntimeHealth struct {
	ServiceName       string     `json:"serviceName"`
	Route             string     `json:"route,omitempty"`
	OpenErrors        int64      `json:"openErrors"`
	ErrorRate         float64    `json:"errorRate"`
	P95MS             int64      `json:"p95Ms"`
	LastSeenAt        *time.Time `json:"lastSeenAt,omitempty"`
	TelemetryCoverage string     `json:"telemetryCoverage"`
}

// TelemetryIncidentRequest names an incident by any one of its anchors.
type TelemetryIncidentRequest struct {
	TraceID   string    `json:"TraceID"`
	IssueUUID string    `json:"IssueUUID"`
	SiteUUID  string    `json:"SiteUUID"`
	Service   string    `json:"Service"`
	Route     string    `json:"Route"`
	From      time.Time `json:"From"`
	To        time.Time `json:"To"`
}

// TelemetryIncidentContext is the trace, logs, health and dependencies correlated with one anchor.
// CodeEvidence has no fixed shape in the contract, so it is kept as raw JSON.
type TelemetryIncidentContext struct {
	Anchor       string                       `json:"anchor"`
	Trace        *TelemetryTraceDetail        `json:"trace,omitempty"`
	Logs         []TelemetryLogEntry          `json:"logs,omitempty"`
	Health       *TelemetryRuntimeHealth      `json:"health,omitempty"`
	Dependencies []TelemetryServiceDependency `json:"dependencies,omitempty"`
	CodeEvidence json.RawMessage              `json:"codeEvidence,omitempty"`
	NextCalls    []string                     `json:"nextCalls,omitempty"`
}

// TelemetrySignalKind is what a saved query searches.
type TelemetrySignalKind string

const (
	TelemetrySignalTraces    TelemetrySignalKind = "traces"
	TelemetrySignalLogs      TelemetrySignalKind = "logs"
	TelemetrySignalIncidents TelemetrySignalKind = "incidents"
)

// TelemetrySavedQueryFilter is a saved query's free-form filter, stored as sent.
type TelemetrySavedQueryFilter map[string]any

// TelemetrySavedQuery is one tenant investigation preset. When saving, an empty QueryUUID creates
// a new query, and the server sets both timestamps.
type TelemetrySavedQuery struct {
	QueryUUID  string                    `json:"queryUuid"`
	QueryName  string                    `json:"queryName"`
	SignalKind TelemetrySignalKind       `json:"signalKind"`
	Filter     TelemetrySavedQueryFilter `json:"filter"`
	CreatedAt  time.Time                 `json:"createdAt"`
	UpdatedAt  time.Time                 `json:"updatedAt"`
}

// TelemetryTrace reads one trace waterfall by its 32-hex W3C trace id.
func (a *AnalyticsEventClient) TelemetryTrace(
	ctx context.Context, traceID string,
) (*TelemetryEnvelope[TelemetryTraceDetail], error) {
	trimmed := strings.TrimSpace(traceID)
	if trimmed == "" {
		return nil, validationErrorf("custd: traceId is required")
	}
	return telemetryCall[TelemetryEnvelope[TelemetryTraceDetail]](
		ctx, a, http.MethodGet, "/api/v1/telemetry/traces/"+url.PathEscape(trimmed), nil,
	)
}

// SearchTelemetryTraces searches trace summaries.
func (a *AnalyticsEventClient) SearchTelemetryTraces(
	ctx context.Context, filter TelemetryTraceFilter,
) (*TelemetryEnvelope[[]TelemetryTraceSummary], error) {
	return telemetryCall[TelemetryEnvelope[[]TelemetryTraceSummary]](
		ctx, a, http.MethodPost, "/api/v1/telemetry/traces/search", filter,
	)
}

// SearchTelemetryLogs searches scrubbed logs.
func (a *AnalyticsEventClient) SearchTelemetryLogs(
	ctx context.Context, filter TelemetryLogFilter,
) (*TelemetryEnvelope[[]TelemetryLogEntry], error) {
	return telemetryCall[TelemetryEnvelope[[]TelemetryLogEntry]](
		ctx, a, http.MethodPost, "/api/v1/telemetry/logs/search", filter,
	)
}

// TelemetryLogContext reads the logs surrounding one moment.
func (a *AnalyticsEventClient) TelemetryLogContext(
	ctx context.Context, req TelemetryLogContextRequest,
) (*TelemetryEnvelope[[]TelemetryLogEntry], error) {
	return telemetryCall[TelemetryEnvelope[[]TelemetryLogEntry]](
		ctx, a, http.MethodPost, "/api/v1/telemetry/logs/context", req,
	)
}

// TelemetryDependencies lists the calls between the tenant's services.
func (a *AnalyticsEventClient) TelemetryDependencies(
	ctx context.Context, options TelemetryDependenciesOptions,
) (*TelemetryEnvelope[[]TelemetryServiceDependency], error) {
	path := siteQueryPath("/api/v1/telemetry/dependencies", url.Values{
		"from": {telemetryTimeQuery(options.From)}, "to": {telemetryTimeQuery(options.To)},
	})
	return telemetryCall[TelemetryEnvelope[[]TelemetryServiceDependency]](ctx, a, http.MethodGet, path, nil)
}

// TelemetryRuntimeHealth reads one service route's health and telemetry coverage.
func (a *AnalyticsEventClient) TelemetryRuntimeHealth(
	ctx context.Context, options TelemetryRuntimeHealthOptions,
) (*TelemetryEnvelope[TelemetryRuntimeHealth], error) {
	path := siteQueryPath("/api/v1/telemetry/health", url.Values{
		"service":     {strings.TrimSpace(options.Service)},
		"route":       {strings.TrimSpace(options.Route)},
		"windowHours": {sitePositiveInt(options.WindowHours)},
	})
	return telemetryCall[TelemetryEnvelope[TelemetryRuntimeHealth]](ctx, a, http.MethodGet, path, nil)
}

// TelemetryIncidentContext reads the signals correlated with one incident anchor.
func (a *AnalyticsEventClient) TelemetryIncidentContext(
	ctx context.Context, req TelemetryIncidentRequest,
) (*TelemetryIncidentContext, error) {
	return telemetryCall[TelemetryIncidentContext](ctx, a, http.MethodPost, "/api/v1/telemetry/incidents", req)
}

// ListTelemetrySavedQueries lists the tenant's saved telemetry queries.
func (a *AnalyticsEventClient) ListTelemetrySavedQueries(
	ctx context.Context,
) (*TelemetryEnvelope[[]TelemetrySavedQuery], error) {
	return telemetryCall[TelemetryEnvelope[[]TelemetrySavedQuery]](
		ctx, a, http.MethodGet, telemetrySavedQueriesPath, nil,
	)
}

// UpsertTelemetrySavedQuery saves a telemetry query.
func (a *AnalyticsEventClient) UpsertTelemetrySavedQuery(
	ctx context.Context, query TelemetrySavedQuery,
) (*TelemetrySavedQuery, error) {
	return telemetryCall[TelemetrySavedQuery](ctx, a, http.MethodPost, telemetrySavedQueriesPath, query)
}

// DeleteTelemetrySavedQuery deletes a saved telemetry query.
func (a *AnalyticsEventClient) DeleteTelemetrySavedQuery(ctx context.Context, queryUUID string) error {
	trimmed := strings.TrimSpace(queryUUID)
	if trimmed == "" {
		return validationErrorf("custd: queryUuid is required")
	}
	return a.request(ctx, http.MethodDelete, telemetrySavedQueriesPath+"/"+url.PathEscape(trimmed), nil, nil)
}

func telemetryCall[T any](ctx context.Context, a *AnalyticsEventClient, method, path string, payload any) (*T, error) {
	var out T
	if err := a.request(ctx, method, path, payload, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func telemetryTimeQuery(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}
