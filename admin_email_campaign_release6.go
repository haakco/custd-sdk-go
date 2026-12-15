package custd

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

const (
	campaignAddressChecksPath    = "/campaign-email/address-checks/"
	campaignInboundDomainsPath   = "/campaign-email/inbound-domains/"
	campaignInboundMessagesPath  = "/campaign-email/inbound-messages/"
	campaignTrackingSettingsPath = "/campaign-email/tracking-settings/"
	campaignTrackingMetricsPath  = "/campaign-email/tracking-metrics/"
	campaignArchivesPath         = "/campaign-email/archives/"
)

// CampaignEmailAddressCheckStatus is the explicit verdict of an email address check.
type CampaignEmailAddressCheckStatus string

const (
	CampaignEmailAddressValid   CampaignEmailAddressCheckStatus = "valid"
	CampaignEmailAddressInvalid CampaignEmailAddressCheckStatus = "invalid"
	CampaignEmailAddressUnknown CampaignEmailAddressCheckStatus = "unknown"
)

// CampaignEmailAddressCheckReason explains why an address received its status.
type CampaignEmailAddressCheckReason string

const (
	CampaignAddressCheckReasonMXFound         CampaignEmailAddressCheckReason = "mx_found"
	CampaignAddressCheckReasonARecordFallback CampaignEmailAddressCheckReason = "a_record_fallback"
	CampaignAddressCheckReasonSyntax          CampaignEmailAddressCheckReason = "syntax"
	CampaignAddressCheckReasonReservedDomain  CampaignEmailAddressCheckReason = "reserved_domain"
	CampaignAddressCheckReasonNullMX          CampaignEmailAddressCheckReason = "null_mx"
	CampaignAddressCheckReasonDomainNotFound  CampaignEmailAddressCheckReason = "domain_not_found"
	CampaignAddressCheckReasonNoMailRoute     CampaignEmailAddressCheckReason = "no_mail_route"
	CampaignAddressCheckReasonUnroutableMX    CampaignEmailAddressCheckReason = "unroutable_mx"
	CampaignAddressCheckReasonDNSUnavailable  CampaignEmailAddressCheckReason = "dns_lookup_unavailable"
)

// CampaignEmailAddressCheckRequest submits a bounded batch of raw email addresses for verification.
type CampaignEmailAddressCheckRequest struct {
	Addresses []string `json:"addresses"`
}

// CampaignEmailAddressCheckResult reports the outcome for one checked input address.
type CampaignEmailAddressCheckResult struct {
	Input           string                          `json:"input"`
	NormalizedEmail string                          `json:"normalizedEmail,omitempty"`
	Status          CampaignEmailAddressCheckStatus `json:"status"`
	Reason          CampaignEmailAddressCheckReason `json:"reason"`
	IsRole          bool                            `json:"isRole"`
	CheckedAt       time.Time                       `json:"checkedAt"`
}

// CampaignEmailAddressCheckResponse wraps the ordered per-address check results.
type CampaignEmailAddressCheckResponse struct {
	Results []CampaignEmailAddressCheckResult `json:"results"`
}

// CampaignInboundEmailDomain describes one tenant-registered inbound reply domain. A proven company
// domain verifies it: CompanyDomain names the one that covers it, or the one to prove, and while it
// is unverified ProofRecord is that company domain's one TXT record, which proves it and every name
// under it.
type CampaignInboundEmailDomain struct {
	UUID             string               `json:"uuid"`
	Domain           string               `json:"domain"`
	CompanyDomain    string               `json:"companyDomain,omitempty"`
	ProofRecord      *CompanyDomainRecord `json:"proofRecord,omitempty"`
	VerifiedAt       *time.Time           `json:"verifiedAt,omitempty"`
	EmitContactEvent bool                 `json:"emitContactEvent"`
	DeliverWebhook   bool                 `json:"deliverWebhook"`
	RetentionDays    int                  `json:"retentionDays"`
	RevokedAt        *time.Time           `json:"revokedAt,omitempty"`
	CreatedAt        time.Time            `json:"createdAt"`
	UpdatedAt        time.Time            `json:"updatedAt"`
}

// CampaignInboundEmailDomainList lists inbound reply domains registered for a company.
type CampaignInboundEmailDomainList struct {
	Domains []CampaignInboundEmailDomain `json:"domains"`
}

// CampaignInboundEmailDomainCreateRequest registers an inbound reply domain for a company.
type CampaignInboundEmailDomainCreateRequest struct {
	Domain           string `json:"domain"`
	EmitContactEvent *bool  `json:"emitContactEvent,omitempty"`
	DeliverWebhook   *bool  `json:"deliverWebhook,omitempty"`
	RetentionDays    int    `json:"retentionDays,omitempty"`
}

// CampaignInboundEmailEraseRequest erases stored inbound messages by message UUID or sender email.
type CampaignInboundEmailEraseRequest struct {
	MessageUUID string `json:"messageUuid,omitempty"`
	Email       string `json:"email,omitempty"`
}

// CampaignInboundEmailEraseResponse reports how many stored inbound messages were deleted.
type CampaignInboundEmailEraseResponse struct {
	Deleted int64 `json:"deleted"`
}

