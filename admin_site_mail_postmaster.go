package custd

import (
	"context"
	"net/http"
	"time"
)

// AdminSitePostmasterStatus describes a daily Google Postmaster reading or overall summary status.
type AdminSitePostmasterStatus string

// The values of AdminSitePostmasterSummary.Status and AdminSitePostmasterDay.Status.
const (
	AdminSitePostmasterStatusOK          AdminSitePostmasterStatus = "ok"
	AdminSitePostmasterStatusNoData      AdminSitePostmasterStatus = "no_data"
	AdminSitePostmasterStatusStale       AdminSitePostmasterStatus = "stale"
	AdminSitePostmasterStatusNotEnrolled AdminSitePostmasterStatus = "not_enrolled"
)

// AdminSitePostmasterReadingRequest records one daily Google Postmaster Tools spam-rate reading.
type AdminSitePostmasterReadingRequest struct {
	MetricDate string                    `json:"metricDate"`
	Status     AdminSitePostmasterStatus `json:"status"`
	SpamRate   *float64                  `json:"spamRate,omitempty"`
	PolledAt   time.Time                 `json:"polledAt"`
}

// AdminSitePostmasterDay is one UTC day's Google Postmaster Tools reading.
type AdminSitePostmasterDay struct {
	Date     string                    `json:"date"`
	Status   AdminSitePostmasterStatus `json:"status"`
	SpamRate *float64                  `json:"spamRate,omitempty"`
	PolledAt time.Time                 `json:"polledAt"`
}

// AdminSitePostmasterSummary is the kept Google Postmaster Tools summary for a domain.
type AdminSitePostmasterSummary struct {
	DomainUUID       string                    `json:"domainUuid"`
	Status           AdminSitePostmasterStatus `json:"status"`
	Stale            bool                      `json:"stale"`
	LastPolledAt     *time.Time                `json:"lastPolledAt,omitempty"`
	LatestMetricDate string                    `json:"latestMetricDate,omitempty"`
	LatestSpamRate   *float64                  `json:"latestSpamRate,omitempty"`
	Days             []AdminSitePostmasterDay  `json:"days"`
}

// MailPostmaster returns the Google Postmaster Tools spam-rate summary and freshness for a domain.
func (c *SiteDomainAdminClient) MailPostmaster(ctx context.Context, domainUUID string) (*AdminSitePostmasterSummary, error) {
	var summary AdminSitePostmasterSummary
	err := c.request(ctx, http.MethodGet, siteDomainPath(domainUUID)+"/mail-postmaster", nil, &summary)
	return &summary, err
}

// AddMailPostmasterReading records one daily Google Postmaster Tools spam-rate reading for a domain.
func (c *SiteDomainAdminClient) AddMailPostmasterReading(
	ctx context.Context, domainUUID string, request AdminSitePostmasterReadingRequest,
) (*AdminSitePostmasterSummary, error) {
	var summary AdminSitePostmasterSummary
	err := c.request(ctx, http.MethodPost, siteDomainPath(domainUUID)+"/mail-postmaster", request, &summary)
	return &summary, err
}
