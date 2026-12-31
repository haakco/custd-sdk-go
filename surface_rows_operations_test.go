package custd

import (
	"context"
	"io"
)

var operationsSurfaceRows = []surfaceRow{
	{
		id:   "admin-api PUT /api/v1/admin/auth-projects/{projectId}/environments/{environmentId}/domain/image-override",
		path: "/api/v1/admin/auth-projects/a1/environments/a2/domain/image-override",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.SetDomainImageOverride(context.Background(), "a1", "a2", AuthDomainImageOverrideSetRequest{}, AuthProjectRequestOptions{IdempotencyKey: "k1"})
			return err
		},
	},
	{
		id:   "admin-api DELETE /api/v1/admin/auth-projects/{projectId}/environments/{environmentId}/domain/image-override",
		path: "/api/v1/admin/auth-projects/a1/environments/a2/domain/image-override",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.ClearDomainImageOverride(context.Background(), "a1", "a2", AuthProjectRequestOptions{IdempotencyKey: "k1"})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/auth-projects/{projectId}/environments/{environmentId}/domain/mint",
		path: "/api/v1/admin/auth-projects/a1/environments/a2/domain/mint",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.MintDomain(context.Background(), "a1", "a2", MintAuthDomainRequest{Label: "acme"}, AuthProjectRequestOptions{IdempotencyKey: "k1"})
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/auth-projects/{projectId}/environments/{environmentId}/app-links",
		path: "/api/v1/admin/auth-projects/a1/environments/a2/app-links",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.ListAppLinks(context.Background(), "a1", "a2", AuthProjectRequestOptions{IdempotencyKey: "k1"})
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/apps/{slug}/deploy-credentials",
		path: "/api/v1/admin/apps/a1/deploy-credentials",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.ListAppDeployCredentials(context.Background(), "a1", AuthProjectRequestOptions{IdempotencyKey: "k1"})
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/apps/{slug}/purchase-handoff-credentials",
		path: "/api/v1/admin/apps/a1/purchase-handoff-credentials",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.ListPurchaseHandoffCredentials(context.Background(), "a1", AuthProjectRequestOptions{IdempotencyKey: "k1"})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/apps/{slug}/pause",
		path: "/api/v1/admin/apps/a1/pause",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.PauseApp(context.Background(), "a1", AuthProjectRequestOptions{IdempotencyKey: "k1"})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/apps/{slug}/resume",
		path: "/api/v1/admin/apps/a1/resume",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.ResumeApp(context.Background(), "a1", AuthProjectRequestOptions{IdempotencyKey: "k1"})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/apps/{slug}/repair",
		path: "/api/v1/admin/apps/a1/repair",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.RepairApp(context.Background(), "a1", AuthProjectRequestOptions{IdempotencyKey: "k1"})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/apps/{slug}/sign-in",
		path: "/api/v1/admin/apps/a1/sign-in",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.SetAppSignIn(context.Background(), "a1", AppSignInRequest{}, AuthProjectRequestOptions{IdempotencyKey: "k1"})
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/tenants/{slug}/login-address-limit",
		path: "/api/v1/admin/tenants/a1/login-address-limit",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Tenants.GetLoginAddressLimit(context.Background(), "a1")
			return err
		},
	},
	{
		id:   "admin-api PUT /api/v1/admin/tenants/{slug}/login-address-limit",
		path: "/api/v1/admin/tenants/a1/login-address-limit",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Tenants.UpdateLoginAddressLimit(context.Background(), "a1", LoginAddressLimitUpdateRequest{Limit: 3})
			return err
		},
	},
	{
		id:   "admin-api PUT /api/v1/admin/tenants/{slug}/metric-series-limit",
		path: "/api/v1/admin/tenants/a1/metric-series-limit",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Tenants.UpdateMetricSeriesLimit(context.Background(), "a1", MetricSeriesLimitUpdateRequest{Limit: 50000})
			return err
		},
	},
	{
		id:   "admin-api PUT /api/v1/admin/tenants/{slug}/storage-limit",
		path: "/api/v1/admin/tenants/a1/storage-limit",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Tenants.SetStorageLimit(context.Background(), "a1", StorageLimitUpdateRequest{})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/oauth-clients/{clientId}/replace-unknown-secret",
		path: "/api/v1/admin/oauth-clients/a1/replace-unknown-secret",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.OAuthClients.ReplaceUnknownSecret(context.Background(), "a1", OAuthClientRequestOptions{IdempotencyKey: "k1"})
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/privacy/consent",
		path: "/api/v1/admin/privacy/consent",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Privacy.ListConsent(context.Background(), "", "a1")
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/privacy/consent",
		path: "/api/v1/admin/privacy/consent",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Privacy.RecordConsent(context.Background(), PrivacyConsentRecordRequest{})
			return err
		},
	},
	{
		id:   "admin-api DELETE /api/v1/admin/privacy/consent/{subjectId}",
		path: "/api/v1/admin/privacy/consent/a1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Privacy.DeleteConsent(context.Background(), "", "a1", "a2", "a3")
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/storage/alerts/{tenantSlug}/events",
		path: "/api/v1/admin/storage/alerts/a1/events",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.StorageAlerts.ListEvents(context.Background(), "a1")
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/time-plans/runs/{runUuid}/predictions",
		path: "/api/v1/admin/time-plans/runs/a1/predictions",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.TimePlans.ListRunPredictions(context.Background(), "", "a1", 5)
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/storage-usage",
		path: "/api/v1/admin/storage-usage",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Usage.ListStorageUsage(context.Background())
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/producer-provisioning/{clientId}",
		path: "/api/v1/producer-provisioning/a1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Provisioning.Producers.Get(context.Background(), "a1")
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/data-spaces/site-checks",
		path: "/api/v1/data-spaces/site-checks",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Provisioning.DataSpaces.SiteChecks(context.Background(), "p1", "c1", 50)
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/data-spaces/usage",
		path: "/api/v1/data-spaces/usage",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Provisioning.DataSpaces.Usage(context.Background(), "p1")
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/event-categories",
		path: "/api/v1/admin/event-categories",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.EventTypes.ListCategories(context.Background())
			return err
		},
	},
	{
		id:   "admin-api PATCH /api/v1/admin/event-categories/{slug}",
		path: "/api/v1/admin/event-categories/a1",
		call: func(e *surfaceEnv) error {
			return e.client.Admin.EventTypes.UpdateCategory(context.Background(), "a1", EventCategoryConfigUpdateRequest{})
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/event-types",
		path: "/api/v1/admin/event-types",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.EventTypes.List(context.Background())
			return err
		},
	},
	{
		id:   "admin-api PATCH /api/v1/admin/event-types/{slug}",
		path: "/api/v1/admin/event-types/a1",
		call: func(e *surfaceEnv) error {
			return e.client.Admin.EventTypes.Update(context.Background(), "a1", EventTypeConfigUpdateRequest{})
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/ingest/claims/{tenantSlug}",
		path: "/api/v1/admin/ingest/claims/a1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.IngestClaims.List(context.Background(), "a1", 5)
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/ingest/claims/{tenantSlug}/{objectUuid}/retry",
		path: "/api/v1/admin/ingest/claims/a1/a2/retry",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.IngestClaims.Retry(context.Background(), "a1", "a2")
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/ingest/claims/{tenantSlug}/{objectUuid}/terminal",
		path: "/api/v1/admin/ingest/claims/a1/a2/terminal",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.IngestClaims.MarkTerminal(context.Background(), "a1", "a2", IngestClaimTerminalRequest{})
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/rls/status",
		path: "/api/v1/admin/rls/status",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.RLS.Status(context.Background())
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/rls/reconciliation-plans",
		path: "/api/v1/admin/rls/reconciliation-plans",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.RLS.CreatePlan(context.Background(), RLSPlanRequest{}, "reconcile-key")
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/rls/reconciliation-plans/{planUuid}/execute",
		path: "/api/v1/admin/rls/reconciliation-plans/a1/execute",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.RLS.ExecutePlan(context.Background(), "a1", RLSExecuteRequest{}, "k1")
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/rls/reconciliation-plans/{planUuid}/proof",
		path: "/api/v1/admin/rls/reconciliation-plans/a1/proof",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.RLS.GetPlanProof(context.Background(), "a1")
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/error-issues",
		path: "/api/v1/error-issues",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ErrorIssues.List(context.Background(), ErrorIssueListOptions{SiteUUID: "a1", AppEnvironmentID: "a5", State: "a2", CodePath: "a6", CodeFunction: "a7", TraceID: "a8", Sort: "a3", Limit: 5, Cursor: "a4"})
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/error-issues/{issueUuid}",
		path: "/api/v1/error-issues/a1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ErrorIssues.Get(context.Background(), "", "a1")
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/error-issues/{issueUuid}/state",
		path: "/api/v1/error-issues/a1/state",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ErrorIssues.SetState(context.Background(), "", "a1", ErrorIssueStateRequest{})
			return err
		},
	},
	{
		id:   "admin-api PUT /api/v1/sites/{siteUuid}/app-environment",
		path: "/api/v1/sites/a1/app-environment",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Sites.SetAppEnvironment(context.Background(), "", "a1", SiteAppEnvironmentLinkRequest{})
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/sites/app-link-suggestions",
		path: "/api/v1/sites/app-link-suggestions",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Sites.ListAppLinkSuggestions(context.Background(), "")
			return err
		},
	},
	{
		id:   "admin-api PUT /api/v1/sites/{siteUuid}/error-message-capture",
		path: "/api/v1/sites/a1/error-message-capture",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Sites.SetErrorMessageCapture(context.Background(), "", "a1", ErrorMessageCaptureRequest{})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/environments/{environmentId}/server-error-site",
		path: "/api/v1/admin/environments/a1/server-error-site",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ErrorIssues.EnsureEnvironmentServerErrorSite(context.Background(), "", "a1")
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/environments/{environmentId}/server-credentials/{clientId}/replace",
		path: "/api/v1/admin/environments/a1/server-credentials/c1/replace",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.ReplaceEnvironmentServerCredential(context.Background(), "a1", "c1", AuthProjectRequestOptions{})
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/sites/{siteUuid}/mobile-error-keys",
		path: "/api/v1/sites/a1/mobile-error-keys",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Sites.ListMobileErrorKeys(context.Background(), "", "a1")
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/sites/{siteUuid}/mobile-error-keys",
		path: "/api/v1/sites/a1/mobile-error-keys",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Sites.CreateMobileErrorKey(context.Background(), "", "a1", CreateMobileErrorKeyRequest{Name: "ios"})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/sites/{siteUuid}/mobile-error-keys/{keyUuid}/rotate",
		path: "/api/v1/sites/a1/mobile-error-keys/k1/rotate",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Sites.RotateMobileErrorKey(context.Background(), "", "a1", "k1", RotateMobileErrorKeyRequest{})
			return err
		},
	},
	{
		id:   "admin-api PUT /api/v1/sites/{siteUuid}/mobile-error-keys/{keyUuid}/enabled",
		path: "/api/v1/sites/a1/mobile-error-keys/k1/enabled",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Sites.SetMobileErrorKeyEnabled(context.Background(), "", "a1", "k1", SetMobileErrorKeyEnabledRequest{Enabled: new(false)})
			return err
		},
	},
	{
		id:   "admin-api DELETE /api/v1/sites/{siteUuid}/mobile-error-keys/{keyUuid}",
		path: "/api/v1/sites/a1/mobile-error-keys/k1",
		call: func(e *surfaceEnv) error {
			return e.client.Admin.Sites.RevokeMobileErrorKey(context.Background(), "", "a1", "k1")
		},
	},
	{
		id:   "admin-api GET /api/v1/sites/{siteUuid}/trace-keys",
		path: "/api/v1/sites/a1/trace-keys",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Sites.ListTraceKeys(context.Background(), "", "a1")
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/sites/{siteUuid}/trace-keys",
		path: "/api/v1/sites/a1/trace-keys",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Sites.CreateTraceKey(context.Background(), "", "a1", TraceKeyCreateRequest{Signals: []TraceKeyCreateRequestSignals{TraceKeyCreateRequestSignalsMetrics}})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/sites/{siteUuid}/trace-keys/{keyUuid}/rotate",
		path: "/api/v1/sites/a1/trace-keys/k1/rotate",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Sites.RotateTraceKey(context.Background(), "", "a1", "k1", TraceKeyRotateRequest{})
			return err
		},
	},
	{
		id:   "admin-api PUT /api/v1/sites/{siteUuid}/trace-keys/{keyUuid}/enabled",
		path: "/api/v1/sites/a1/trace-keys/k1/enabled",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Sites.SetTraceKeyEnabled(context.Background(), "", "a1", "k1", TraceKeyEnabledRequest{Enabled: new(false)})
			return err
		},
	},
	{
		id:   "admin-api DELETE /api/v1/sites/{siteUuid}/trace-keys/{keyUuid}",
		path: "/api/v1/sites/a1/trace-keys/k1",
		call: func(e *surfaceEnv) error {
			return e.client.Admin.Sites.RevokeTraceKey(context.Background(), "", "a1", "k1")
		},
	},
	{
		id:   "admin-api PUT /api/v1/sites/{siteUuid}/mobile-error-intake",
		path: "/api/v1/sites/a1/mobile-error-intake",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Sites.SetMobileErrorIntakeEnabled(context.Background(), "", "a1", SetMobileErrorIntakeEnabledRequest{Enabled: new(true)})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/environments/{environmentId}/server-error-site/rotate-key",
		path: "/api/v1/admin/environments/a1/server-error-site/rotate-key",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ErrorIssues.RotateEnvironmentServerErrorSiteKey(context.Background(), "", "a1")
			return err
		},
	},
	{
		id:   "admin-api PUT /api/v1/admin/environments/{environmentId}/server-error-site/enabled",
		path: "/api/v1/admin/environments/a1/server-error-site/enabled",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ErrorIssues.SetEnvironmentServerErrorSiteEnabled(context.Background(), "", "a1", ServerErrorSiteEnabledRequest{})
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/environments/{environmentId}/alert-recipients",
		path: "/api/v1/admin/environments/a1/alert-recipients",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ErrorIssues.GetEnvironmentAlertRecipients(context.Background(), "", "a1")
			return err
		},
	},
	{
		id:   "admin-api PUT /api/v1/admin/environments/{environmentId}/alert-recipients",
		path: "/api/v1/admin/environments/a1/alert-recipients",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ErrorIssues.SetEnvironmentAlertRecipients(context.Background(), "", "a1", AdminSiteAlertDestinationRequest{})
			return err
		},
	},
	{
		id:   "admin-api PUT /api/v1/admin/environments/{environmentId}/error-message-capture",
		path: "/api/v1/admin/environments/a1/error-message-capture",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ErrorIssues.SetEnvironmentErrorMessageCapture(context.Background(), "", "a1", ErrorMessageCaptureRequest{})
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/error-sourcemaps",
		path: "/api/v1/error-sourcemaps",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ErrorIssues.ListSourceMaps(context.Background(), ErrorSourceMapListOptions{SiteUUID: "a1", ReleaseName: "r1"})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/error-sourcemaps",
		path: "/api/v1/error-sourcemaps",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ErrorIssues.UploadSourceMap(context.Background(), "", ErrorSourceMapUploadRequest{})
			return err
		},
	},
	{
		id:   "admin-api DELETE /api/v1/error-sourcemaps/{sourceMapUuid}",
		path: "/api/v1/error-sourcemaps/a1",
		call: func(e *surfaceEnv) error {
			return e.client.Admin.ErrorIssues.DeleteSourceMap(context.Background(), "", "a1")
		},
	},
	{
		id:   "admin-api DELETE /api/v1/error-sourcemaps/releases",
		path: "/api/v1/error-sourcemaps/releases",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ErrorIssues.DeleteSourceMapsByRelease(context.Background(), ErrorSourceMapReleaseDeleteOptions{SiteUUID: "a1", ReleaseName: "r1"})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/releases/commits",
		path: "/api/v1/releases/commits",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ErrorIssues.UpsertReleaseCommit(context.Background(), "", ReleaseCommitRequest{})
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/error-issues/exports",
		path: "/api/v1/error-issues/exports",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ErrorIssues.ListExports(context.Background(), "")
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/error-issues/exports",
		path: "/api/v1/error-issues/exports",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ErrorIssues.CreateExport(context.Background(), "", ErrorIssueExportRequest{Format: ErrorIssueExportFormatJSON})
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/error-issues/exports/{exportUuid}",
		path: "/api/v1/error-issues/exports/a1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ErrorIssues.GetExport(context.Background(), "", "a1")
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/error-issues/exports/{exportUuid}/download",
		path: "/api/v1/error-issues/exports/a1/download",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ErrorIssues.DownloadExport(context.Background(), "", "a1", io.Discard)
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/sites/{siteUuid}/config",
		path: "/api/v1/sites/a1/config",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Sites.GetPublicConfig(context.Background(), "a1")
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/managed-audit/provision",
		path: "/api/v1/managed-audit/provision",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ManagedAudit.ProvisionProducer(context.Background(), ProducerProvisionRequest{})
			return err
		},
	},

	{
		id:   "admin-api GET /api/v1/admin/bootstrap",
		path: "/api/v1/admin/bootstrap",
		call: func(e *surfaceEnv) error {
			_, _, err := NewPreparedDataClient(e.client.Admin).GetClientBootstrap(context.Background())
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/bootstrap",
		path: "/api/v1/admin/bootstrap",
		call: func(e *surfaceEnv) error {
			_, _, err := NewPreparedDataClient(e.client.Admin).SubmitClientBootstrap(context.Background(), PreparedDataBootstrapSubmitRequest{})
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/account/help/tickets",
		path: "/api/v1/account/help/tickets",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ListAccountHelpTickets(context.Background(), ListAccountHelpTicketsOptions{Status: "resolved", Limit: 5, Cursor: "c1"})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/account/help/tickets",
		path: "/api/v1/account/help/tickets",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.OpenAccountHelpTicket(context.Background(), OpenAccountHelpTicketRequest{}, "")
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/account/help/tickets/{ticketUuid}",
		path: "/api/v1/account/help/tickets/t1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.GetAccountHelpTicket(context.Background(), "t1")
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/account/help/tickets/{ticketUuid}/messages",
		path: "/api/v1/account/help/tickets/t1/messages",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ReplyAccountHelpTicket(context.Background(), "t1", ReplyAccountHelpTicketRequest{}, "")
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/account/help/tickets/{ticketUuid}/resolve",
		path: "/api/v1/account/help/tickets/t1/resolve",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ResolveAccountHelpTicket(context.Background(), "t1")
			return err
		},
	},
	{
		id:   "admin-api PUT /api/v1/account/help/tickets/{ticketUuid}/read",
		path: "/api/v1/account/help/tickets/t1/read",
		call: func(e *surfaceEnv) error {
			return e.client.Admin.MarkAccountHelpTicketRead(context.Background(), "t1", MarkAccountHelpTicketReadRequest{})
		},
	},
	{
		id:   "admin-api GET /api/v1/releases/retention-horizon",
		path: "/api/v1/releases/retention-horizon",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ErrorIssues.GetReleaseRetentionHorizon(context.Background(), "acme")
			return err
		},
	},
}
