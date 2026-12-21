package custd

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// CreateEnvironmentServerCredentialRequest selects which Custd services a new environment server
// credential may reach (works with or without a hosted app).
type CreateEnvironmentServerCredentialRequest struct {
	Services          []string `json:"services,omitempty"`
	AllowSupportErase bool     `json:"allowSupportErase,omitempty"`
}

// UpdateEnvironmentServerCredentialRequest replaces the selected services and scopes on an
// existing environment server credential.
type UpdateEnvironmentServerCredentialRequest struct {
	Services          []string `json:"services"`
	AllowSupportErase bool     `json:"allowSupportErase,omitempty"`
}

// EnvironmentServerCredential is a newly created environment server credential; ClientSecret is
// returned only once.
type EnvironmentServerCredential struct {
	ClientID      string   `json:"clientId"`
	ClientSecret  string   `json:"clientSecret"`
	App           string   `json:"app,omitempty"`
	EnvironmentID string   `json:"environmentId,omitempty"`
	Scope         string   `json:"scope"`
	Scopes        []string `json:"scopes,omitempty"`
	Services      []string `json:"services,omitempty"`
}

// EnvironmentServerCredentialSummary describes one active server credential without its secret.
type EnvironmentServerCredentialSummary struct {
	ClientID      string    `json:"clientId"`
	CreatedAt     time.Time `json:"createdAt"`
	App           string    `json:"app,omitempty"`
	EnvironmentID string    `json:"environmentId,omitempty"`
	Scopes        []string  `json:"scopes,omitempty"`
	Services      []string  `json:"services,omitempty"`
}

// EnvironmentServerCredentialList is the metadata of an environment's active server credentials.
type EnvironmentServerCredentialList struct {
	Credentials []EnvironmentServerCredentialSummary `json:"credentials"`
}

func environmentServerCredentialsPath(environmentID string) (string, error) {
	trimmed := strings.TrimSpace(environmentID)
	if trimmed == "" {
		return "", validationErrorf("custd: environmentId is required")
	}
	return "/environments/" + url.PathEscape(trimmed) + "/server-credentials", nil
}

// ListEnvironmentServerCredentials lists active server credentials bound to a project environment.
func (c *AuthProjectAdminClient) ListEnvironmentServerCredentials(
	ctx context.Context, environmentID string, options AuthProjectRequestOptions,
) (*EnvironmentServerCredentialList, error) {
	path, err := environmentServerCredentialsPath(environmentID)
	if err != nil {
		return nil, err
	}
	var out EnvironmentServerCredentialList
	err = c.admin.requestWithHeaders(ctx, http.MethodGet, path, nil, &out, authProjectHeaders(options))
	return &out, err
}

// CreateEnvironmentServerCredential creates an environment-scoped server credential holding only
// the chosen Custd services (works with or without a hosted app).
func (c *AuthProjectAdminClient) CreateEnvironmentServerCredential(
	ctx context.Context, environmentID string, req CreateEnvironmentServerCredentialRequest,
	options AuthProjectRequestOptions,
) (*EnvironmentServerCredential, error) {
	path, err := environmentServerCredentialsPath(environmentID)
	if err != nil {
		return nil, err
	}
	var out EnvironmentServerCredential
	err = c.admin.requestWithHeaders(ctx, http.MethodPost, path, req, &out, authProjectHeaders(options))
	return &out, err
}

// UpdateEnvironmentServerCredential replaces the selected services and scopes on an environment
// server credential.
func (c *AuthProjectAdminClient) UpdateEnvironmentServerCredential(
	ctx context.Context, environmentID, clientID string, req UpdateEnvironmentServerCredentialRequest,
	options AuthProjectRequestOptions,
) (*EnvironmentServerCredentialSummary, error) {
	base, err := environmentServerCredentialsPath(environmentID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(clientID) == "" {
		return nil, validationErrorf("custd: clientId is required")
	}
	path := base + "/" + url.PathEscape(strings.TrimSpace(clientID))
	var out EnvironmentServerCredentialSummary
	err = c.admin.requestWithHeaders(ctx, http.MethodPatch, path, req, &out, authProjectHeaders(options))
	return &out, err
}

// DeleteEnvironmentServerCredential removes an environment server credential and its OAuth client.
func (c *AuthProjectAdminClient) DeleteEnvironmentServerCredential(
	ctx context.Context, environmentID, clientID string, options AuthProjectRequestOptions,
) error {
	base, err := environmentServerCredentialsPath(environmentID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(clientID) == "" {
		return validationErrorf("custd: clientId is required")
	}
	path := base + "/" + url.PathEscape(strings.TrimSpace(clientID))
	return c.admin.requestWithHeaders(ctx, http.MethodDelete, path, nil, nil, authProjectHeaders(options))
}

// ReplaceEnvironmentServerCredential replaces an environment server credential's secret and
// returns the new credential once.
func (c *AuthProjectAdminClient) ReplaceEnvironmentServerCredential(
	ctx context.Context, environmentID, clientID string, options AuthProjectRequestOptions,
) (*EnvironmentServerCredential, error) {
	base, err := environmentServerCredentialsPath(environmentID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(clientID) == "" {
		return nil, validationErrorf("custd: clientId is required")
	}
	path := base + "/" + url.PathEscape(strings.TrimSpace(clientID)) + "/replace"
	var out EnvironmentServerCredential
	err = c.admin.requestWithHeaders(ctx, http.MethodPost, path, nil, &out, authProjectHeaders(options))
	return &out, err
}
