package custd

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// AppClient groups the server-side application APIs behind one facade on
// CustdClient. It is populated by NewClient and FromEnvironment.
type AppClient struct {
	EnvironmentID             string
	Issuer                    string
	ApplicationAudience       string
	ApplicationNativeAudience string
	ErrorWriteKey             string

	Files         *FilesClient
	Notifications *AppNotificationsClient
	Realtime      *AppRealtimeClient
	Processing    *AppProcessingClient
	Audit         *AppAuditClient
	Usage         *AppUsageClient
	Authority     *AppAuthorityClient
	Teams         *AppTeamsClient
	APIKeys       *AppAPIKeysClient
	Entitlements  *AppEntitlementsClient
	FeatureFlags  *AppFeatureFlagsClient
	Inbox         *AppInboxClient
	Webhooks      *AppWebhooksClient
	Jobs          *AppJobsClient
	Search        *AppSearchClient
	Imports       *AppImportsClient
	PDF           *AppPDFClient

	client *CustdClient
}

func newAppClient(c *CustdClient) *AppClient {
	app := &AppClient{
		EnvironmentID:             strings.TrimSpace(c.config.EnvironmentID),
		Issuer:                    strings.TrimSpace(c.config.Issuer),
		ApplicationAudience:       strings.TrimSpace(c.config.ApplicationAudience),
		ApplicationNativeAudience: strings.TrimSpace(c.config.ApplicationNativeAudience),
		ErrorWriteKey:             strings.TrimSpace(c.config.ErrorWriteKey),
		Files:                     c.Files,
		Notifications:             c.AppNotifications,
		client:                    c,
	}
	app.Realtime = &AppRealtimeClient{client: c}
	app.Processing = &AppProcessingClient{client: c}
	app.Audit = &AppAuditClient{client: c, environmentID: app.EnvironmentID}
	app.Usage = &AppUsageClient{client: c, environmentID: app.EnvironmentID}
	app.Authority = &AppAuthorityClient{client: c, environmentID: app.EnvironmentID}
	app.Teams = &AppTeamsClient{client: c, environmentID: app.EnvironmentID}
	app.APIKeys = &AppAPIKeysClient{client: c, environmentID: app.EnvironmentID}
	app.Entitlements = newAppEntitlementsClient(c, app.EnvironmentID)
	app.FeatureFlags = &AppFeatureFlagsClient{client: c, environmentID: app.EnvironmentID}
	app.Inbox = &AppInboxClient{client: c, environmentID: app.EnvironmentID}
	app.Webhooks = &AppWebhooksClient{client: c, environmentID: app.EnvironmentID}
	app.Jobs = &AppJobsClient{client: c, environmentID: app.EnvironmentID}
	app.Search = &AppSearchClient{client: c, environmentID: app.EnvironmentID}
	app.Imports = &AppImportsClient{client: c, environmentID: app.EnvironmentID}
	app.PDF = &AppPDFClient{client: c, environmentID: app.EnvironmentID}
	return app
}

// Verifier builds an ApplicationTokenVerifier using CUSTD_ISSUER,
// CUSTD_APPLICATION_AUDIENCE and CUSTD_ENVIRONMENT_ID configured on the client.
func (a *AppClient) Verifier() (*ApplicationTokenVerifier, error) {
	return a.verifierForAudience(a.ApplicationAudience, envCustdApplicationAudience)
}

// NativeVerifier builds an ApplicationTokenVerifier for the optional native
// application audience (CUSTD_APPLICATION_NATIVE_AUDIENCE).
func (a *AppClient) NativeVerifier() (*ApplicationTokenVerifier, error) {
	return a.verifierForAudience(a.ApplicationNativeAudience, envCustdApplicationNativeAudience)
}

func (a *AppClient) verifierForAudience(audience, audienceEnvName string) (*ApplicationTokenVerifier, error) {
	var missing []string
	if a.Issuer == "" {
		missing = append(missing, envCustdIssuer)
	}
	if audience == "" {
		missing = append(missing, audienceEnvName)
	}
	if a.EnvironmentID == "" {
		missing = append(missing, envCustdEnvironmentID)
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("custd: app verifier requires %s", strings.Join(missing, ", "))
	}

	var httpClient *http.Client
	if a.client != nil && a.client.config.HTTPClient != nil {
		if existing, ok := a.client.config.HTTPClient.(*http.Client); ok {
			httpClient = existing
		} else {
			httpClient = &http.Client{
				Timeout:   applicationKeysFetchTimeout,
				Transport: doerRoundTripper{doer: a.client.config.HTTPClient},
			}
		}
	}

	return NewApplicationTokenVerifier(ApplicationTokenVerifierConfig{
		Issuer:        a.Issuer,
		Audience:      audience,
		EnvironmentID: a.EnvironmentID,
		HTTPClient:    httpClient,
	})
}

type doerRoundTripper struct {
	doer HTTPDoer
}