// CampaignTrackingSettings holds a company's opt-in email tracking and message archive configuration.
type CampaignTrackingSettings struct {
	TrackingEnabled        bool       `json:"trackingEnabled"`
	OpenTrackingEnabled    bool       `json:"openTrackingEnabled"`
	ClickTrackingEnabled   bool       `json:"clickTrackingEnabled"`
	BrandedBaseURL         string     `json:"brandedBaseUrl"`
	ArchiveEnabled         bool       `json:"archiveEnabled"`
	ArchiveRetentionDays   int        `json:"archiveRetentionDays"`
	OperatorArchiveAllowed bool       `json:"operatorArchiveAllowed"`
	UpdatedAt              *time.Time `json:"updatedAt,omitempty"`
}

// CampaignTrackingSettingsRequest updates a company's email tracking and archive preferences.
type CampaignTrackingSettingsRequest struct {
	TrackingEnabled      bool   `json:"trackingEnabled"`
	OpenTrackingEnabled  bool   `json:"openTrackingEnabled"`
	ClickTrackingEnabled bool   `json:"clickTrackingEnabled"`
	BrandedBaseURL       string `json:"brandedBaseUrl"`
	ArchiveEnabled       bool   `json:"archiveEnabled"`
	ArchiveRetentionDays int    `json:"archiveRetentionDays"`
}

// CampaignTrackingMetricsFilter narrows tracking metrics to one delivery, run, or journey.
type CampaignTrackingMetricsFilter struct {
	DeliveryUUID string
	RunID        string
	JourneyID    string
}

// CampaignTrackingCounts separates human engagement from automated scanner and prefetch activity.
type CampaignTrackingCounts struct {
	HumanOpens      int64 `json:"humanOpens"`
	AutomatedOpens  int64 `json:"automatedOpens"`
	HumanClicks     int64 `json:"humanClicks"`
	AutomatedClicks int64 `json:"automatedClicks"`
}

// CampaignTrackingStepSummary breaks down tracking counts by journey step and email version.
type CampaignTrackingStepSummary struct {
	StepID       string                 `json:"stepId"`
	EmailVersion string                 `json:"emailVersion,omitempty"`
	Counts       CampaignTrackingCounts `json:"counts"`
}

// CampaignTrackingSummary aggregates open and click counts for a company or filtered scope.
type CampaignTrackingSummary struct {
	DeliveryUUID string                        `json:"deliveryUuid,omitempty"`
	RunID        string                        `json:"runId,omitempty"`
	JourneyID    string                        `json:"journeyId,omitempty"`
	Counts       CampaignTrackingCounts        `json:"counts"`
	ByStep       []CampaignTrackingStepSummary `json:"byStep,omitempty"`
}

// CampaignMessageArchiveFilter filters listed archived messages by recipient or delivery UUID.
type CampaignMessageArchiveFilter struct {
	Recipient    string
	DeliveryUUID string
}

// CampaignMessageArchiveItem is the metadata view of one archived email message.
type CampaignMessageArchiveItem struct {
	DeliveryUUID    string    `json:"deliveryUuid"`
	MessageUUID     string    `json:"messageUuid"`
	TemplateID      string    `json:"templateId"`
	RecipientEmail  string    `json:"recipientEmail"`
	FromAddress     string    `json:"fromAddress"`
	Subject         string    `json:"subject"`
	CompressedBytes int       `json:"compressedBytes"`
	SentAt          time.Time `json:"sentAt"`
	ExpiresAt       time.Time `json:"expiresAt"`
}

// CampaignMessageArchiveDetail includes the decrypted HTML and text bodies of an archived email.
type CampaignMessageArchiveDetail struct {
	CampaignMessageArchiveItem
	HTML string `json:"html"`
	Text string `json:"text"`
}

// CampaignMessageArchiveList wraps archived message summaries for a company.
type CampaignMessageArchiveList struct {
	Items []CampaignMessageArchiveItem `json:"items"`
}

// CampaignMessageArchiveEraseRequest deletes archived messages for a recipient and/or delivery.
type CampaignMessageArchiveEraseRequest struct {
	RecipientEmail string `json:"recipientEmail,omitempty"`
	DeliveryUUID   string `json:"deliveryUuid,omitempty"`
}

// CampaignMessageArchiveEraseResponse reports how many archived messages were removed.
type CampaignMessageArchiveEraseResponse struct {
	ErasedCount int64 `json:"erasedCount"`
}

// CheckEmailAddresses validates a bounded batch of email addresses for the named company.
func (c *CampaignEmailAdminClient) CheckEmailAddresses(
	ctx context.Context, companySlug string, req CampaignEmailAddressCheckRequest,
) (*CampaignEmailAddressCheckResponse, error) {
	var out CampaignEmailAddressCheckResponse
	path := campaignAddressChecksPath + url.PathEscape(companySlug)
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, path, req, &out)
	return &out, err
}

