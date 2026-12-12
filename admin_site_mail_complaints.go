package custd

import (
	"context"
	"net/http"
	"time"
)

// AdminMailComplaintProvider names the feedback loop or mailbox provider that sent a complaint.
type AdminMailComplaintProvider string

// The values of AdminSiteMailComplaintRequest.Provider and AdminSiteMailComplaintRecord.Provider.
const (
	AdminMailComplaintProviderYahoo         AdminMailComplaintProvider = "yahoo"
	AdminMailComplaintProviderMicrosoftJMRP AdminMailComplaintProvider = "microsoft_jmrp"
	AdminMailComplaintProviderOther         AdminMailComplaintProvider = "other"
)

// AdminSiteMailComplaintRequest records one summary mail complaint report for a domain.
// Raw messages, subjects, bodies, and recipient addresses are never accepted or kept.
type AdminSiteMailComplaintRequest struct {
	ReportKey       string                     `json:"reportKey"`
	Provider        AdminMailComplaintProvider `json:"provider"`
	Incidents       int                        `json:"incidents"`
	ReportedDomains []string                   `json:"reportedDomains,omitempty"`
	ReportedAt      *time.Time                 `json:"reportedAt,omitempty"`
}

// AdminSiteMailComplaintDay is the mail complaint totals for one UTC day, as YYYY-MM-DD.
type AdminSiteMailComplaintDay struct {
	Date      string `json:"date"`
	Reports   int    `json:"reports"`
	Incidents int64  `json:"incidents"`
}

// AdminSiteMailComplaintRecord is one kept mail complaint summary record.
type AdminSiteMailComplaintRecord struct {
	ReportKey       string                     `json:"reportKey"`
	Provider        AdminMailComplaintProvider `json:"provider"`
	Incidents       int                        `json:"incidents"`
	ReportedDomains []string                   `json:"reportedDomains"`
	ReportedAt      *time.Time                 `json:"reportedAt,omitempty"`
	ReceivedAt      time.Time                  `json:"receivedAt"`
}

// AdminSiteMailComplaints is the kept mail complaint summary for a domain over the last 90 days.
type AdminSiteMailComplaints struct {
	DomainUUID     string                         `json:"domainUuid"`
	LastReceivedAt *time.Time                     `json:"lastReceivedAt,omitempty"`
	TotalIncidents int64                          `json:"totalIncidents"`
	Days           []AdminSiteMailComplaintDay    `json:"days"`
	Recent         []AdminSiteMailComplaintRecord `json:"recent"`
}

// MailComplaints returns mail complaint summaries kept for a domain over the last 90 days.
func (c *SiteDomainAdminClient) MailComplaints(ctx context.Context, domainUUID string) (*AdminSiteMailComplaints, error) {
	var complaints AdminSiteMailComplaints
	err := c.request(ctx, http.MethodGet, siteDomainPath(domainUUID)+"/mail-complaints", nil, &complaints)
	return &complaints, err
}

// AddMailComplaint keeps one mail complaint summary report. The same one again changes nothing;
// a different one under its key is refused (409).
func (c *SiteDomainAdminClient) AddMailComplaint(
	ctx context.Context, domainUUID string, request AdminSiteMailComplaintRequest,
) (*AdminSiteMailComplaints, error) {
	var complaints AdminSiteMailComplaints
	err := c.request(ctx, http.MethodPost, siteDomainPath(domainUUID)+"/mail-complaints", request, &complaints)
	return &complaints, err
}
