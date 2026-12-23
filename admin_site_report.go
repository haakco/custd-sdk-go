package custd

import (
	"context"
)

// GetReport returns the domain's complete client report.
func (c *SiteDomainAdminClient) GetReport(ctx context.Context, domainUUID string) (*AdminSiteReport, error) {
	return c.GetReportWithOptions(ctx, domainUUID, AdminSiteReportOptions{})
}

// GetLighthouseHistory returns the home page's scheduled desktop and mobile lab runs over days
// days (1..30); 0 uses the server's seven days.
func (c *SiteDomainAdminClient) GetLighthouseHistory(
	ctx context.Context, domainUUID string, days int64,
) (*AdminSiteLighthouseHistory, error) {
	return c.GetLighthousePageHistory(ctx, domainUUID, days, "")
}
