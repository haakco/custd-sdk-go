package custd

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"
)

// PrincipalImportRow is one row in a bulk principal import batch.
type PrincipalImportRow struct {
	Email            string   `json:"email"`
	FirstName        string   `json:"firstName,omitempty"`
	LastName         string   `json:"lastName,omitempty"`
	PasswordHash     string   `json:"passwordHash,omitempty"`
	Role             string   `json:"role,omitempty"`
	Roles            []string `json:"roles,omitempty"`
	OrganisationID   string   `json:"organisationId,omitempty"`
	OrganisationSlug string   `json:"organisationSlug,omitempty"`
}

// String redacts PasswordHash so credential hashes cannot leak in formatted output.
func (r PrincipalImportRow) String() string {
	return fmt.Sprintf("{Email:%s Role:%s PasswordHash:[REDACTED]}", r.Email, r.Role)
}

// LogValue redacts PasswordHash so credential hashes cannot leak in structured logs.
func (r PrincipalImportRow) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("email", r.Email),
		slog.String("role", r.Role),
		slog.String("passwordHash", "[REDACTED]"),
	)
}

// PrincipalImportRequest wraps a bounded batch of rows (max 500) to import into an environment.
type PrincipalImportRequest struct {
	Rows []PrincipalImportRow `json:"rows"`
}

// PrincipalImportRowResult reports the outcome for one imported row (1-based row index).
type PrincipalImportRowResult struct {
	Row         int    `json:"row"`
	Email       string `json:"email"`
	Status      string `json:"status"`
	Reason      string `json:"reason,omitempty"`
	PrincipalID string `json:"principalId,omitempty"`
}

// PrincipalImportResponse summarizes a bulk principal import batch and every row's outcome.
type PrincipalImportResponse struct {
	ProjectID     string                     `json:"projectId"`
	EnvironmentID string                     `json:"environmentId"`
	Total         int                        `json:"total"`
	Created       int                        `json:"created"`
	Linked        int                        `json:"linked"`
	Refused       int                        `json:"refused"`
	Results       []PrincipalImportRowResult `json:"results"`
}

// AuthProjectOrganisationUpdateRequest updates per-organisation authentication policies. The field
// is required; it is a pointer so an omitted value is refused instead of switching MFA off.
type AuthProjectOrganisationUpdateRequest struct {
	MFARequired *bool `json:"mfaRequired"`
}

// AuthProjectAccountWebhookUpsertRequest creates or updates an environment's account-change webhook.
type AuthProjectAccountWebhookUpsertRequest struct {
	EndpointURL string   `json:"endpointUrl"`
	Enabled     bool     `json:"enabled"`
	EventTypes  []string `json:"eventTypes"`
}

// AuthProjectAccountWebhook describes an environment's account-change webhook configuration.
type AuthProjectAccountWebhook struct {
	ID             string    `json:"id"`
	CompanyID      string    `json:"companyId"`
	EnvironmentID  string    `json:"environmentId"`
	SubscriptionID string    `json:"subscriptionId,omitempty"`
	EndpointURL    string    `json:"endpointUrl"`
	Enabled        bool      `json:"enabled"`
	EventTypes     []string  `json:"eventTypes"`
	CreatedAt      time.Time `json:"createdAt"`
}

// ImportApplicationPrincipals bulk imports application principals from a JSON payload.
func (c *AuthProjectAdminClient) ImportApplicationPrincipals(
	ctx context.Context,
	projectID string,
	environmentID string,
	req PrincipalImportRequest,
	options AuthProjectRequestOptions,
) (*PrincipalImportResponse, error) {
	var out PrincipalImportResponse
	path := authProjectEnvironmentPath(projectID, environmentID) + "/principals/import"
	if err := c.admin.requestWithHeaders(
		ctx, http.MethodPost, path, req, &out, authProjectHeaders(options),
	); err != nil {
		return nil, err
	}
	return &out, nil
}

// ImportApplicationPrincipalsCSV bulk imports application principals from raw CSV bytes.
func (c *AuthProjectAdminClient) ImportApplicationPrincipalsCSV(
	ctx context.Context,
	projectID string,
	environmentID string,
	csvData []byte,
	options AuthProjectRequestOptions,
) (*PrincipalImportResponse, error) {
	var out PrincipalImportResponse
	path := authProjectEnvironmentPath(projectID, environmentID) + "/principals/import"
	if _, err := sendAuthProjectRawRequest(
		ctx, c.admin, http.MethodPost, path, csvData, "text/csv", &out, authProjectHeaders(options),
	); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateAuthProjectOrganisation updates an organisation's MFA enforcement policy.
func (c *AuthProjectAdminClient) UpdateAuthProjectOrganisation(
	ctx context.Context,
	projectID string,
	environmentID string,
	organisationID string,
	req AuthProjectOrganisationUpdateRequest,
	options AuthProjectRequestOptions,
) (*AuthProjectEnvironmentOrganisation, error) {
	if req.MFARequired == nil {
		return nil, errors.New("custd: auth-project organisation update requires mfaRequired")
	}
	var out AuthProjectEnvironmentOrganisation
	path := authProjectEnvironmentPath(projectID, environmentID) + "/organisations/" + url.PathEscape(organisationID)
	if err := c.admin.requestWithHeaders(
		ctx, http.MethodPatch, path, req, &out, authProjectHeaders(options),
	); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetAuthProjectAccountWebhook reads the environment's account-change webhook config.
func (c *AuthProjectAdminClient) GetAuthProjectAccountWebhook(
	ctx context.Context,
	projectID string,
	environmentID string,
	options AuthProjectRequestOptions,
) (*AuthProjectAccountWebhook, error) {
	var out AuthProjectAccountWebhook
	path := authProjectEnvironmentPath(projectID, environmentID) + "/account-webhooks"
	if err := c.admin.requestWithHeaders(
		ctx, http.MethodGet, path, nil, &out, authProjectHeaders(options),
	); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpsertAuthProjectAccountWebhook configures the environment's account-change webhook.
func (c *AuthProjectAdminClient) UpsertAuthProjectAccountWebhook(
	ctx context.Context,
	projectID string,
	environmentID string,
	req AuthProjectAccountWebhookUpsertRequest,
	options AuthProjectRequestOptions,
) (*AuthProjectAccountWebhook, error) {
	var out AuthProjectAccountWebhook
	path := authProjectEnvironmentPath(projectID, environmentID) + "/account-webhooks"
	if err := c.admin.requestWithHeaders(
		ctx, http.MethodPut, path, req, &out, authProjectHeaders(options),
	); err != nil {
		return nil, err
	}
	return &out, nil
}
