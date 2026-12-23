package custd

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// An app's own running server sends Custd its audit events and usage with an
// app server credential. The app keeps its records; Custd keeps only names,
// ids, outcomes and quantities, which the tenant reads through the audit
// events read and the usage report.

// App audit outcomes. An app records what finished.
const (
	AppAuditOutcomeSuccess = "success"
	AppAuditOutcomeFailure = "failure"
	AppAuditOutcomeDenied  = "denied"
)

// Problem codes the app write routes answer with (409).
const (
	// ProblemCodeAppUsageMeterLimit refuses a usage batch that would register a meter past the
	// app's 32; nothing in the batch is stored.
	ProblemCodeAppUsageMeterLimit = "app_usage_meter_limit"
	// ProblemCodeAppServerCredentialLimit refuses a credential past the app's limit.
	ProblemCodeAppServerCredentialLimit = "app_server_credential_limit"
	// ProblemCodeAppAuditReplayChanged refuses a replayed audit event id with other content; the
	// batch is rolled back.
	ProblemCodeAppAuditReplayChanged = "app_audit_replay_changed"
)

// AppServerCredential is a credential the app's own server uses to reach its
// chosen Custd services. The secret is in this response only.
type AppServerCredential struct {
	ClientID      string   `json:"clientId"`
	ClientSecret  string   `json:"clientSecret"`
	App           string   `json:"app,omitempty"`
	EnvironmentID string   `json:"environmentId,omitempty"`
	Scope         string   `json:"scope"`
	Scopes        []string `json:"scopes,omitempty"`
	Services      []string `json:"services,omitempty"`
}

// AppServerCredentialList is the metadata of an app's active server credentials.
type AppServerCredentialList struct {
	Credentials []EnvironmentServerCredentialSummary `json:"credentials"`
}

// AppAuditEvent is one finished action the app records. EventID is the app's
// own UUID for it; sending it again is a duplicate. Action and ResourceType
// are lowercase dot-separated names, stored as app.<name>. ResourceID is an
// id, never content or personal data.
type AppAuditEvent struct {
	EventID      string    `json:"eventId"`
	Action       string    `json:"action"`
	ResourceType string    `json:"resourceType"`
	ResourceID   string    `json:"resourceId,omitempty"`
	Outcome      string    `json:"outcome"`
	OccurredAt   time.Time `json:"occurredAt"`
}

// AppAuditEventBatch is 1 to 100 audit events.
type AppAuditEventBatch struct {
	Events []AppAuditEvent `json:"events"`
}

// AppUsageFact is one usage quantity the app measured. Sequence is the app's
// own increasing id for it, such as its outbox row id; sending it again with
// the same values is a duplicate. The meter is shown as app.<slug>.<meter>
// and keeps the unit of its first fact.
type AppUsageFact struct {
	Sequence   int64     `json:"sequence"`
	Meter      string    `json:"meter"`
	Unit       string    `json:"unit"`
	Quantity   int64     `json:"quantity"`
	OccurredAt time.Time `json:"occurredAt"`
}

// AppUsageBatch is 1 to 200 usage facts.
type AppUsageBatch struct {
	Facts []AppUsageFact `json:"facts"`
}

// AppWriteResult counts what one write recorded and what Custd already had.
type AppWriteResult struct {
	Recorded   int `json:"recorded"`
	Duplicates int `json:"duplicates"`
}

func appServerCredentialsPath(slug string) string {
	return appPath(slug) + "/server-credentials"
}

// ListAppServerCredentials lists an app's server credentials.
func (c *AuthProjectAdminClient) ListAppServerCredentials(
	ctx context.Context, slug string, options AuthProjectRequestOptions,
) (*AppServerCredentialList, error) {
	var out AppServerCredentialList
	err := c.admin.requestWithHeaders(ctx, http.MethodGet, appServerCredentialsPath(slug), nil, &out, authProjectHeaders(options))
	return &out, err
}

// CreateAppServerCredential creates a client-credentials OAuth client for the app's own server,
// holding only the chosen Custd services. The server refuses a request that selects none.
func (c *AuthProjectAdminClient) CreateAppServerCredential(
	ctx context.Context, slug string, req CreateEnvironmentServerCredentialRequest, options AuthProjectRequestOptions,
) (*AppServerCredential, error) {
	var out AppServerCredential
	err := c.admin.requestWithHeaders(ctx, http.MethodPost, appServerCredentialsPath(slug), req, &out, authProjectHeaders(options))
	return &out, err
}

// UpdateAppServerCredential replaces the selected services and scopes on an app server
// credential.
func (c *AuthProjectAdminClient) UpdateAppServerCredential(
	ctx context.Context, slug, clientID string, req UpdateEnvironmentServerCredentialRequest,
	options AuthProjectRequestOptions,
) (*EnvironmentServerCredentialSummary, error) {
	if strings.TrimSpace(slug) == "" {
		return nil, validationErrorf("custd: app slug is required")
	}
	if strings.TrimSpace(clientID) == "" {
		return nil, validationErrorf("custd: clientId is required")
	}
	path := appServerCredentialsPath(strings.TrimSpace(slug)) + "/" + url.PathEscape(strings.TrimSpace(clientID))
	var out EnvironmentServerCredentialSummary
	err := c.admin.requestWithHeaders(ctx, http.MethodPatch, path, req, &out, authProjectHeaders(options))
	return &out, err
}