// ListInboundEmailDomains lists the named company's registered inbound reply domains.
func (c *CampaignEmailAdminClient) ListInboundEmailDomains(
	ctx context.Context, companySlug string,
) (*CampaignInboundEmailDomainList, error) {
	var out CampaignInboundEmailDomainList
	path := campaignInboundDomainsPath + url.PathEscape(companySlug)
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}

// CreateInboundEmailDomain registers an inbound reply domain for the named company.
func (c *CampaignEmailAdminClient) CreateInboundEmailDomain(
	ctx context.Context, companySlug string, req CampaignInboundEmailDomainCreateRequest,
) (*CampaignInboundEmailDomain, error) {
	var out CampaignInboundEmailDomain
	path := campaignInboundDomainsPath + url.PathEscape(companySlug)
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, path, req, &out)
	return &out, err
}

// VerifyInboundEmailDomain verifies one inbound reply domain once a proven company domain covers it.
// Until then it returns the domain unverified (VerifiedAt nil) with the company domain's ProofRecord
// to publish; it is not an error. A verified domain is never checked again.
func (c *CampaignEmailAdminClient) VerifyInboundEmailDomain(
	ctx context.Context, companySlug, domainID string,
) (*CampaignInboundEmailDomain, error) {
	var out CampaignInboundEmailDomain
	path := campaignInboundDomainsPath + url.PathEscape(companySlug) + "/" + url.PathEscape(domainID) + "/verify"
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, path, nil, &out)
	return &out, err
}

// RevokeInboundEmailDomain revokes an inbound reply domain for the named company.
func (c *CampaignEmailAdminClient) RevokeInboundEmailDomain(
	ctx context.Context, companySlug, domainID string,
) error {
	path := campaignInboundDomainsPath + url.PathEscape(companySlug) + "/" + url.PathEscape(domainID)
	return c.admin.requestNonAdmin(ctx, http.MethodDelete, path, nil, nil)
}

// EraseInboundEmailMessages deletes stored inbound messages by message UUID or sender email.
func (c *CampaignEmailAdminClient) EraseInboundEmailMessages(
	ctx context.Context, companySlug string, req CampaignInboundEmailEraseRequest,
) (*CampaignInboundEmailEraseResponse, error) {
	var out CampaignInboundEmailEraseResponse
	path := campaignInboundMessagesPath + url.PathEscape(companySlug) + "/erase"
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, path, req, &out)
	return &out, err
}

// GetTrackingSettings reads the named company's opt-in tracking and archive settings.
func (c *CampaignEmailAdminClient) GetTrackingSettings(
	ctx context.Context, companySlug string,
) (*CampaignTrackingSettings, error) {
	var out CampaignTrackingSettings
	path := campaignTrackingSettingsPath + url.PathEscape(companySlug)
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}

// UpdateTrackingSettings updates the named company's opt-in tracking and archive settings.
func (c *CampaignEmailAdminClient) UpdateTrackingSettings(
	ctx context.Context, companySlug string, req CampaignTrackingSettingsRequest,
) (*CampaignTrackingSettings, error) {
	var out CampaignTrackingSettings
	path := campaignTrackingSettingsPath + url.PathEscape(companySlug)
	err := c.admin.requestNonAdmin(ctx, http.MethodPut, path, req, &out)
	return &out, err
}

// GetTrackingMetrics reads aggregated open and click metrics for the named company.
func (c *CampaignEmailAdminClient) GetTrackingMetrics(
	ctx context.Context, companySlug string, filter CampaignTrackingMetricsFilter,
) (*CampaignTrackingSummary, error) {
	var out CampaignTrackingSummary
	path := siteQueryPath(campaignTrackingMetricsPath+url.PathEscape(companySlug), url.Values{
		"deliveryUuid": {filter.DeliveryUUID},
		"runId":        {filter.RunID},
		"journeyId":    {filter.JourneyID},
	})
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}

// ListMessageArchives lists archived email metadata for the named company.
func (c *CampaignEmailAdminClient) ListMessageArchives(
	ctx context.Context, companySlug string, filter CampaignMessageArchiveFilter,
) (*CampaignMessageArchiveList, error) {
	var out CampaignMessageArchiveList
	path := siteQueryPath(campaignArchivesPath+url.PathEscape(companySlug), url.Values{
		"recipient":    {filter.Recipient},
		"deliveryUuid": {filter.DeliveryUUID},
	})
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}

// GetMessageArchive reads one archived email including its HTML and text bodies.
func (c *CampaignEmailAdminClient) GetMessageArchive(
	ctx context.Context, companySlug, deliveryUUID string,
) (*CampaignMessageArchiveDetail, error) {
	var out CampaignMessageArchiveDetail
	path := campaignArchivesPath + url.PathEscape(companySlug) + "/" + url.PathEscape(deliveryUUID)
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}

// EraseMessageArchives erases archived messages for a recipient and/or delivery UUID.
func (c *CampaignEmailAdminClient) EraseMessageArchives(
	ctx context.Context, companySlug string, req CampaignMessageArchiveEraseRequest,
) (*CampaignMessageArchiveEraseResponse, error) {
	var out CampaignMessageArchiveEraseResponse
	path := campaignArchivesPath + url.PathEscape(companySlug) + "/erase"
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, path, req, &out)
	return &out, err
}
