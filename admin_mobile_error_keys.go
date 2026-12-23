package custd

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// MobileErrorKey describes a site-scoped mobile error intake key without its plaintext secret.
type MobileErrorKey struct {
	KeyUUID   string     `json:"keyUuid"`
	SiteUUID  string     `json:"siteUuid"`
	Name      string     `json:"name"`
	KeyPrefix string     `json:"keyPrefix"`
	Enabled   bool       `json:"enabled"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	RevokedAt *time.Time `json:"revokedAt,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

// MobileErrorKeyListResponse lists a site's mobile error intake keys and intake toggle state.
type MobileErrorKeyListResponse struct {
	MobileErrorIntakeEnabled bool             `json:"mobileErrorIntakeEnabled"`
	Keys                     []MobileErrorKey `json:"keys"`
}

// CreateMobileErrorKeyRequest creates a named mobile error intake key for a site.
type CreateMobileErrorKeyRequest struct {
	Name string `json:"name,omitempty"`
}

// CreateMobileErrorKeyResponse returns the created key metadata and one-time plaintext secret.
type CreateMobileErrorKeyResponse struct {
	Key       MobileErrorKey `json:"key"`
	MobileKey string         `json:"mobileKey"`
}

// RotateMobileErrorKeyRequest optionally overrides the previous key overlap window in hours
// (0..168; default 24).
type RotateMobileErrorKeyRequest struct {
	OverlapHours *int `json:"overlapHours,omitempty"`
}

// RotateMobileErrorKeyResponse returns the replacement key, its one-time plaintext secret, and
// the expiring previous key.
type RotateMobileErrorKeyResponse struct {
	Key         MobileErrorKey `json:"key"`
	MobileKey   string         `json:"mobileKey"`
	PreviousKey MobileErrorKey `json:"previousKey"`
}

// SetMobileErrorKeyEnabledRequest enables or disables one mobile error intake key.
type SetMobileErrorKeyEnabledRequest struct {
	Enabled bool `json:"enabled"`
}

// SetMobileErrorIntakeEnabledRequest toggles mobile error intake for a site.
type SetMobileErrorIntakeEnabledRequest struct {
	Enabled bool `json:"enabled"`
}

// MobileErrorIntakeResponse reports the updated mobile error intake state for a site.
type MobileErrorIntakeResponse struct {
	MobileErrorIntakeEnabled bool `json:"mobileErrorIntakeEnabled"`
}

func siteMobileErrorKeysPath(siteUUID, suffix, companySlug string) (string, error) {
	trimmedSite := strings.TrimSpace(siteUUID)
	if trimmedSite == "" {
		return "", validationErrorf("custd: siteUuid is required")
	}
	return siteQueryPath(
		"/sites/"+url.PathEscape(trimmedSite)+"/mobile-error-keys"+suffix,
		url.Values{companySlugQueryParameter: {companySlug}},
	), nil
}

func siteMobileErrorKeyPath(siteUUID, keyUUID, suffix, companySlug string) (string, error) {
	trimmedKey := strings.TrimSpace(keyUUID)
	if trimmedKey == "" {
		return "", validationErrorf("custd: keyUuid is required")
	}
	return siteMobileErrorKeysPath(siteUUID, "/"+url.PathEscape(trimmedKey)+suffix, companySlug)
}

// ListMobileErrorKeys lists mobile error intake keys and intake state for a site.
func (c *SiteAdminClient) ListMobileErrorKeys(
	ctx context.Context, companySlug, siteUUID string,
) (*MobileErrorKeyListResponse, error) {
	path, err := siteMobileErrorKeysPath(siteUUID, "", companySlug)
	if err != nil {
		return nil, err
	}
	var out MobileErrorKeyListResponse
	err = c.admin.requestNonAdmin(ctx, http.MethodGet, c.admin.actingCompanyPath(path), nil, &out)
	return &out, err
}

// CreateMobileErrorKey creates a new mobile error intake key for a site and returns its secret once.
func (c *SiteAdminClient) CreateMobileErrorKey(
	ctx context.Context, companySlug, siteUUID string, req CreateMobileErrorKeyRequest,
) (*CreateMobileErrorKeyResponse, error) {
	path, err := siteMobileErrorKeysPath(siteUUID, "", companySlug)
	if err != nil {
		return nil, err
	}
	var out CreateMobileErrorKeyResponse
	err = c.admin.requestNonAdmin(ctx, http.MethodPost, c.admin.actingCompanyPath(path), req, &out)
	return &out, err
}

// RotateMobileErrorKey rotates a mobile error intake key with an optional overlap window in hours.
func (c *SiteAdminClient) RotateMobileErrorKey(
	ctx context.Context, companySlug, siteUUID, keyUUID string, req RotateMobileErrorKeyRequest,
) (*RotateMobileErrorKeyResponse, error) {
	path, err := siteMobileErrorKeyPath(siteUUID, keyUUID, "/rotate", companySlug)
	if err != nil {
		return nil, err
	}
	var out RotateMobileErrorKeyResponse
	err = c.admin.requestNonAdmin(ctx, http.MethodPost, c.admin.actingCompanyPath(path), req, &out)
	return &out, err
}

// SetMobileErrorKeyEnabled enables or disables one mobile error intake key for a site.
func (c *SiteAdminClient) SetMobileErrorKeyEnabled(
	ctx context.Context, companySlug, siteUUID, keyUUID string, req SetMobileErrorKeyEnabledRequest,
) (*MobileErrorKey, error) {
	path, err := siteMobileErrorKeyPath(siteUUID, keyUUID, "/enabled", companySlug)
	if err != nil {
		return nil, err
	}
	var out MobileErrorKey
	err = c.admin.requestNonAdmin(ctx, http.MethodPut, c.admin.actingCompanyPath(path), req, &out)
	return &out, err
}

// RevokeMobileErrorKey revokes a mobile error intake key for a site.
func (c *SiteAdminClient) RevokeMobileErrorKey(
	ctx context.Context, companySlug, siteUUID, keyUUID string,
) error {
	path, err := siteMobileErrorKeyPath(siteUUID, keyUUID, "", companySlug)
	if err != nil {
		return err
	}
	return c.admin.requestNonAdmin(ctx, http.MethodDelete, c.admin.actingCompanyPath(path), nil, nil)
}

// SetMobileErrorIntakeEnabled enables or disables mobile error intake for a site.
func (c *SiteAdminClient) SetMobileErrorIntakeEnabled(
	ctx context.Context, companySlug, siteUUID string, req SetMobileErrorIntakeEnabledRequest,
) (*MobileErrorIntakeResponse, error) {
	trimmedSite := strings.TrimSpace(siteUUID)
	if trimmedSite == "" {
		return nil, validationErrorf("custd: siteUuid is required")
	}
	path := siteQueryPath(
		"/sites/"+url.PathEscape(trimmedSite)+"/mobile-error-intake",
		url.Values{companySlugQueryParameter: {companySlug}},
	)
	var out MobileErrorIntakeResponse
	err := c.admin.requestNonAdmin(ctx, http.MethodPut, c.admin.actingCompanyPath(path), req, &out)
	return &out, err
}
