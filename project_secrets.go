package custd

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const projectSecretsAPIBasePath = "/api/v1/project-secrets"

// ProjectSecretsClient manages write-only project environment secrets and consumer bindings.
type ProjectSecretsClient struct {
	client *CustdClient
}

// PutProjectSecretRequest creates or rotates a write-only project secret.
type PutProjectSecretRequest struct {
	CompanyID        string `json:"companyId,omitempty"`
	CreatedBySubject string `json:"createdBySubject,omitempty"`
	Purpose          string `json:"purpose"`
	Value            string `json:"value"`
}

// String redacts Value so secret plaintext cannot leak in formatted output.
func (r PutProjectSecretRequest) String() string {
	return fmt.Sprintf("{CompanyID:%s Purpose:%s Value:[REDACTED]}", r.CompanyID, r.Purpose)
}

// LogValue redacts Value so secret plaintext cannot leak in structured logs.
func (r PutProjectSecretRequest) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("companyId", r.CompanyID),
		slog.String("purpose", r.Purpose),
		slog.String("value", "[REDACTED]"),
	)
}

// ProjectSecretBinding describes a consumer service binding attached to a project secret.
type ProjectSecretBinding struct {
	BindingID       string    `json:"bindingId"`
	SecretID        string    `json:"secretId"`
	CompanyID       string    `json:"companyId"`
	ProjectID       string    `json:"projectId"`
	EnvironmentID   string    `json:"environmentId"`
	ConsumerService string    `json:"consumerService"`
	ScopeRef        string    `json:"scopeRef"`
	CreatedAt       time.Time `json:"createdAt"`
}

// ProjectSecretMetadata describes redacted metadata for a project environment secret.
type ProjectSecretMetadata struct {
	SecretID             string                 `json:"secretId"`
	CompanyID            string                 `json:"companyId"`
	ProjectID            string                 `json:"projectId"`
	EnvironmentID        string                 `json:"environmentId"`
	Name                 string                 `json:"name"`
	Purpose              string                 `json:"purpose"`
	CurrentVersionID     string                 `json:"currentVersionId,omitempty"`
	CurrentVersionNumber int64                  `json:"currentVersionNumber,omitempty"`
	KeyID                string                 `json:"keyId,omitempty"`
	ByteSize             int64                  `json:"byteSize,omitempty"`
	Bindings             []ProjectSecretBinding `json:"bindings"`
	CreatedAt            time.Time              `json:"createdAt"`
	UpdatedAt            time.Time              `json:"updatedAt"`
}

// ListProjectSecretsResponse holds redacted secret metadata for an environment.
type ListProjectSecretsResponse struct {
	Secrets []ProjectSecretMetadata `json:"secrets"`
}

// DeleteProjectSecretResponse confirms deletion of a secret and erasure of encrypted objects.
type DeleteProjectSecretResponse struct {
	Deleted        bool   `json:"deleted"`
	SecretID       string `json:"secretId"`
	DeletedObjects int64  `json:"deletedObjects"`
}

// CreateProjectSecretBindingRequest binds a consumer service and scope reference to a secret.
type CreateProjectSecretBindingRequest struct {
	CompanyID       string `json:"companyId,omitempty"`
	ConsumerService string `json:"consumerService"`
	ScopeRef        string `json:"scopeRef"`
}

// RevokeProjectSecretBindingResponse confirms revocation of a secret consumer binding.
type RevokeProjectSecretBindingResponse struct {
	Revoked   bool   `json:"revoked"`
	BindingID string `json:"bindingId"`
}

// PutProjectSecret creates or rotates a write-only project secret.
func (p *ProjectSecretsClient) PutProjectSecret(
	ctx context.Context, projectID, envID, name string, req PutProjectSecretRequest,
) (*ProjectSecretMetadata, error) {
	if strings.TrimSpace(projectID) == "" || strings.TrimSpace(envID) == "" || strings.TrimSpace(name) == "" {
		return nil, validationErrorf("custd: put project secret needs project ID, environment ID, and secret name")
	}
	path := withCompanyIDQuery(projectSecretsBasePath(projectID, envID)+"/"+url.PathEscape(name), req.CompanyID)
	return projectSecretsCall[ProjectSecretMetadata](ctx, p.client, http.MethodPut, path, req)
}

