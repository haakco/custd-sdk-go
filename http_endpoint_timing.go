package custd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// HTTPEndpointTimingEventTypeSlug is the global Custd event type for server-side endpoint timing.
	HTTPEndpointTimingEventTypeSlug = "http-endpoint-timing"
	// HTTPEndpointTimingSchemaVersion is the schema version for http-endpoint-timing events.
	HTTPEndpointTimingSchemaVersion = "1.0.0"
	// HTTPEndpointTimingMaxServiceLength is the maximum length of payload.service.
	HTTPEndpointTimingMaxServiceLength = 100
	// HTTPEndpointTimingMaxRouteLength is the maximum length of payload.route.
	HTTPEndpointTimingMaxRouteLength = 256
	// HTTPEndpointTimingMaxOccurredAtLength is the maximum length of payload.occurredAt.
	HTTPEndpointTimingMaxOccurredAtLength = 40
)

var httpEndpointTimingMethods = map[string]bool{
	http.MethodGet:     true,
	http.MethodHead:    true,
	http.MethodPost:    true,
	http.MethodPut:     true,
	http.MethodPatch:   true,
	http.MethodDelete:  true,
	http.MethodOptions: true,
}

var httpEndpointTimingStatusClasses = map[string]bool{
	"1xx":   true,
	"2xx":   true,
	"3xx":   true,
	"4xx":   true,
	"5xx":   true,
	"other": true,
}

// HTTPEndpointTimingInput describes one server-side HTTP endpoint timing observation.
type HTTPEndpointTimingInput struct {
	CompanySlug    string
	Environment    string
	Service        string
	Method         string
	Route          string
	StatusCode     int
	StatusClass    string
	DurationMs     int64
	DBQueries      *int64
	DBDurationMs   *int64
	SlowestQueryMs *int64
	OccurredAt     string
}

// HTTPEndpointTimingPayload is the schema-validated payload of an http-endpoint-timing event.
type HTTPEndpointTimingPayload struct {
	Service        string `json:"service"`
	Method         string `json:"method"`
	Route          string `json:"route"`
	StatusClass    string `json:"statusClass"`
	DurationMs     int64  `json:"durationMs"`
	DBQueries      *int64 `json:"dbQueries,omitempty"`
	DBDurationMs   *int64 `json:"dbDurationMs,omitempty"`
	SlowestQueryMs *int64 `json:"slowestQueryMs,omitempty"`
	OccurredAt     string `json:"occurredAt,omitempty"`
}

// HTTPEndpointTimingMiddlewareConfig configures HTTP endpoint timing capture for net/http handlers.
type HTTPEndpointTimingMiddlewareConfig struct {
	CompanySlug string
	Environment string
	Service     string
	// RouteFunc returns a bounded route template for the request. When nil or empty,
	// the middleware falls back to r.Pattern with any leading HTTP method prefix removed.
	// If neither yields a route template, no event is emitted so raw URLs are never shipped.
	RouteFunc func(*http.Request) string
	// DBMetricsFunc optionally reports per-request (dbQueries, dbDurationMs, slowestQueryMs).
	DBMetricsFunc func(*http.Request) (queries *int64, durationMs *int64, slowestMs *int64)
	// OnError optionally receives build or enqueue errors; HTTP responses are never blocked or failed.
	OnError func(error)
}

// StatusClassFromCode maps an HTTP status code to its bounded statusClass bucket.
func StatusClassFromCode(statusCode int) string {
	switch {
	case statusCode >= 100 && statusCode <= 199:
		return "1xx"
	case statusCode >= 200 && statusCode <= 299:
		return "2xx"
	case statusCode >= 300 && statusCode <= 399:
		return "3xx"
	case statusCode >= 400 && statusCode <= 499:
		return "4xx"
	case statusCode >= 500 && statusCode <= 599:
		return "5xx"
	default:
		return "other"
	}
}