// AppServerCredentialScopeProblem is one live app server credential whose scopes are empty or
// unreadable.
type AppServerCredentialScopeProblem struct {
	CompanySlug   string   `json:"companySlug"`
	ClientID      string   `json:"clientId"`
	ProjectID     string   `json:"projectId"`
	EnvironmentID string   `json:"environmentId"`
	AppSlug       string   `json:"appSlug"`
	Scopes        []string `json:"scopes"`
	Issue         string   `json:"issue"`
}

// AppServerCredentialScopeAudit reports the app server credentials checked across every company.
type AppServerCredentialScopeAudit struct {
	TotalChecked int                               `json:"totalChecked"`
	ProblemCount int                               `json:"problemCount"`
	Problems     []AppServerCredentialScopeProblem `json:"problems"`
}

// AuditAppServerCredentialScopes checks every company's live app server credentials. It changes
// nothing and needs system-admin access or the platform operator.
func (c *AuthProjectAdminClient) AuditAppServerCredentialScopes(
	ctx context.Context,
) (*AppServerCredentialScopeAudit, error) {
	var out AppServerCredentialScopeAudit
	err := c.admin.request(ctx, http.MethodGet, "/platform/app-server-credentials/scope-audit", nil, &out)
	return &out, err
}

// DeleteAppServerCredential removes a server credential. Repeating a delete
// that failed part-way finishes it.
func (c *AuthProjectAdminClient) DeleteAppServerCredential(
	ctx context.Context, slug, clientID string, options AuthProjectRequestOptions,
) error {
	path := appServerCredentialsPath(slug) + "/" + url.PathEscape(clientID)
	return c.admin.requestWithHeaders(ctx, http.MethodDelete, path, nil, nil, authProjectHeaders(options))
}

// ReplaceAppServerCredential replaces an app server credential's secret and returns the new
// credential once.
func (c *AuthProjectAdminClient) ReplaceAppServerCredential(
	ctx context.Context, slug, clientID string, options AuthProjectRequestOptions,
) (*EnvironmentServerCredential, error) {
	if strings.TrimSpace(slug) == "" {
		return nil, validationErrorf("custd: app slug is required")
	}
	if strings.TrimSpace(clientID) == "" {
		return nil, validationErrorf("custd: clientId is required")
	}
	path := appServerCredentialsPath(strings.TrimSpace(slug)) + "/" + url.PathEscape(strings.TrimSpace(clientID)) + "/replace"
	var out EnvironmentServerCredential
	err := c.admin.requestWithHeaders(ctx, http.MethodPost, path, nil, &out, authProjectHeaders(options))
	return &out, err
}

// RecordAppAuditEvents records the app's audit events. Call it with the app's
// server credential.
func (c *AuthProjectAdminClient) RecordAppAuditEvents(
	ctx context.Context, slug string, batch AppAuditEventBatch,
) (*AppWriteResult, error) {
	var out AppWriteResult
	err := c.admin.request(ctx, http.MethodPost, appPath(slug)+"/audit-events", batch, &out)
	return &out, err
}

// RecordAppUsage records the app's usage facts. Call it with the app's server
// credential.
func (c *AuthProjectAdminClient) RecordAppUsage(
	ctx context.Context, slug string, batch AppUsageBatch,
) (*AppWriteResult, error) {
	var out AppWriteResult
	err := c.admin.request(ctx, http.MethodPost, appPath(slug)+"/usage", batch, &out)
	return &out, err
}

// App principal authority reasons. Authorized is the only one that admits.
const (
	AppPrincipalAuthorized       = "authorized"
	AppPrincipalNotMember        = "not_member"
	AppPrincipalSuspended        = "suspended"
	AppPrincipalAppAccessRevoked = "app_access_revoked"
	AppPrincipalUnknown          = "unknown_principal"
)

// AppPrincipalAuthorityRequest asks about a principal the app stored, such as
// the owner of a connector grant. It carries no token of that principal.
type AppPrincipalAuthorityRequest struct {
	OrganisationID string `json:"organisationId"`
	PrincipalID    string `json:"principalId"`
}

// AppPrincipalAuthorityDecision is Custd's current answer. A refusal has
// Authorized false and one of the AppPrincipal reasons.
type AppPrincipalAuthorityDecision struct {
	Authorized bool   `json:"authorized"`
	Reason     string `json:"reason"`
}

// CheckAppPrincipalAuthority asks whether a principal is still an enabled
// member of the organisation with access to the app. Call it with the app's
// server credential. An error means Custd could not answer, never a refusal.
func (c *AuthProjectAdminClient) CheckAppPrincipalAuthority(
	ctx context.Context, slug string, request AppPrincipalAuthorityRequest,
) (*AppPrincipalAuthorityDecision, error) {
	var out AppPrincipalAuthorityDecision
	err := c.admin.request(ctx, http.MethodPost, appPath(slug)+"/principal-authority", request, &out)
	return &out, err
}
