package custd

import (
	"context"
	"time"
)

var (
	dashboardsTimeStart      = time.Date(2026, 11, 20, 6, 0, 0, 0, time.UTC)
	dashboardsTimeEnd        = time.Date(2026, 11, 21, 6, 0, 0, 0, time.UTC)
	dashboardsRefreshSeconds = int64(30)
	dashboardsAllowRange     = true
	dashboardsPanelInput     = DashboardPanelInput{
		Title:       "Request rate",
		PanelKind:   DashboardPanelKindTimeseries,
		QuerySource: DashboardQuerySourceMetric,
		QueryConfig: DashboardPanelQueryConfig{
			Metric:      "http.server.requests",
			Aggregate:   "rate",
			ServiceName: "api",
			Filters:     []DashboardLabelMatch{{Label: "http.route", Prefixes: []string{"/api/"}}},
		},
		DisplayConfig: DashboardPanelDisplayConfig{Unit: "req/s"},
	}
	dashboardsVariable = DashboardVariable{
		Name:    "service",
		Label:   "Service",
		Default: "api",
		Options: []string{"api", "worker"},
	}
	dashboardsCreateReq = CreateDashboardRequest{
		Title:          "API Overview",
		Slug:           "api-overview",
		Description:    "Core request latency and error rate",
		Folder:         "ops",
		DefaultRange:   "6h",
		RefreshSeconds: &dashboardsRefreshSeconds,
		Tags:           []string{"prod"},
		Visibility:     DashboardVisibilityCompany,
		Variables:      []DashboardVariable{dashboardsVariable},
		Panels:         []DashboardPanelInput{dashboardsPanelInput},
	}
	dashboardsPanelQueryReq = DashboardPanelQueryRequest{
		From:      &dashboardsTimeStart,
		To:        &dashboardsTimeEnd,
		Range:     "6h",
		Variables: map[string]string{"service": "api"},
	}
)

// dashboardsSurfaceRows are the operational dashboard and read-only share operations.
var dashboardsSurfaceRows = []surfaceRow{
	{
		id:   "dashboards-api GET /api/v1/dashboards",
		path: "/api/v1/dashboards",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Dashboards.ListDashboards(context.Background(), ListDashboardsOptions{
				Folder:          "ops",
				Tag:             "prod",
				Search:          "overview",
				IncludeBuiltins: true,
			})
			return err
		},
	},
	{
		id:   "dashboards-api POST /api/v1/dashboards",
		path: "/api/v1/dashboards",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Dashboards.CreateDashboard(context.Background(), dashboardsCreateReq)
			return err
		},
	},
	{
		id:   "dashboards-api POST /api/v1/dashboards/query-preview",
		path: "/api/v1/dashboards/query-preview",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Dashboards.PreviewDashboardQuery(context.Background(), DashboardQueryPreviewRequest{
				PanelKind:   DashboardPanelKindTimeseries,
				QuerySource: DashboardQuerySourceMetric,
				QueryConfig: dashboardsPanelInput.QueryConfig,
				From:        &dashboardsTimeStart,
				To:          &dashboardsTimeEnd,
				Range:       "6h",
				Variables:   map[string]string{"service": "api"},
			})
			return err
		},
	},
	{
		id:   "dashboards-api GET /api/v1/dashboards/{uuid}",
		path: "/api/v1/dashboards/dash-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Dashboards.GetDashboard(context.Background(), "dash-1")
			return err
		},
	},
	{
		id:   "dashboards-api PATCH /api/v1/dashboards/{uuid}",
		path: "/api/v1/dashboards/dash-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Dashboards.UpdateDashboard(context.Background(), "dash-1", UpdateDashboardRequest{
				Version:        1,
				Title:          "API Overview v2",
				Slug:           "api-overview",
				Description:    "Updated",
				Folder:         "ops",
				DefaultRange:   "12h",
				RefreshSeconds: &dashboardsRefreshSeconds,
				Tags:           []string{"prod"},
				Visibility:     DashboardVisibilityCompany,
				Variables:      []DashboardVariable{dashboardsVariable},
				Panels:         []DashboardPanelInput{dashboardsPanelInput},
			})
			return err
		},
	},
	{
		id:   "dashboards-api DELETE /api/v1/dashboards/{uuid}",
		path: "/api/v1/dashboards/dash-1",
		call: func(e *surfaceEnv) error {
			return e.client.Dashboards.DeleteDashboard(context.Background(), "dash-1")
		},
	},
	{
		id:   "dashboards-api POST /api/v1/dashboards/{uuid}/clone",
		path: "/api/v1/dashboards/dash-1/clone",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Dashboards.CloneDashboard(context.Background(), "dash-1", CloneDashboardRequest{
				Title:      "API Overview Copy",
				Slug:       "api-overview-copy",
				Folder:     "ops",
				Visibility: DashboardVisibilityPrivate,
			})
			return err
		},
	},
	{
		id:   "dashboards-api POST /api/v1/dashboards/{uuid}/panels/{panelUuid}/query",
		path: "/api/v1/dashboards/dash-1/panels/panel-1/query",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Dashboards.QueryDashboardPanel(context.Background(), "dash-1", "panel-1", dashboardsPanelQueryReq)
			return err
		},
	},
	{
		id:   "dashboards-api GET /api/v1/dashboards/{uuid}/shares",
		path: "/api/v1/dashboards/dash-1/shares",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Dashboards.ListDashboardShares(context.Background(), "dash-1")
			return err
		},
	},
	{
		id:   "dashboards-api POST /api/v1/dashboards/{uuid}/shares",
		path: "/api/v1/dashboards/dash-1/shares",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Dashboards.CreateDashboardShare(context.Background(), "dash-1", CreateDashboardShareRequest{
				Label:            "Client status view",
				AllowRangeChange: &dashboardsAllowRange,
				ExpiresAt:        &dashboardsTimeEnd,
				LockedRange:      "24h",
				LockedVariables:  map[string]string{"service": "api"},
			})
			return err
		},
	},
	{
		id:   "dashboards-api DELETE /api/v1/dashboards/{uuid}/shares/{shareUuid}",
		path: "/api/v1/dashboards/dash-1/shares/share-1",
		call: func(e *surfaceEnv) error {
			return e.client.Dashboards.RevokeDashboardShare(context.Background(), "dash-1", "share-1")
		},
	},
	{
		id:   "dashboards-api GET /api/v1/shared-dashboards/current",
		path: "/api/v1/shared-dashboards/current",
		call: func(e *surfaceEnv) error {
			_, err := e.client.GetSharedDashboard(context.Background(), "share-token-1")
			return err
		},
	},
	{
		id:   "dashboards-api POST /api/v1/shared-dashboards/current/panels/{panelUuid}/query",
		path: "/api/v1/shared-dashboards/current/panels/panel-1/query",
		call: func(e *surfaceEnv) error {
			_, err := e.client.QuerySharedDashboardPanel(context.Background(), "share-token-1", "panel-1", dashboardsPanelQueryReq)
			return err
		},
	},
}