func (rt doerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return rt.doer.Do(req)
}

// AppRealtimeClient exposes live-update publish, grant, and status calls for an app.
type AppRealtimeClient struct {
	client *CustdClient
}

// PublishChanges publishes a batch of channel revision changes.
func (c *AppRealtimeClient) PublishChanges(
	ctx context.Context, slug string, batch AppRealtimePublishBatch,
) (*AppRealtimePublishResult, error) {
	return c.client.Admin.AuthProjects.PublishAppRealtimeChanges(ctx, slug, batch)
}

// CreateGrant mints a short-lived listen-only grant for up to 16 channels.
func (c *AppRealtimeClient) CreateGrant(
	ctx context.Context, slug string, request AppRealtimeGrantRequest,
) (*AppRealtimeGrant, error) {
	return c.client.Admin.AuthProjects.CreateAppRealtimeGrant(ctx, slug, request)
}

// GetStatus reads visible realtime live-update state for an app.
func (c *AppRealtimeClient) GetStatus(
	ctx context.Context, slug string, options ...AuthProjectRequestOptions,
) (*AppRealtimeStatus, error) {
	return c.client.Admin.AuthProjects.GetAppRealtimeStatus(ctx, slug, options...)
}

// AppProcessingClient exposes document/asset processing calls for an app.
type AppProcessingClient struct {
	client *CustdClient
}

// CreateJob enqueues an asset processing job.
func (c *AppProcessingClient) CreateJob(
	ctx context.Context, slug string, req AppProcessingCreateJobRequest,
) (*AppProcessingJob, error) {
	return c.client.Admin.AuthProjects.CreateAppProcessingJob(ctx, slug, req)
}

// ListJobs lists recent processing jobs for one organisation.
func (c *AppProcessingClient) ListJobs(
	ctx context.Context, slug, organisationID string,
) (*AppProcessingJobList, error) {
	return c.client.Admin.AuthProjects.ListAppProcessingJobs(ctx, slug, organisationID)
}

// ListJobsPage lists processing jobs with pagination filters.
func (c *AppProcessingClient) ListJobsPage(
	ctx context.Context, slug string, query AppProcessingListJobsOptions,
) (*AppProcessingJobList, error) {
	return c.client.Admin.AuthProjects.ListAppProcessingJobsPage(ctx, slug, query)
}

// GetJob gets one processing job.
func (c *AppProcessingClient) GetJob(
	ctx context.Context, slug, jobID, organisationID string,
) (*AppProcessingJob, error) {
	return c.client.Admin.AuthProjects.GetAppProcessingJob(ctx, slug, jobID, organisationID)
}

// GetStatus reads processing worker status for an app.
func (c *AppProcessingClient) GetStatus(ctx context.Context, slug string) (*AppProcessingStatus, error) {
	return c.client.Admin.AuthProjects.GetAppProcessingStatus(ctx, slug)
}

// MergeCandidates records a split-selection candidate merge.
func (c *AppProcessingClient) MergeCandidates(
	ctx context.Context, slug string, req AppProcessingMergeCandidatesRequest,
) (*AppProcessingJob, error) {
	return c.client.Admin.AuthProjects.MergeAppProcessingCandidates(ctx, slug, req)
}

// GetConfig gets app processing configuration.
func (c *AppProcessingClient) GetConfig(ctx context.Context, slug string) (*AppProcessingConfig, error) {
	return c.client.Admin.AuthProjects.GetAppProcessingConfig(ctx, slug)
}

// UpdateConfig updates app processing configuration.
func (c *AppProcessingClient) UpdateConfig(
	ctx context.Context, slug string, req AppProcessingUpdateConfigRequest,
) (*AppProcessingConfig, error) {
	return c.client.Admin.AuthProjects.UpdateAppProcessingConfig(ctx, slug, req)
}

// GetUsage reads monthly processing usage.
func (c *AppProcessingClient) GetUsage(
	ctx context.Context, slug string, query ...AppProcessingUsageOptions,
) (*AppProcessingUsage, error) {
	return c.client.Admin.AuthProjects.GetAppProcessingUsage(ctx, slug, query...)
}

// AppAuditClient records and reads application audit events.
type AppAuditClient struct {
	client        *CustdClient
	environmentID string
}

// RecordEvents records a batch of application audit events by app slug.
func (c *AppAuditClient) RecordEvents(
	ctx context.Context, slug string, batch AppAuditEventBatch,
) (*AppWriteResult, error) {
	return c.client.Admin.AuthProjects.RecordAppAuditEvents(ctx, slug, batch)
}

// RecordEnvironmentEvents records a batch of audit events for the client's configured environment.
func (c *AppAuditClient) RecordEnvironmentEvents(
	ctx context.Context, batch AppAuditEventBatch,
) (*AppWriteResult, error) {
	return c.RecordEventsForEnvironment(ctx, c.environmentID, batch)
}

