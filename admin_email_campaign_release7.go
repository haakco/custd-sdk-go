package custd

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

const (
	campaignLeadScoreRulesPath  = "/campaign-email/lead-scoring/rules/"
	campaignLeadScoreScoresPath = "/campaign-email/lead-scoring/scores/"
	campaignCRMConnectorsPath   = "/campaign-email/crm-connectors/"
)

// CampaignLeadScoreTriggerKind selects whether a lead scoring rule fires on a contact event or a profile field value.
type CampaignLeadScoreTriggerKind string

const (
	CampaignLeadScoreTriggerEvent CampaignLeadScoreTriggerKind = "event"
	CampaignLeadScoreTriggerField CampaignLeadScoreTriggerKind = "field"
)

// CampaignLeadScoreRule is one tenant-configured rule that awards or deducts lead score points.
type CampaignLeadScoreRule struct {
	UUID          string                       `json:"uuid"`
	Name          string                       `json:"name"`
	Enabled       bool                         `json:"enabled"`
	TriggerKind   CampaignLeadScoreTriggerKind `json:"triggerKind"`
	EventName     string                       `json:"eventName,omitempty"`
	FieldKey      string                       `json:"fieldKey,omitempty"`
	FieldType     CampaignContactFieldType     `json:"fieldType,omitempty"`
	TextValue     *string                      `json:"textValue,omitempty"`
	IntegerValue  *int64                       `json:"integerValue,omitempty"`
	BooleanValue  *bool                        `json:"booleanValue,omitempty"`
	DateValue     *string                      `json:"dateValue,omitempty"`
	Points        int                          `json:"points"`
	MaxPerContact *int                         `json:"maxPerContact,omitempty"`
	CreatedAt     time.Time                    `json:"createdAt"`
	UpdatedAt     time.Time                    `json:"updatedAt"`
}

// CampaignLeadScoreRuleRequest creates or updates a tenant lead scoring rule.
type CampaignLeadScoreRuleRequest struct {
	Name          string                       `json:"name"`
	Enabled       *bool                        `json:"enabled,omitempty"`
	TriggerKind   CampaignLeadScoreTriggerKind `json:"triggerKind"`
	EventName     string                       `json:"eventName,omitempty"`
	FieldKey      string                       `json:"fieldKey,omitempty"`
	FieldType     CampaignContactFieldType     `json:"fieldType,omitempty"`
	TextValue     *string                      `json:"textValue,omitempty"`
	IntegerValue  *int64                       `json:"integerValue,omitempty"`
	BooleanValue  *bool                        `json:"booleanValue,omitempty"`
	DateValue     *string                      `json:"dateValue,omitempty"`
	Points        int                          `json:"points"`
	MaxPerContact *int                         `json:"maxPerContact,omitempty"`
}

// CampaignLeadScoreRuleList wraps a company's configured lead scoring rules.
type CampaignLeadScoreRuleList struct {
	Rules []CampaignLeadScoreRule `json:"rules"`
}

