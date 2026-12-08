package custd

import (
	"context"
	"net/http"
	"time"
)

// AdminDMARCDisposition is what a receiver did with messages.
type AdminDMARCDisposition string

// The values of AdminDMARCSource.Disposition.
const (
	AdminDMARCNone       AdminDMARCDisposition = "none"
	AdminDMARCQuarantine AdminDMARCDisposition = "quarantine"
	AdminDMARCReject     AdminDMARCDisposition = "reject"
)

// AdminDMARCSource is one server a receiver saw sending as the domain. Address is its IP address.
type AdminDMARCSource struct {
	Address     string                `json:"address"`
	Messages    int64                 `json:"messages"`
	Disposition AdminDMARCDisposition `json:"disposition"`
	DKIMAligned bool                  `json:"dkimAligned"`
	SPFAligned  bool                  `json:"spfAligned"`
}

// AdminSiteDMARCReportRequest is one aggregate report a receiver sent. ReportKey identifies it, and
// PolicyDomain must be the domain it is added to.
type AdminSiteDMARCReportRequest struct {
	ReportKey    string             `json:"reportKey"`
	PolicyDomain string             `json:"policyDomain"`
	Reporter     string             `json:"reporter"`
	PeriodStart  time.Time          `json:"periodStart"`
	PeriodEnd    time.Time          `json:"periodEnd"`
	Sources      []AdminDMARCSource `json:"sources"`
}

// AdminDMARCTotals counts messages. One passed when DKIM or SPF aligned.
type AdminDMARCTotals struct {
	Messages    int64 `json:"messages"`
	Passed      int64 `json:"passed"`
	Quarantined int64 `json:"quarantined"`
	Rejected    int64 `json:"rejected"`
}

// AdminDMARCDay is the reports for one UTC day, as YYYY-MM-DD.
type AdminDMARCDay struct {
	Date    string `json:"date"`
	Reports int64  `json:"reports"`
	AdminDMARCTotals
}

// AdminDMARCSourceTotals is one sending address across the kept reports.
type AdminDMARCSourceTotals struct {
	Address string `json:"address"`
	AdminDMARCTotals
}

// AdminSiteDMARCReports is what receivers reported about mail sent as a domain. LastReceivedAt is nil
// before the first report. A day without a report is absent from Days: no data is not a pass.
type AdminSiteDMARCReports struct {
	DomainUUID     string                   `json:"domainUuid"`
	LastReceivedAt *time.Time               `json:"lastReceivedAt,omitempty"`
	Days           []AdminDMARCDay          `json:"days"`
	Sources        []AdminDMARCSourceTotals `json:"sources"`
}

// DMARCReports returns what receivers reported about mail sent as the domain.
func (c *SiteDomainAdminClient) DMARCReports(ctx context.Context, domainUUID string) (*AdminSiteDMARCReports, error) {
	var reports AdminSiteDMARCReports
	err := c.request(ctx, http.MethodGet, siteDomainPath(domainUUID)+"/dmarc-reports", nil, &reports)
	return &reports, err
}

// AddDMARCReport keeps one report. The same one again changes nothing; a different one under its key
// is refused (409).
func (c *SiteDomainAdminClient) AddDMARCReport(
	ctx context.Context, domainUUID string, request AdminSiteDMARCReportRequest,
) (*AdminSiteDMARCReports, error) {
	request.Sources = nonNilSlice(request.Sources)
	var reports AdminSiteDMARCReports
	err := c.request(ctx, http.MethodPost, siteDomainPath(domainUUID)+"/dmarc-reports", request, &reports)
	return &reports, err
}
