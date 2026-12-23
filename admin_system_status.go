package custd

import "context"

// Health is the process liveness answer.
type Health struct {
	Status string `json:"status"`
}

// The Site Insights scheduler tasks, in the order ListSiteInsightsTasks shows them. Page rechecks
// run inside site-audits; URL inspections, IndexNow, rankings and Bing links inside
// site-search-imports.
const (
	SiteInsightsTaskChecks        = "site-checks"
	SiteInsightsTaskAudits        = "site-audits"
	SiteInsightsTaskSearchImports = "site-search-imports"
	SiteInsightsTaskWebData       = "site-web-data"
	SiteInsightsTaskWebGraph      = "site-web-graph"
	SiteInsightsTaskAccessLogs    = "site-access-logs"
	SiteInsightsTaskSearchPool    = "site-search-pool"
)

// RunScheduledTask triggers a run now. The server decides whether the task's
// overlap and force policy permits it.
func (c *SystemAdminClient) RunScheduledTask(
	ctx context.Context, taskName string,
) (*ScheduledTaskRunResponse, ResponseMetadata, error) {
	return c.RunScheduledTaskWithOptions(ctx, taskName, ScheduledTaskRunRequest{})
}
