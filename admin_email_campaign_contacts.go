package custd

import (
	"context"
	"net/http"
	"net/url"
)

const campaignContactsPath = "/campaign-email/contacts/"

type CampaignContactFieldType string

const (
	CampaignContactText    CampaignContactFieldType = "text"
	CampaignContactInteger CampaignContactFieldType = "integer"
	CampaignContactBoolean CampaignContactFieldType = "boolean"
	CampaignContactDate    CampaignContactFieldType = "date"
)

type CampaignContactField struct {
	Key   string                   `json:"key"`
	Label string                   `json:"label"`
	Type  CampaignContactFieldType `json:"type"`
}

type CampaignContactFieldList struct {
	Fields []CampaignContactField `json:"fields"`
}

// CampaignContactValue carries exactly one value matching its field's type.
type CampaignContactValue struct {
	Key     string  `json:"key"`
	Text    *string `json:"text,omitempty"`
	Integer *int64  `json:"integer,omitempty"`
	Boolean *bool   `json:"boolean,omitempty"`
	Date    *string `json:"date,omitempty"`
}

type CampaignContactProfileUpdate struct {
	Email  string                 `json:"email"`
	Values []CampaignContactValue `json:"values"`
}

type CampaignContactProfile struct {
	UUID  string `json:"uuid"`
	Email string `json:"email"`
}

type CampaignContactProfileDetail struct {
	CampaignContactProfile
	Values []CampaignContactValue `json:"values"`
}

type CampaignAudienceSegmentDraft struct {
	Name           string                 `json:"name"`
	AudienceListID string                 `json:"audienceListId"`
	Predicates     []CampaignContactValue `json:"predicates"`
}

type CampaignAudienceSegment struct {
	UUID string `json:"uuid"`
	CampaignAudienceSegmentDraft
}

type CampaignAudienceSegmentList struct {
	Segments []CampaignAudienceSegment `json:"segments"`
}

// ListAudienceSegments lists saved audience segments for the named company.
func (c *CampaignEmailAdminClient) ListAudienceSegments(
	ctx context.Context, companySlug string,
) (*CampaignAudienceSegmentList, error) {
	var out CampaignAudienceSegmentList
	path := campaignContactsPath + url.PathEscape(companySlug) + "/segments"
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}

// CreateAudienceSegment saves typed contact predicates for the named company.
func (c *CampaignEmailAdminClient) CreateAudienceSegment(
	ctx context.Context, companySlug string, segment CampaignAudienceSegmentDraft,
) (*CampaignAudienceSegment, error) {
	var out CampaignAudienceSegment
	path := campaignContactsPath + url.PathEscape(companySlug) + "/segments"
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, path, segment, &out)
	return &out, err
}

// ListContactFields lists the named company's campaign contact field definitions.
func (c *CampaignEmailAdminClient) ListContactFields(ctx context.Context, companySlug string) (*CampaignContactFieldList, error) {
	var out CampaignContactFieldList
	path := campaignContactsPath + url.PathEscape(companySlug) + "/fields"
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}

// CreateContactField defines a field for the named company's campaign contacts.
func (c *CampaignEmailAdminClient) CreateContactField(
	ctx context.Context, companySlug string, field CampaignContactField,
) (*CampaignContactField, error) {
	var out CampaignContactField
	path := campaignContactsPath + url.PathEscape(companySlug) + "/fields"
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, path, field, &out)
	return &out, err
}

// UpsertContactProfile updates supplied fields without changing campaign email consent.
func (c *CampaignEmailAdminClient) UpsertContactProfile(
	ctx context.Context, companySlug string, profile CampaignContactProfileUpdate,
) (*CampaignContactProfile, error) {
	var out CampaignContactProfile
	path := campaignContactsPath + url.PathEscape(companySlug)
	err := c.admin.requestNonAdmin(ctx, http.MethodPut, path, profile, &out)
	return &out, err
}

// GetContactProfile reads the named company's contact profile and its typed values.
func (c *CampaignEmailAdminClient) GetContactProfile(
	ctx context.Context, companySlug, profileID string,
) (*CampaignContactProfileDetail, error) {
	var out CampaignContactProfileDetail
	path := campaignContactsPath + url.PathEscape(companySlug) + "/profiles/" + url.PathEscape(profileID)
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}