// SanitizeEndpointTimingRoute validates and bounds a route template so raw URLs,
// query strings, and fragments are never transmitted.
func SanitizeEndpointTimingRoute(route string) (string, error) {
	trimmed := strings.TrimSpace(route)
	if trimmed == "" {
		return "", fmt.Errorf("custd: http endpoint timing route is required")
	}
	if strings.Contains(trimmed, "://") {
		return "", fmt.Errorf("custd: http endpoint timing route must be a bounded route template, not a full URL")
	}
	if idx := strings.IndexAny(trimmed, "?#"); idx >= 0 {
		trimmed = strings.TrimSpace(trimmed[:idx])
	}
	if trimmed == "" {
		return "", fmt.Errorf("custd: http endpoint timing route is empty after stripping query/fragment")
	}
	return truncateRunes(trimmed, HTTPEndpointTimingMaxRouteLength), nil
}

// NewHTTPEndpointTimingEvent validates, normalizes, and builds a server-side
// http-endpoint-timing event envelope.
func NewHTTPEndpointTimingEvent(input *HTTPEndpointTimingInput) (*EventEnvelope, error) {
	if input == nil {
		return nil, fmt.Errorf("custd: http endpoint timing input is required")
	}
	companySlug := strings.TrimSpace(input.CompanySlug)
	if companySlug == "" {
		return nil, fmt.Errorf("custd: http endpoint timing companySlug is required")
	}
	service := strings.TrimSpace(input.Service)
	if service == "" {
		return nil, fmt.Errorf("custd: http endpoint timing service is required")
	}
	if utf8.RuneCountInString(service) > HTTPEndpointTimingMaxServiceLength {
		return nil, fmt.Errorf("custd: http endpoint timing service exceeds %d characters", HTTPEndpointTimingMaxServiceLength)
	}
	method, err := normalizeEndpointTimingMethod(input.Method)
	if err != nil {
		return nil, err
	}
	route, err := SanitizeEndpointTimingRoute(input.Route)
	if err != nil {
		return nil, err
	}
	statusClass, err := normalizeEndpointTimingStatusClass(input.StatusClass, input.StatusCode)
	if err != nil {
		return nil, err
	}
	if err := validateEndpointTimingCounts(input); err != nil {
		return nil, err
	}
	occurredAt := strings.TrimSpace(input.OccurredAt)
	if utf8.RuneCountInString(occurredAt) > HTTPEndpointTimingMaxOccurredAtLength {
		return nil, fmt.Errorf("custd: http endpoint timing occurredAt exceeds %d characters", HTTPEndpointTimingMaxOccurredAtLength)
	}

	payload := HTTPEndpointTimingPayload{
		Service:        service,
		Method:         method,
		Route:          route,
		StatusClass:    statusClass,
		DurationMs:     input.DurationMs,
		DBQueries:      cloneInt64Ptr(input.DBQueries),
		DBDurationMs:   cloneInt64Ptr(input.DBDurationMs),
		SlowestQueryMs: cloneInt64Ptr(input.SlowestQueryMs),
		OccurredAt:     occurredAt,
	}
	encodedPayload, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("custd: marshal http endpoint timing payload: %w", err)
	}

	timestamp := occurredAt
	if timestamp == "" {
		timestamp = time.Now().UTC().Format(time.RFC3339Nano)
	}
	event := &EventEnvelope{
		EventTypeSlug: HTTPEndpointTimingEventTypeSlug,
		SchemaVersion: HTTPEndpointTimingSchemaVersion,
		Timestamp:     timestamp,
		CompanySlug:   companySlug,
		Environment:   strings.TrimSpace(input.Environment),
		Context: EventContext{
			Device: &DeviceContext{Type: "server"},
		},
		Payload: encodedPayload,
	}
	fillEnvelopeDefaults(event)
	if err := ValidateEvent(event); err != nil {
		return nil, err
	}
	return event, nil
}

// RecordHTTPEndpointTiming builds and enqueues an http-endpoint-timing event via Track.
func (c *CustdClient) RecordHTTPEndpointTiming(ctx context.Context, input *HTTPEndpointTimingInput) error {
	if c == nil {
		return fmt.Errorf("custd: client is required")
	}
	event, err := NewHTTPEndpointTimingEvent(input)
	if err != nil {
		return err
	}
	return c.Track(ctx, event)
}

