package custd

import (
	"context"
	"time"
)

var analyticsReadSurfaceRows = []surfaceRow{
	{
		id:   "analytics-api GET /api/v1/reporting/dashboards",
		path: "/api/v1/reporting/dashboards",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Reporting.ListDashboards(context.Background())
			return err
		},
	},
	{
		id:   "analytics-api POST /api/v1/reporting/dashboard-data-generations",
		path: "/api/v1/reporting/dashboard-data-generations",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Reporting.GenerateDashboardData(context.Background(), ReportingDashboardGenerationRequest{})
			return err
		},
	},

	{
		id:   "analytics-api POST /api/v1/reporting/draft-preview",
		path: "/api/v1/reporting/draft-preview",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Reporting.PreviewDraft(context.Background(), ReportingDraftPreviewRequest{})
			return err
		},
	},
	{
		id:   "analytics-api GET /api/v1/analytics/active-now",
		path: "/api/v1/analytics/active-now",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Analytics.ActiveNow(context.Background(), "a1")
			return err
		},
	},
	{
		id:   "analytics-api GET /api/v1/analytics/dashboard-summary",
		path: "/api/v1/analytics/dashboard-summary",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Analytics.DashboardSummary(context.Background())
			return err
		},
	},
	{
		id:   "analytics-api GET /api/v1/telemetry/event-count",
		path: "/api/v1/telemetry/event-count",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Analytics.TelemetryEventCount(context.Background(), "2026-11-26", "a1")
			return err
		},
	},
	{
		id:   "analytics-api GET /api/v1/telemetry/dependencies",
		path: "/api/v1/telemetry/dependencies",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Analytics.TelemetryDependencies(context.Background(), TelemetryDependenciesOptions{
				From: time.Date(2026, 11, 20, 6, 0, 0, 0, time.UTC), To: time.Date(2026, 11, 21, 6, 0, 0, 0, time.UTC),
			})
			return err
		},
	},
	{
		id:   "analytics-api POST /api/v1/telemetry/health/lookup",
		path: "/api/v1/telemetry/health/lookup",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Analytics.TelemetryRuntimeHealth(context.Background(), TelemetryRuntimeHealthLookup{
				Routes: []TelemetryRoute{{Route: "/orders"}},
			})
			return err
		},
	},
	{
		id:   "analytics-api GET /api/v1/telemetry/metrics",
		path: "/api/v1/telemetry/metrics",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Analytics.ListTelemetryMetrics(context.Background(), TelemetryMetricListOptions{Search: "cpu", Cursor: "c1", Limit: 10})
			return err
		},
	},
	{
		id:   "analytics-api GET /api/v1/telemetry/metrics/labels",
		path: "/api/v1/telemetry/metrics/labels",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Analytics.ListTelemetryMetricLabels(context.Background(), TelemetryMetricLabelsOptions{Metric: "m1", Label: "state", Limit: 10})
			return err
		},
	},
	{
		id:   "analytics-api POST /api/v1/telemetry/metrics/query",
		path: "/api/v1/telemetry/metrics/query",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Analytics.QueryTelemetryMetric(context.Background(), TelemetryMetricQuery{Metric: "m1"})
			return err
		},
	},
	{
		id:   "analytics-api GET /api/v1/telemetry/systems",
		path: "/api/v1/telemetry/systems",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Analytics.ListTelemetrySystems(context.Background(), TelemetrySystemListOptions{Search: "web", Kind: TelemetrySystemKindHost, Environment: "prod", Cursor: "c1", Limit: 10})
			return err
		},
	},
	{
		id:   "analytics-api GET /api/v1/telemetry/systems/{systemId}/usage",
		path: "/api/v1/telemetry/systems/s1/usage",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Analytics.TelemetrySystemUsage(context.Background(), "s1", ResourceUsageRangeDay)
			return err
		},
	},
	{
		id:   "analytics-api GET /api/v1/telemetry/systems/{systemId}/live",
		path: "/api/v1/telemetry/systems/s1/live",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Analytics.TelemetrySystemLive(context.Background(), "s1", ResourceUsageSpeedFastest)
			return err
		},
	},
	{
		id:   "analytics-api GET /api/v1/telemetry/system-usage",
		path: "/api/v1/telemetry/system-usage",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Analytics.ListTelemetrySystemUsage(context.Background(), TelemetrySystemUsageListOptions{Search: "web", Kind: TelemetrySystemKindHost, Environment: "prod", Cursor: "c1", Limit: 10, Range: ResourceUsageRangeWeek})
			return err
		},
	},
	{
		id:   "analytics-api GET /api/v1/telemetry/saved-queries",
		path: "/api/v1/telemetry/saved-queries",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Analytics.ListTelemetrySavedQueries(context.Background())
			return err
		},
	},
	{
		id:   "analytics-api POST /api/v1/telemetry/saved-queries",
		path: "/api/v1/telemetry/saved-queries",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Analytics.UpsertTelemetrySavedQuery(context.Background(), TelemetrySavedQueryRequest{})
			return err
		},
	},
	{
		id:   "analytics-api DELETE /api/v1/telemetry/saved-queries/{queryUuid}",
		path: "/api/v1/telemetry/saved-queries/q1",
		call: func(e *surfaceEnv) error {
			return e.client.Analytics.DeleteTelemetrySavedQuery(context.Background(), "q1")
		},
	},
	{
		id:   "analytics-api GET /api/v1/telemetry/traces/{traceId}",
		path: "/api/v1/telemetry/traces/t1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Analytics.TelemetryTrace(context.Background(), "t1")
			return err
		},
	},
	{
		id:   "analytics-api POST /api/v1/telemetry/traces/search",
		path: "/api/v1/telemetry/traces/search",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Analytics.SearchTelemetryTraces(context.Background(), TelemetryTraceFilter{})
			return err
		},
	},
	{
		id:   "analytics-api POST /api/v1/telemetry/logs/search",
		path: "/api/v1/telemetry/logs/search",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Analytics.SearchTelemetryLogs(context.Background(), TelemetryLogFilter{})
			return err
		},
	},
	{
		id:   "analytics-api POST /api/v1/telemetry/logs/context",
		path: "/api/v1/telemetry/logs/context",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Analytics.TelemetryLogContext(context.Background(), TelemetryLogContextRequest{})
			return err
		},
	},
	{
		id:   "analytics-api POST /api/v1/telemetry/incidents",
		path: "/api/v1/telemetry/incidents",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Analytics.TelemetryIncidentContext(context.Background(), TelemetryIncidentRequest{})
			return err
		},
	},
}
