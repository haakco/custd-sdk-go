package custd

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

const campaignNewslettersPath = "/campaign-email/newsletters/"

// CampaignNewsletterRequest sends one published email to a list or a saved segment. Set one of
// AudienceListID and AudienceSegmentID.
type CampaignNewsletterRequest struct {
	// ID is your UUID for the newsletter. Sending the same request again does nothing.
	ID string `json:"id"`
	// ScheduledAt is up to seven days ahead. A past time sends now.
	ScheduledAt       time.Time             `json:"scheduledAt"`
	Campaign          CampaignTestSelection `json:"campaign"`
	AudienceListID    string                `json:"audienceListId,omitempty"`
	AudienceSegmentID string                `json:"audienceSegmentId,omitempty"`
}

// CampaignNewsletter is one newsletter and how its emails are doing.
type CampaignNewsletter struct {
	ID          string    `json:"id"`
	ScheduledAt time.Time `json:"scheduledAt"`
	Revision    string    `json:"revision"`
	Recipients  int       `json:"recipients"`
	// Excluded counts contacts left out because they may not be emailed.
	Excluded    int        `json:"excluded"`
	CancelledAt *time.Time `json:"cancelledAt,omitempty"`
	Pending     int        `json:"pending"`
	Processing  int        `json:"processing"`
	Sent        int        `json:"sent"`
	Failed      int        `json:"failed"`
	Cancelled   int        `json:"cancelled"`
}

type CampaignNewsletterList struct {
	Newsletters []CampaignNewsletter `json:"newsletters"`
}

// ListNewsletters lists the named company's latest newsletters, newest first.
func (c *CampaignEmailAdminClient) ListNewsletters(ctx context.Context, companySlug string) (*CampaignNewsletterList, error) {
	var out CampaignNewsletterList
	path := campaignNewslettersPath + url.PathEscape(companySlug)
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}

// ScheduleNewsletter sends a newsletter to the confirmed subscribers of a list or segment.
func (c *CampaignEmailAdminClient) ScheduleNewsletter(
	ctx context.Context, companySlug string, newsletter CampaignNewsletterRequest,
) (*CampaignNewsletter, error) {
	var out CampaignNewsletter
	path := campaignNewslettersPath + url.PathEscape(companySlug)
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, path, newsletter, &out)
	return &out, err
}

// CancelNewsletter stops the emails that have not been handed over yet.
func (c *CampaignEmailAdminClient) CancelNewsletter(
	ctx context.Context, companySlug, newsletterID string,
) (*CampaignNewsletter, error) {
	var out CampaignNewsletter
	path := campaignNewslettersPath + url.PathEscape(companySlug) + "/" + url.PathEscape(newsletterID) + "/cancel"
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, path, nil, &out)
	return &out, err
}
