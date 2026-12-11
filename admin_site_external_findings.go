package custd

import (
	"context"
	"net/http"
	"time"
)

// AdminSiteExternalFindingInput is one open finding an integration reports on
// a page of the domain. Rule is namespaced "external.<reporter>."; URL is on
// the domain's own host; Source is an HTTPS page explaining why it matters.
type AdminSiteExternalFindingInput struct {
	Rule     string                   `json:"rule"`
	URL      string                   `json:"url"`
	Severity AdminSiteFindingSeverity `json:"severity"`
	Title    string                   `json:"title"`
	Evidence string                   `json:"evidence"`
	Fix      string                   `json:"fix"`
	Source   string                   `json:"source"`
}

// AdminSiteExternalFindingsSyncRequest is a reporter's complete set of open
// findings for one domain; an empty list clears them. At most 100 findings.
type AdminSiteExternalFindingsSyncRequest struct {
	Reporter string                          `json:"reporter"`
	Findings []AdminSiteExternalFindingInput `json:"findings"`
}

// AdminSiteExternalFindingsSyncResponse counts what the sync changed.
type AdminSiteExternalFindingsSyncResponse struct {
	Reporter    string    `json:"reporter"`
	ActiveCount int64     `json:"activeCount"`
	OpenedCount int64     `json:"openedCount"`
	FixedCount  int64     `json:"fixedCount"`
	SyncedAt    time.Time `json:"syncedAt"`
}

// SyncExternalFindings replaces the reporter's open findings for the domain:
// findings no longer sent are marked fixed.
func (c *SiteDomainAdminClient) SyncExternalFindings(
	ctx context.Context, domainUUID string, request AdminSiteExternalFindingsSyncRequest,
) (*AdminSiteExternalFindingsSyncResponse, error) {
	var result AdminSiteExternalFindingsSyncResponse
	err := c.request(ctx, http.MethodPut, siteDomainPath(domainUUID)+"/external-findings", request, &result)
	return &result, err
}