// HTTPEndpointTimingMiddleware wraps an http.Handler to record bounded endpoint latency.
// It fails open: missing route templates or queue/build errors never fail the HTTP response.
func (c *CustdClient) HTTPEndpointTimingMiddleware(config HTTPEndpointTimingMiddlewareConfig) func(http.Handler) http.Handler {
	return HTTPEndpointTimingMiddleware(c, config)
}

// HTTPEndpointTimingMiddleware wraps an http.Handler to record bounded endpoint latency.
func HTTPEndpointTimingMiddleware(client *CustdClient, config HTTPEndpointTimingMiddlewareConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if client == nil {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			recorder := &timingResponseWriter{ResponseWriter: w, statusCode: http.StatusOK}
			started := time.Now()
			defer func() {
				route := resolveEndpointTimingRoute(r, config.RouteFunc)
				if route == "" {
					return
				}
				durationMs := max(time.Since(started).Milliseconds(), 0)
				input := &HTTPEndpointTimingInput{
					CompanySlug: config.CompanySlug,
					Environment: config.Environment,
					Service:     config.Service,
					Method:      r.Method,
					Route:       route,
					StatusCode:  recorder.statusCode,
					DurationMs:  durationMs,
				}
				if config.DBMetricsFunc != nil {
					input.DBQueries, input.DBDurationMs, input.SlowestQueryMs = config.DBMetricsFunc(r)
				}
				if err := client.RecordHTTPEndpointTiming(context.WithoutCancel(r.Context()), input); err != nil && config.OnError != nil {
					config.OnError(err)
				}
			}()
			next.ServeHTTP(recorder, r)
		})
	}
}

func resolveEndpointTimingRoute(r *http.Request, routeFunc func(*http.Request) string) string {
	if routeFunc != nil {
		if route := strings.TrimSpace(routeFunc(r)); route != "" {
			return route
		}
	}
	pattern := strings.TrimSpace(r.Pattern)
	if pattern == "" {
		return ""
	}
	if methodPrefix, rest, found := strings.Cut(pattern, " "); found {
		if httpEndpointTimingMethods[strings.ToUpper(strings.TrimSpace(methodPrefix))] {
			return strings.TrimSpace(rest)
		}
	}
	return pattern
}

type timingResponseWriter struct {
	http.ResponseWriter
	statusCode  int
	wroteHeader bool
}

func (w *timingResponseWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.statusCode = code
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *timingResponseWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.wroteHeader = true
	}
	return w.ResponseWriter.Write(p)
}

func (w *timingResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func normalizeEndpointTimingMethod(method string) (string, error) {
	normalized := strings.ToUpper(strings.TrimSpace(method))
	if !httpEndpointTimingMethods[normalized] {
		return "", fmt.Errorf("custd: unsupported http endpoint timing method %q", method)
	}
	return normalized, nil
}

func normalizeEndpointTimingStatusClass(statusClass string, statusCode int) (string, error) {
	trimmed := strings.TrimSpace(statusClass)
	if trimmed != "" {
		if !httpEndpointTimingStatusClasses[trimmed] {
			return "", fmt.Errorf("custd: invalid http endpoint timing statusClass %q", statusClass)
		}
		return trimmed, nil
	}
	return StatusClassFromCode(statusCode), nil
}

func validateEndpointTimingCounts(input *HTTPEndpointTimingInput) error {
	if input.DurationMs < 0 {
		return fmt.Errorf("custd: http endpoint timing durationMs must be >= 0")
	}
	if input.DBQueries != nil && *input.DBQueries < 0 {
		return fmt.Errorf("custd: http endpoint timing dbQueries must be >= 0")
	}
	if input.DBDurationMs != nil && *input.DBDurationMs < 0 {
		return fmt.Errorf("custd: http endpoint timing dbDurationMs must be >= 0")
	}
	if input.SlowestQueryMs != nil && *input.SlowestQueryMs < 0 {
		return fmt.Errorf("custd: http endpoint timing slowestQueryMs must be >= 0")
	}
	return nil
}

func cloneInt64Ptr(v *int64) *int64 {
	if v == nil {
		return nil
	}
	copied := *v
	return &copied
}

func truncateRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	count := 0
	for idx := range s {
		if count == maxRunes {
			return s[:idx]
		}
		count++
	}
	return s
}