// ListProjectSecrets lists redacted secret metadata for a project environment.
func (p *ProjectSecretsClient) ListProjectSecrets(
	ctx context.Context, projectID, envID, companyID string,
) (*ListProjectSecretsResponse, error) {
	if strings.TrimSpace(projectID) == "" || strings.TrimSpace(envID) == "" {
		return nil, validationErrorf("custd: list project secrets needs project and environment IDs")
	}
	path := withCompanyIDQuery(projectSecretsBasePath(projectID, envID), companyID)
	return projectSecretsCall[ListProjectSecretsResponse](ctx, p.client, http.MethodGet, path, nil)
}

// DeleteProjectSecret deletes a project secret and erases its encrypted objects.
func (p *ProjectSecretsClient) DeleteProjectSecret(
	ctx context.Context, projectID, envID, secretID, companyID string,
) (*DeleteProjectSecretResponse, error) {
	if strings.TrimSpace(projectID) == "" || strings.TrimSpace(envID) == "" || strings.TrimSpace(secretID) == "" {
		return nil, validationErrorf("custd: delete project secret needs project, environment, and secret IDs")
	}
	path := withCompanyIDQuery(projectSecretsBasePath(projectID, envID)+"/"+url.PathEscape(secretID), companyID)
	return projectSecretsCall[DeleteProjectSecretResponse](ctx, p.client, http.MethodDelete, path, nil)
}

// CreateProjectSecretBinding binds a consumer service and scope reference to a secret.
func (p *ProjectSecretsClient) CreateProjectSecretBinding(
	ctx context.Context, projectID, envID, secretID string, req CreateProjectSecretBindingRequest,
) (*ProjectSecretBinding, error) {
	if strings.TrimSpace(projectID) == "" || strings.TrimSpace(envID) == "" || strings.TrimSpace(secretID) == "" {
		return nil, validationErrorf("custd: create secret binding needs project, environment, and secret IDs")
	}
	path := projectSecretsBasePath(projectID, envID) + "/" + url.PathEscape(secretID) + "/bindings"
	path = withCompanyIDQuery(path, req.CompanyID)
	return projectSecretsCall[ProjectSecretBinding](ctx, p.client, http.MethodPost, path, req)
}

// RevokeProjectSecretBinding revokes a consumer binding from a secret.
func (p *ProjectSecretsClient) RevokeProjectSecretBinding(
	ctx context.Context, projectID, envID, secretID, bindingID, companyID string,
) (*RevokeProjectSecretBindingResponse, error) {
	if strings.TrimSpace(projectID) == "" || strings.TrimSpace(envID) == "" ||
		strings.TrimSpace(secretID) == "" || strings.TrimSpace(bindingID) == "" {
		return nil, validationErrorf("custd: revoke secret binding needs project, environment, secret, and binding IDs")
	}
	path := projectSecretsBasePath(projectID, envID) + "/" + url.PathEscape(secretID) +
		"/bindings/" + url.PathEscape(bindingID)
	path = withCompanyIDQuery(path, companyID)
	return projectSecretsCall[RevokeProjectSecretBindingResponse](ctx, p.client, http.MethodDelete, path, nil)
}

func projectSecretsBasePath(projectID, envID string) string {
	return projectSecretsAPIBasePath + "/projects/" + url.PathEscape(projectID) +
		"/environments/" + url.PathEscape(envID) + "/secrets"
}

func withCompanyIDQuery(path, companyID string) string {
	if trimmed := strings.TrimSpace(companyID); trimmed != "" {
		return path + "?companyId=" + url.QueryEscape(trimmed)
	}
	return path
}

func projectSecretsCall[T any](
	ctx context.Context, client *CustdClient, method, path string, payload any,
) (*T, error) {
	body, err := encodeRequestBody(payload, "project secrets")
	if err != nil {
		return nil, err
	}
	_, respBody, err := client.exchangeChecked(ctx, "project secrets request", &bufferedRequest{
		Method:  method,
		URL:     strings.TrimRight(client.config.BaseURL, "/") + path,
		Headers: client.headers(false),
		Body:    body,
	})
	if err != nil {
		return nil, err
	}
	var out T
	if err := unmarshalResponse(respBody, &out); err != nil {
		return nil, fmt.Errorf("custd: decode project secrets response: %w", err)
	}
	return &out, nil
}
