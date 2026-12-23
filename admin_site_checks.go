package custd

import (
	"context"
)

// SiteUptimeCheckInactiveCode identifies a request refused because public checks are inactive.
const SiteUptimeCheckInactiveCode = "site_uptime_check_inactive"

// SiteUptimeCheckMaintenanceCode identifies a request refused during active maintenance.
const SiteUptimeCheckMaintenanceCode = "site_uptime_check_maintenance"

// SetCheckMode chooses how a domain is checked and returns the domain. It works
// before verification too, so a consumer can pause a domain before its first check.
func (c *SiteDomainAdminClient) SetCheckMode(
	ctx context.Context, domainUUID string, mode AdminSiteCheckMode,
) (*AdminSiteDomain, error) {
	return c.SetCheckSettings(ctx, domainUUID, AdminSiteCheckSettings{Mode: mode})
}
