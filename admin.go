package custd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const adminEndpoint = "/api/v1/admin"

const (
	// commandLabelHeader names the operation the caller is performing, for audit
	// attribution.
	commandLabelHeader = "X-Custd-Command"
	// clientLabelHeader names the calling program.
	clientLabelHeader = "X-Custd-Client"
	// effectiveCompanyHeader asks the server for grant-backed support context for
	// one company. Only the routes that read the tenant nowhere else send it.
	effectiveCompanyHeader = "X-Custd-Effective-Company"
)

const companySlugQueryParameter = "companySlug"

// actingCompanyPath adds the tenant query parameter the admin routes actually read.
//
// Admin routes resolve the tenant from `?companySlug=` and validate it, so a system
// administrator naming a company through this config must send it where the route
// looks. This is ordinary tenant selection, not support context, so it never
// synthesizes the grant-backed effective-company header.
func (c *AdminClient) actingCompanyPath(path string) string {
	company := c.client.config.ActingCompanySlug
	if company == "" {
		return path
	}
	parsed, err := url.Parse(path)
	if err != nil {
		return path
	}
	query := parsed.Query()
	if query.Get(companySlugQueryParameter) != "" {
		return path
	}
	query.Set(companySlugQueryParameter, company)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

// withRequestLabels returns the caller's headers plus the audit labels, without
// mutating the caller's map.
func (c *AdminClient) withRequestLabels(headers map[string]string) map[string]string {
	merged := make(map[string]string, len(headers)+2)
	for key, value := range headers {
		merged[key] = value
	}
	c.applyRequestLabels(merged)
	return merged
}

// applyRequestLabels adds the client and command audit labels when they are
// configured. It deliberately leaves headers the caller supplied, including an
// explicit support-context header, untouched.
func (c *AdminClient) applyRequestLabels(headers map[string]string) {
	if label := c.client.config.ClientLabel; label != "" {
		headers[clientLabelHeader] = label
	}
	if label := c.client.config.CommandLabel; label != "" {
		headers[commandLabelHeader] = label
	}
}

type AdminClient struct {
	Tenants                  *TenantAdminClient
	OAuthClients             *OAuthClientAdminClient
	OAuthClientAdmissions    *OAuthClientAdmissionAdminClient
	Sites                    *SiteAdminClient
	SiteDomains              *SiteDomainAdminClient
	Schemas                  *SchemaAdminClient
	Measurement              *MeasurementAdminClient
	Predictions              *PredictionAdminClient
	WorkflowTimings          *WorkflowTimingAdminClient
	Privacy                  *PrivacyAdminClient
	Retention                *RetentionAdminClient
	StorageAlerts            *StorageAlertAdminClient
	Audit                    *AuditAdminClient
	Offboarding              *OffboardingAdminClient
	ReportingPacks           *ReportingPacksAdminClient
	TenantStorage            *TenantStorageAdminClient
	SubjectExports           *SubjectExportAdminClient
	Erasures                 *PrivacyErasureAdminClient
	DataLabels               *DataLabelAdminClient
	TimePlans                *TimePlanAdminClient
	Usage                    *UsageAdminClient
	AuthProjects             *AuthProjectAdminClient
	DataScopes               *DataScopeAdminClient
	UncertaintyModels        *UncertaintyModelAdminClient
	CompanyRoles             *CompanyRoleAdminClient
	Superusers               *SuperuserAdminClient
	CampaignEmail            *CampaignEmailAdminClient
	EmailRelay               *EmailRelayAdminClient
	SDKUsage                 *SDKUsageAdminClient
	AccountingEvidence       *AccountingEvidenceAdminClient
	NotificationDestinations *NotificationDestinationAdminClient
	EventTypes               *EventTypeAdminClient
	IngestClaims             *IngestClaimAdminClient
	RLS                      *RLSAdminClient
	ErrorIssues              *ErrorIssueAdminClient
	ManagedAudit             *ManagedAuditAdminClient
	ProtectedDomains         *ProtectedDomainAdminClient
	ProtectedDomainSync      *ProtectedDomainSyncClient
	Domains                  *CompanyDomainAdminClient
	DomainReleases           *DomainReleaseAdminClient
	Ingest                   *IngestAdminClient

	// Surfaces added for custdctl parity (M6.2). Each returns
	// ResponseMetadata so a caller can quote the server's request identifier.
	Impersonation     *ImpersonationAdminClient
	Webhooks          *NotificationWebhookAdminClient
	EnvironmentPolicy *EnvironmentPolicyAdminClient
	MachineAccess     *MachineAccessAdminClient
	TenantManifest    *TenantManifestAdminClient
	AdminUsers        *AdminUsersAdminClient
	System            *SystemAdminClient

	client *CustdClient
}

type TenantAdminClient struct {
	admin *AdminClient
}

type OAuthClientAdminClient struct {
	admin *AdminClient
}

type SiteAdminClient struct {
	admin *AdminClient
}

type SchemaAdminClient struct {
	admin *AdminClient
}

func newAdminClient(client *CustdClient) *AdminClient {
	admin := &AdminClient{client: client}
	admin.Tenants = &TenantAdminClient{admin: admin}
	admin.OAuthClients = &OAuthClientAdminClient{admin: admin}
	admin.OAuthClientAdmissions = &OAuthClientAdmissionAdminClient{admin: admin}
	admin.Sites = &SiteAdminClient{admin: admin}
	admin.SiteDomains = &SiteDomainAdminClient{admin: admin}
	admin.Schemas = &SchemaAdminClient{admin: admin}
	admin.Measurement = newMeasurementAdminClient(admin)
	admin.Predictions = &PredictionAdminClient{admin: admin}
	admin.WorkflowTimings = &WorkflowTimingAdminClient{admin: admin}
	admin.Privacy = &PrivacyAdminClient{admin: admin}
	admin.Retention = &RetentionAdminClient{admin: admin}
	admin.StorageAlerts = &StorageAlertAdminClient{admin: admin}
	admin.Audit = &AuditAdminClient{admin: admin}
	admin.Offboarding = &OffboardingAdminClient{admin: admin}
	admin.ReportingPacks = &ReportingPacksAdminClient{admin: admin}
	admin.TenantStorage = &TenantStorageAdminClient{admin: admin}
	admin.SubjectExports = &SubjectExportAdminClient{admin: admin}
	admin.Erasures = &PrivacyErasureAdminClient{admin: admin}
	admin.DataLabels = &DataLabelAdminClient{admin: admin}
	admin.TimePlans = &TimePlanAdminClient{admin: admin}
	admin.Usage = &UsageAdminClient{admin: admin}
	admin.AuthProjects = &AuthProjectAdminClient{admin: admin}
	admin.DataScopes = newDataScopeAdminClient(admin)
	admin.UncertaintyModels = &UncertaintyModelAdminClient{admin: admin}
	admin.CompanyRoles = &CompanyRoleAdminClient{admin: admin}
	admin.Superusers = &SuperuserAdminClient{admin: admin}
	admin.CampaignEmail = &CampaignEmailAdminClient{admin: admin}
	admin.EmailRelay = &EmailRelayAdminClient{admin: admin}
	admin.SDKUsage = &SDKUsageAdminClient{admin: admin}
	admin.AccountingEvidence = &AccountingEvidenceAdminClient{admin: admin}
	admin.NotificationDestinations = &NotificationDestinationAdminClient{admin: admin}
	admin.EventTypes = &EventTypeAdminClient{admin: admin}
	admin.IngestClaims = &IngestClaimAdminClient{admin: admin}
	admin.RLS = &RLSAdminClient{admin: admin}
	admin.ErrorIssues = &ErrorIssueAdminClient{admin: admin}
	admin.ManagedAudit = &ManagedAuditAdminClient{admin: admin}
	admin.ProtectedDomains = &ProtectedDomainAdminClient{admin: admin}
	admin.ProtectedDomainSync = &ProtectedDomainSyncClient{admin: admin}
	admin.Domains = &CompanyDomainAdminClient{admin: admin}
	admin.DomainReleases = &DomainReleaseAdminClient{admin: admin}
	admin.Ingest = &IngestAdminClient{admin: admin}
	admin.Impersonation = &ImpersonationAdminClient{admin: admin}
	admin.Webhooks = &NotificationWebhookAdminClient{admin: admin}
	admin.EnvironmentPolicy = &EnvironmentPolicyAdminClient{admin: admin}
	admin.MachineAccess = &MachineAccessAdminClient{admin: admin}
	admin.TenantManifest = &TenantManifestAdminClient{admin: admin}
	admin.AdminUsers = &AdminUsersAdminClient{admin: admin}
	admin.System = &SystemAdminClient{admin: admin}
	return admin
}

func (c *TenantAdminClient) Create(ctx context.Context, req AdminTenantCreate) (*AdminTenant, error) {
	var tenant AdminTenant
	err := c.admin.request(ctx, http.MethodPost, "/tenants", req, &tenant)
	return &tenant, err
}

func (c *TenantAdminClient) List(ctx context.Context) (*AdminTenantList, error) {
	var tenants AdminTenantList
	err := c.admin.request(ctx, http.MethodGet, "/tenants", nil, &tenants)
	return &tenants, err
}

// Finalize permanently removes an already soft-deleted tenant after its deletion
// prerequisites are ready. It is not a provisioning or onboarding operation.
// The positive company identifier travels as companyId; the server refuses an
// unready tenant with a conflict rather than bypassing the deletion safeguards.
func (c *TenantAdminClient) Finalize(ctx context.Context, slug string, companyID int64) error {
	if companyID <= 0 {
		return fmt.Errorf("custd: company id must be a positive integer")
	}
	path := "/tenants/" + url.PathEscape(slug) + "/finalize?companyId=" + strconv.FormatInt(companyID, 10)
	return c.admin.request(ctx, http.MethodPost, path, nil, nil)
}

// DataSpaceEntitlement reports the tenant's data-space limits and current usage.
func (c *TenantAdminClient) DataSpaceEntitlement(
	ctx context.Context, slug string,
) (*DataSpaceEntitlementState, error) {
	var out DataSpaceEntitlementState
	err := c.admin.request(
		ctx, http.MethodGet, "/tenants/"+url.PathEscape(slug)+"/data-space-entitlement", nil, &out,
	)
	return &out, err
}

// UpdateDataSpaceEntitlement replaces the tenant's data-space limits.
func (c *TenantAdminClient) UpdateDataSpaceEntitlement(
	ctx context.Context, slug string, req DataSpaceEntitlementUpdateRequest,
) (*DataSpaceEntitlementState, error) {
	var out DataSpaceEntitlementState
	err := c.admin.request(
		ctx, http.MethodPut, "/tenants/"+url.PathEscape(slug)+"/data-space-entitlement", req, &out,
	)
	return &out, err
}

func (c *TenantAdminClient) Get(ctx context.Context, slug string) (*AdminTenant, error) {
	return adminGetByID[AdminTenant](ctx, c.admin, "/tenants/", slug)
}

func (c *TenantAdminClient) Delete(ctx context.Context, slug string) error {
	return c.admin.request(ctx, http.MethodDelete, "/tenants/"+url.PathEscape(slug), nil, nil)
}

// OAuthClientRequestOptions carries the retry identity a mutating OAuth client route
// requires. Custd makes creation and secret rotation retry-safe per Idempotency-Key, so an
// empty key is refused by the server rather than defaulted.
type OAuthClientRequestOptions struct {
	IdempotencyKey string
}

// headers states the retry identity so a repeated call is recognised rather than
// duplicating the mutation.
func (o OAuthClientRequestOptions) headers() map[string]string {
	key := strings.TrimSpace(o.IdempotencyKey)
	if key == "" {
		return nil
	}
	return map[string]string{"Idempotency-Key": key}
}

// CreateOAuthClient requires an idempotency key, because the server refuses the mutation
// without one.
func (c *OAuthClientAdminClient) Create(
	ctx context.Context,
	req AdminOAuthClientCreate,
	options OAuthClientRequestOptions,
) (*AdminOAuthClientCreateResponse, error) {
	if err := options.requireIdempotencyKey(); err != nil {
		return nil, err
	}
	var client AdminOAuthClientCreateResponse
	err := c.admin.requestWithHeaders(ctx, http.MethodPost, "/oauth-clients", req, &client, options.headers())
	return &client, err
}

// requireIdempotencyKey refuses an empty key at the caller, so a misuse fails with one
// clear error instead of a service 400.
func (o OAuthClientRequestOptions) requireIdempotencyKey() error {
	if strings.TrimSpace(o.IdempotencyKey) == "" {
		return fmt.Errorf("custd: oauth client idempotency key is required")
	}
	return nil
}

func (c *OAuthClientAdminClient) List(ctx context.Context) (*AdminOAuthClientList, error) {
	var clients AdminOAuthClientList
	err := c.admin.request(ctx, http.MethodGet, "/oauth-clients", nil, &clients)
	return &clients, err
}

func (c *OAuthClientAdminClient) Get(ctx context.Context, clientID string) (*AdminOAuthClient, error) {
	return adminGetByID[AdminOAuthClient](ctx, c.admin, "/oauth-clients/", clientID)
}

// adminGetByID fetches a single resource of type T from an admin collection,
// escaping id into the path. It is the shared body for the per-resource Get
// helpers so they don't duplicate the marshal/return boilerplate.
func adminGetByID[T any](ctx context.Context, admin *AdminClient, prefix, id string) (*T, error) {
	var out T
	err := admin.request(ctx, http.MethodGet, prefix+url.PathEscape(id), nil, &out)
	return &out, err
}

func (c *OAuthClientAdminClient) Delete(ctx context.Context, clientID string) error {
	return c.admin.request(ctx, http.MethodDelete, "/oauth-clients/"+url.PathEscape(clientID), nil, nil)
}

func (c *OAuthClientAdminClient) RotateSecret(
	ctx context.Context,
	clientID string,
	options OAuthClientRequestOptions,
) (*AdminOAuthClientSecretResponse, error) {
	if err := options.requireIdempotencyKey(); err != nil {
		return nil, err
	}
	var secret AdminOAuthClientSecretResponse
	err := c.admin.requestWithHeaders(
		ctx, http.MethodPost, "/oauth-clients/"+url.PathEscape(clientID)+"/rotate-secret", nil, &secret,
		options.headers(),
	)
	return &secret, err
}

// UpdateScopes replaces the scopes on an existing OAuth client. Tenant
// administrators are limited to OAuth clients owned by their tenant; the wrong
// path returns 404 under Stage 1 contract.
func (c *OAuthClientAdminClient) UpdateScopes(
	ctx context.Context,
	clientID string,
	req AdminOAuthClientUpdateScopesRequest,
) (*AdminOAuthClient, error) {
	var out AdminOAuthClient
	err := c.admin.request(
		ctx,
		http.MethodPatch,
		"/oauth-clients/"+url.PathEscape(clientID)+"/scopes",
		req,
		&out,
	)
	return &out, err
}

// SetRoles replaces the roles, and optionally the permission narrowing and capabilities, of a
// tenant machine credential. Roles are re-resolved at each token issue, so editing a role
// changes the credential within one token lifetime. A caller cannot give a credential a role
// or permission it does not hold itself.
func (c *OAuthClientAdminClient) SetRoles(
	ctx context.Context,
	clientID string,
	req AdminOAuthClientRolesRequest,
) (*AdminOAuthClient, error) {
	var out AdminOAuthClient
	err := c.admin.request(
		ctx,
		http.MethodPut,
		"/oauth-clients/"+url.PathEscape(clientID)+"/roles",
		req,
		&out,
	)
	return &out, err
}

func (c *SiteAdminClient) Create(ctx context.Context, req AdminSiteCreate) (*AdminSiteCreateResponse, error) {
	var site AdminSiteCreateResponse
	err := c.admin.request(ctx, http.MethodPost, "/sites", req, &site)
	return &site, err
}

func (c *SiteAdminClient) List(ctx context.Context) (*AdminSiteList, error) {
	var sites AdminSiteList
	err := c.admin.request(ctx, http.MethodGet, "/sites", nil, &sites)
	return &sites, err
}

func (c *SiteAdminClient) Get(ctx context.Context, siteUUID string) (*AdminSite, error) {
	return adminGetByID[AdminSite](ctx, c.admin, "/sites/", siteUUID)
}

// Update replaces one site's recording configuration.
func (c *SiteAdminClient) Update(
	ctx context.Context, siteUUID string, req AdminSiteUpdate,
) (*AdminSite, error) {
	if req.AllowedEnvironments == nil {
		req.AllowedEnvironments = []string{}
	}
	var site AdminSite
	path := "/sites/" + url.PathEscape(siteUUID)
	if err := c.admin.request(ctx, http.MethodPatch, path, req, &site); err != nil {
		return nil, err
	}
	return &site, nil
}

func (c *SiteAdminClient) Delete(ctx context.Context, siteUUID string) error {
	return c.admin.request(ctx, http.MethodDelete, "/sites/"+url.PathEscape(siteUUID), nil, nil)
}

func (c *SiteAdminClient) RotateWriteKey(
	ctx context.Context,
	siteUUID string,
) (*AdminSiteWriteKeyResponse, error) {
	var key AdminSiteWriteKeyResponse
	err := c.admin.request(ctx, http.MethodPost, "/sites/"+url.PathEscape(siteUUID)+"/rotate-write-key", nil, &key)
	return &key, err
}

// Register registers one schema version for a tenant's event type. The route names both
// the tenant and the event type, so the body cannot disagree with the path.
func (c *SchemaAdminClient) Register(
	ctx context.Context, tenantSlug, eventTypeSlug string, req AdminSchemaRegister,
) (*AdminSchema, error) {
	var schema AdminSchema
	path := "/schema/" + url.PathEscape(tenantSlug) + "/" + url.PathEscape(eventTypeSlug) + "/register"
	if err := c.admin.request(ctx, http.MethodPost, path, req, &schema); err != nil {
		return nil, err
	}
	return &schema, nil
}

// Validate runs the stateless JSON Schema validator.
func (c *SchemaAdminClient) Validate(
	ctx context.Context,
	req AdminSchemaValidateRequest,
) (*AdminSchemaValidateResult, error) {
	var out AdminSchemaValidateResult
	err := c.admin.request(ctx, http.MethodPost, "/schema/validate", req, &out)
	return &out, err
}

// EnableVersion flips a registered schema version to enabled. Cross-tenant
// or absent-resource lookups collapse to 404 indistinguishable from not-found.
func (c *SchemaAdminClient) EnableVersion(
	ctx context.Context,
	tenantSlug string,
	eventTypeSlug string,
	req AdminSchemaEnableRequest,
) error {
	return c.admin.request(
		ctx,
		http.MethodPost,
		"/schema/"+url.PathEscape(tenantSlug)+"/"+url.PathEscape(eventTypeSlug)+"/enable",
		req,
		nil,
	)
}

// DryRun validates the schema against the provided samples without registering.
func (c *SchemaAdminClient) DryRun(
	ctx context.Context,
	tenantSlug string,
	eventTypeSlug string,
	req AdminSchemaDryRunRequest,
) (*AdminSchemaDryRunResult, error) {
	var out AdminSchemaDryRunResult
	err := c.admin.request(
		ctx,
		http.MethodPost,
		"/schema/"+url.PathEscape(tenantSlug)+"/"+url.PathEscape(eventTypeSlug)+"/dry-run",
		req,
		&out,
	)
	return &out, err
}

// SchemaAuditTenantNotFoundCode is the problem code a 404 from Audit carries when no tenant has
// the named slug.
const SchemaAuditTenantNotFoundCode = "schema_audit_tenant_not_found"

// SchemaAuditTenantSlugRequiredCode is the problem code a 400 from Audit carries when the request
// names no tenant slug.
const SchemaAuditTenantSlugRequiredCode = "schema_audit_tenant_slug_required"

// Audit reports whether each registered schema still compiles and validates, scoped to the
// named company. The route reads the company from the query, so a system administrator has to
// name it explicitly rather than relying on the credential's own tenant. An unknown slug is a 404
// with SchemaAuditTenantNotFoundCode.
func (c *SchemaAdminClient) Audit(ctx context.Context, tenantSlug string) (*SchemaAuditResponse, error) {
	if strings.TrimSpace(tenantSlug) == "" {
		return nil, fmt.Errorf("custd: schema audit requires a company slug")
	}
	var out SchemaAuditResponse
	path := "/schema/audit?" + url.Values{"tenantSlug": {tenantSlug}}.Encode()
	if err := c.admin.request(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *AdminClient) request(ctx context.Context, method string, path string, payload any, out any) error {
	return c.requestWithHeaders(ctx, method, path, payload, out, nil)
}

func (c *AdminClient) requestWithHeaders(
	ctx context.Context, method, path string, payload, out any, headers map[string]string,
) error {
	_, err := c.requestWithMetadataHeaders(ctx, method, path, payload, out, headers)
	return err
}

// ResponseMetadata carries the server-side identifiers for one call. RequestID
// is the value a client quotes in a support request; it is empty when the
// server did not answer at all.
type ResponseMetadata struct {
	RequestID string
}

// requestIDHeader is the response header carrying the server's request
// identifier.
const requestIDHeader = "X-Request-Id"

// requestWithMetadata issues an admin request that may carry a body and reports
// the answer's metadata alongside the decoded body.
//
// It exists so a caller can report the request identifier the server logged
// without keeping a second HTTP client of its own. The identifier is returned
// even when the call is refused, because a refusal is exactly when the caller
// needs to quote it.
func (c *AdminClient) requestWithMetadata(
	ctx context.Context, method, path string, payload, out any,
) (ResponseMetadata, error) {
	return c.requestWithMetadataHeaders(ctx, method, path, payload, out, nil)
}

// requestWithMetadataHeaders is requestWithMetadata plus extra request headers,
// for a call that must carry an idempotency key. The server rejects a
// credential-issuing or reconciling request that arrives without one, so the
// header is part of the contract rather than an optimisation.
func (c *AdminClient) requestWithMetadataHeaders(
	ctx context.Context, method, path string, payload, out any, headers map[string]string,
) (ResponseMetadata, error) {
	body, err := encodeRequestBody(payload, "admin")
	if err != nil {
		return ResponseMetadata{}, err
	}
	path = c.actingCompanyPath(path)
	metadata, respBody, err := c.client.exchangeChecked(ctx, "admin request", &bufferedRequest{
		Method: method, URL: c.endpoint(path), Headers: c.client.withCredentials(c.withRequestLabels(headers)), Body: body,
	})
	if err != nil {
		return metadata, err
	}
	return metadata, decodeAdminResponse(respBody, out)
}

// encodeRequestBody is the JSON body for payload, empty when there is none. surface names the
// request in an encoding error.
func encodeRequestBody(payload any, surface string) ([]byte, error) {
	if payload == nil {
		return nil, nil
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("custd: marshal %s request: %w", surface, err)
	}
	return body, nil
}

func (c *AdminClient) endpoint(path string) string {
	return strings.TrimRight(c.client.config.BaseURL, "/") + adminEndpoint + path
}

// requestNonAdmin issues a request outside the /api/v1/admin namespace. It
// exists for endpoints that share the admin auth context but live at the
// top-level /api/v1 surface (e.g. tenant-storage-locations). It reuses the
// same auth headers, body encoding, and status decoding as request.
func (c *AdminClient) requestNonAdmin(ctx context.Context, method string, path string, payload any, out any) error {
	return c.requestNonAdminWithHeaders(ctx, method, path, payload, out, nil)
}

// requestNonAdminWithHeaders is requestNonAdmin plus extra request headers, for
// the routes that read a value only from a header.
func (c *AdminClient) requestNonAdminWithHeaders(
	ctx context.Context, method, path string, payload, out any, extraHeaders map[string]string,
) error {
	body, err := encodeRequestBody(payload, "non-admin")
	if err != nil {
		return err
	}
	url := strings.TrimRight(c.client.config.BaseURL, "/") + "/api/v1" + path
	_, respBody, err := c.client.exchangeChecked(ctx, "non-admin request", &bufferedRequest{
		Method: method, URL: url, Headers: c.client.withCredentials(extraHeaders), Body: body,
	})
	if err != nil {
		return err
	}
	return decodeAdminResponse(respBody, out)
}

// adminDownload is an accepted admin response whose body is a file rather than a JSON document,
// still unread, with its headers and request id.
type adminDownload struct {
	body     io.ReadCloser
	header   http.Header
	metadata ResponseMetadata
}

// openAdminDownload starts an admin GET for a file. A refused request is read so its problem
// reaches checkStatus; an accepted body is left unread so the caller streams it instead of
// holding the whole file in memory, through the caller's HTTPClient as much as the built one. The
// body has no whole-download deadline; it fails only once it stalls (see sendStream).
func (c *AdminClient) openAdminDownload(ctx context.Context, path, label string) (*adminDownload, error) {
	return c.openDownload(ctx, c.endpoint(path), label)
}

func (c *AdminClient) openNonAdminDownload(ctx context.Context, path, label string) (*adminDownload, error) {
	fullURL := strings.TrimRight(c.client.config.BaseURL, "/") + "/api/v1" + path
	return c.openDownload(ctx, fullURL, label)
}

func (c *AdminClient) openDownload(ctx context.Context, fullURL, label string) (*adminDownload, error) {
	resp, err := c.client.sendStream(ctx, &bufferedRequest{
		Method: http.MethodGet, URL: fullURL, Headers: c.client.headers(false),
	})
	if err != nil {
		return nil, fmt.Errorf("custd: %s failed: %w", label, err)
	}
	metadata := ResponseMetadata{RequestID: resp.Header.Get(requestIDHeader)}
	recordMetadata(ctx, metadata.RequestID)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		body, readErr := readResponseBody(resp.Body)
		if readErr != nil {
			return nil, fmt.Errorf("custd: read %s response: %w", label, readErr)
		}
		return nil, c.client.checkStatus(resp.StatusCode, body)
	}
	return &adminDownload{body: resp.Body, header: resp.Header, metadata: metadata}, nil
}

func decodeAdminResponse(body []byte, out any) error {
	if out == nil || len(body) == 0 {
		return nil
	}
	if err := unmarshalResponse(body, out); err != nil {
		return fmt.Errorf("custd: decode admin response: %w", err)
	}
	return nil
}