// RecordEventsForEnvironment records a batch of audit events for an explicit environment ID.
func (c *AppAuditClient) RecordEventsForEnvironment(
	ctx context.Context, environmentID string, batch AppAuditEventBatch,
) (*AppWriteResult, error) {
	envID := strings.TrimSpace(environmentID)
	if envID == "" {
		return nil, validationErrorf("custd: environment ID is required for environment audit events")
	}
	return c.client.Admin.AuthProjects.RecordEnvironmentAuditEvents(ctx, envID, batch)
}

// ListEvents lists audit events visible to the caller.
func (c *AppAuditClient) ListEvents(ctx context.Context, query AuditListOptions) (*AuditListResponse, error) {
	return c.client.Admin.Audit.ListEvents(ctx, query)
}

// GetEvent gets a single audit event by UUID.
func (c *AppAuditClient) GetEvent(
	ctx context.Context, eventID string, query ...AuditListOptions,
) (*AuditEvent, error) {
	return c.client.Admin.Audit.GetEvent(ctx, eventID, query...)
}

// ListOrgEvents lists organisation-scoped audit events in the configured environment.
func (c *AppAuditClient) ListOrgEvents(
	ctx context.Context, organisationID, actorSubject, action, resourceType string, limit int64,
) (*OrgAuditListResponse, error) {
	envID, err := requireEnvID(c.environmentID, "org audit events")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.ListEnvironmentOrgAuditEvents(
		ctx, envID, organisationID, actorSubject, action, resourceType, limit, AuthProjectRequestOptions{},
	)
}

// AppUsageClient records and reads application usage facts.
type AppUsageClient struct {
	client        *CustdClient
	environmentID string
}

// Record sends a batch of application usage facts by app slug.
func (c *AppUsageClient) Record(
	ctx context.Context, slug string, batch AppUsageBatch,
) (*AppWriteResult, error) {
	return c.client.Admin.AuthProjects.RecordAppUsage(ctx, slug, batch)
}

// RecordEnvironment sends a batch of usage facts for the client's configured environment.
func (c *AppUsageClient) RecordEnvironment(
	ctx context.Context, batch AppUsageBatch,
) (*AppWriteResult, error) {
	return c.RecordForEnvironment(ctx, c.environmentID, batch)
}

// RecordForEnvironment sends a batch of usage facts for an explicit environment ID.
func (c *AppUsageClient) RecordForEnvironment(
	ctx context.Context, environmentID string, batch AppUsageBatch,
) (*AppWriteResult, error) {
	envID := strings.TrimSpace(environmentID)
	if envID == "" {
		return nil, validationErrorf("custd: environment ID is required for environment usage")
	}
	return c.client.Admin.AuthProjects.RecordEnvironmentUsage(ctx, envID, batch)
}

// Get reads attributed usage for the caller's tenant.
func (c *AppUsageClient) Get(ctx context.Context, query UsageQuery) (*UsageReport, error) {
	return c.client.Admin.Usage.Get(ctx, query)
}

// AppAuthorityClient checks live application token and principal authority.
type AppAuthorityClient struct {
	client        *CustdClient
	environmentID string
}

// CheckToken checks live authority using only the supplied application access token.
func (c *AppAuthorityClient) CheckToken(
	ctx context.Context, req ApplicationAuthorityRequest,
) (ApplicationAuthorityDecision, error) {
	return c.client.CheckApplicationAuthority(ctx, req)
}

// CheckPrincipal checks a principal's authority in an app by app slug.
func (c *AppAuthorityClient) CheckPrincipal(
	ctx context.Context, slug string, req AppPrincipalAuthorityRequest,
) (*AppPrincipalAuthorityDecision, error) {
	return c.client.Admin.AuthProjects.CheckAppPrincipalAuthority(ctx, slug, req)
}

// CheckEnvironmentPrincipal checks a principal's authority in the client's configured
// environment via POST /api/v1/admin/environments/{environmentId}/principal-authority.
func (c *AppAuthorityClient) CheckEnvironmentPrincipal(
	ctx context.Context, req AppPrincipalAuthorityRequest,
) (*AppPrincipalAuthorityDecision, error) {
	return c.CheckPrincipalForEnvironment(ctx, c.environmentID, req)
}

// CheckPrincipalForEnvironment checks a principal's authority in an explicit environment ID
// via POST /api/v1/admin/environments/{environmentId}/principal-authority.
func (c *AppAuthorityClient) CheckPrincipalForEnvironment(
	ctx context.Context, environmentID string, req AppPrincipalAuthorityRequest,
) (*AppPrincipalAuthorityDecision, error) {
	envID := strings.TrimSpace(environmentID)
	if envID == "" {
		return nil, validationErrorf("custd: environment ID is required for environment principal authority check")
	}
	return c.client.Admin.AuthProjects.CheckEnvironmentPrincipalAuthority(ctx, envID, req)
}