// CampaignContactLeadScore holds the current materialized lead score for one contact email.
type CampaignContactLeadScore struct {
	Email     string    `json:"email"`
	Score     int       `json:"score"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// CampaignContactLeadScoreList wraps materialized lead scores for a company.
type CampaignContactLeadScoreList struct {
	Scores []CampaignContactLeadScore `json:"scores"`
}

// CampaignLeadScoresFilter filters listed lead scores by contact email and/or page limit.
type CampaignLeadScoresFilter struct {
	Email string
	Limit int
}

// CampaignCRMSyncDeliveryState is the closed lifecycle state of one CRM sync delivery.
type CampaignCRMSyncDeliveryState string

const (
	CampaignCRMSyncDeliveryPending CampaignCRMSyncDeliveryState = "pending"
	CampaignCRMSyncDeliverySent    CampaignCRMSyncDeliveryState = "sent"
	CampaignCRMSyncDeliveryFailed  CampaignCRMSyncDeliveryState = "failed"
	CampaignCRMSyncDeliveryRevoked CampaignCRMSyncDeliveryState = "revoked"
)

// CampaignCRMConnector is one tenant-configured, revocable generic CRM sync connector.
type CampaignCRMConnector struct {
	UUID           string            `json:"uuid"`
	Name           string            `json:"name"`
	EndpointURL    string            `json:"endpointUrl"`
	AuthHeaderName string            `json:"authHeaderName"`
	HasCredential  bool              `json:"hasCredential"`
	FieldMapping   map[string]string `json:"fieldMapping"`
	Enabled        bool              `json:"enabled"`
	RevokedAt      *time.Time        `json:"revokedAt,omitempty"`
	CreatedAt      time.Time         `json:"createdAt"`
	UpdatedAt      time.Time         `json:"updatedAt"`
}

// CampaignCRMConnectorList lists CRM connectors configured for a company.
type CampaignCRMConnectorList struct {
	Connectors []CampaignCRMConnector `json:"connectors"`
}

// CampaignCRMConnectorRequest creates or updates a CRM sync connector.
type CampaignCRMConnectorRequest struct {
	Name            string            `json:"name"`
	EndpointURL     string            `json:"endpointUrl"`
	AuthHeaderName  string            `json:"authHeaderName,omitempty"`
	Credential      string            `json:"credential,omitempty"`
	ClearCredential bool              `json:"clearCredential,omitempty"`
	FieldMapping    map[string]string `json:"fieldMapping,omitempty"`
	Enabled         *bool             `json:"enabled,omitempty"`
}

// CampaignCRMSyncRequest queues one idempotent contact sync to a CRM connector.
type CampaignCRMSyncRequest struct {
	Email          string `json:"email"`
	IdempotencyKey string `json:"idempotencyKey,omitempty"`
}

// CampaignCRMSyncDelivery describes one persisted CRM sync delivery attempt record.
type CampaignCRMSyncDelivery struct {
	UUID           string                       `json:"uuid"`
	ConnectorID    string                       `json:"connectorId"`
	IdempotencyKey string                       `json:"idempotencyKey"`
	Email          string                       `json:"email"`
	JourneyID      string                       `json:"journeyId,omitempty"`
	StepID         string                       `json:"stepId,omitempty"`
	PayloadHash    string                       `json:"payloadHash"`
	State          CampaignCRMSyncDeliveryState `json:"state"`
	AttemptCount   int                          `json:"attemptCount"`
	LastStatus     *int                         `json:"lastStatus,omitempty"`
	LastErrorClass string                       `json:"lastErrorClass,omitempty"`
	CreatedAt      time.Time                    `json:"createdAt"`
	UpdatedAt      time.Time                    `json:"updatedAt"`
}

// CampaignCRMSyncDeliveryList wraps CRM sync deliveries for one connector.
type CampaignCRMSyncDeliveryList struct {
	Deliveries []CampaignCRMSyncDelivery `json:"deliveries"`
}

// ListLeadScoreRules lists the named company's configured lead scoring rules.
func (c *CampaignEmailAdminClient) ListLeadScoreRules(
	ctx context.Context, companySlug string,
) (*CampaignLeadScoreRuleList, error) {
	var out CampaignLeadScoreRuleList
	path := campaignLeadScoreRulesPath + url.PathEscape(companySlug)
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}

// CreateLeadScoreRule creates a lead scoring rule for the named company.
func (c *CampaignEmailAdminClient) CreateLeadScoreRule(
	ctx context.Context, companySlug string, req CampaignLeadScoreRuleRequest,
) (*CampaignLeadScoreRule, error) {
	var out CampaignLeadScoreRule
	path := campaignLeadScoreRulesPath + url.PathEscape(companySlug)
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, path, req, &out)
	return &out, err
}

// UpdateLeadScoreRule updates an existing lead scoring rule for the named company.
func (c *CampaignEmailAdminClient) UpdateLeadScoreRule(
	ctx context.Context, companySlug, ruleID string, req CampaignLeadScoreRuleRequest,
) (*CampaignLeadScoreRule, error) {
	var out CampaignLeadScoreRule
	path := campaignLeadScoreRulesPath + url.PathEscape(companySlug) + "/" + url.PathEscape(ruleID)
	err := c.admin.requestNonAdmin(ctx, http.MethodPut, path, req, &out)
	return &out, err
}

// DeleteLeadScoreRule removes a lead scoring rule for the named company.
func (c *CampaignEmailAdminClient) DeleteLeadScoreRule(
	ctx context.Context, companySlug, ruleID string,
) error {
	path := campaignLeadScoreRulesPath + url.PathEscape(companySlug) + "/" + url.PathEscape(ruleID)
	return c.admin.requestNonAdmin(ctx, http.MethodDelete, path, nil, nil)
}

// ListLeadScores lists materialized contact lead scores for the named company.
func (c *CampaignEmailAdminClient) ListLeadScores(
	ctx context.Context, companySlug string, filter CampaignLeadScoresFilter,
) (*CampaignContactLeadScoreList, error) {
	var out CampaignContactLeadScoreList
	path := siteQueryPath(campaignLeadScoreScoresPath+url.PathEscape(companySlug), url.Values{
		"email": {filter.Email},
		"limit": {sitePositiveInt(filter.Limit)},
	})
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}

// ListCRMConnectors lists CRM sync connectors configured for the named company.
func (c *CampaignEmailAdminClient) ListCRMConnectors(
	ctx context.Context, companySlug string,
) (*CampaignCRMConnectorList, error) {
	var out CampaignCRMConnectorList
	path := campaignCRMConnectorsPath + url.PathEscape(companySlug)
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}

// CreateCRMConnector creates a revocable CRM sync connector for the named company.
func (c *CampaignEmailAdminClient) CreateCRMConnector(
	ctx context.Context, companySlug string, req CampaignCRMConnectorRequest,
) (*CampaignCRMConnector, error) {
	var out CampaignCRMConnector
	path := campaignCRMConnectorsPath + url.PathEscape(companySlug)
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, path, req, &out)
	return &out, err
}

// UpdateCRMConnector updates a CRM sync connector for the named company.
func (c *CampaignEmailAdminClient) UpdateCRMConnector(
	ctx context.Context, companySlug, connectorID string, req CampaignCRMConnectorRequest,
) (*CampaignCRMConnector, error) {
	var out CampaignCRMConnector
	path := campaignCRMConnectorsPath + url.PathEscape(companySlug) + "/" + url.PathEscape(connectorID)
	err := c.admin.requestNonAdmin(ctx, http.MethodPut, path, req, &out)
	return &out, err
}

// RevokeCRMConnector revokes a CRM sync connector and clears its stored credential.
func (c *CampaignEmailAdminClient) RevokeCRMConnector(
	ctx context.Context, companySlug, connectorID string,
) (*CampaignCRMConnector, error) {
	var out CampaignCRMConnector
	path := campaignCRMConnectorsPath + url.PathEscape(companySlug) + "/" + url.PathEscape(connectorID) + "/revoke"
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, path, nil, &out)
	return &out, err
}

// QueueCRMSync queues an idempotent contact sync delivery to a CRM connector.
func (c *CampaignEmailAdminClient) QueueCRMSync(
	ctx context.Context, companySlug, connectorID string, req CampaignCRMSyncRequest,
) (*CampaignCRMSyncDelivery, error) {
	var out CampaignCRMSyncDelivery
	path := campaignCRMConnectorsPath + url.PathEscape(companySlug) + "/" + url.PathEscape(connectorID) + "/sync"
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, path, req, &out)
	return &out, err
}

// ListCRMSyncDeliveries lists persisted CRM sync delivery records for one connector.
func (c *CampaignEmailAdminClient) ListCRMSyncDeliveries(
	ctx context.Context, companySlug, connectorID string, limit int,
) (*CampaignCRMSyncDeliveryList, error) {
	var out CampaignCRMSyncDeliveryList
	path := siteQueryPath(
		campaignCRMConnectorsPath+url.PathEscape(companySlug)+"/"+url.PathEscape(connectorID)+"/deliveries",
		url.Values{"limit": {sitePositiveInt(limit)}},
	)
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}
