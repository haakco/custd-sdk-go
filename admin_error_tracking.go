package custd

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// SiteAppEnvironmentLinkRequest links a site to an app environment, or unlinks it when EnvironmentID is nil.
type SiteAppEnvironmentLinkRequest struct {
	EnvironmentID *string `json:"environmentId"`
}

// SiteAppLinkCandidate describes one candidate app environment match for an unlinked site.
type SiteAppLinkCandidate struct {
	AppName         string `json:"appName"`
	AppSlug         string `json:"appSlug"`
	EnvironmentID   string `json:"environmentId"`
	EnvironmentName string `json:"environmentName"`
	EnvironmentSlug string `json:"environmentSlug"`
	Reason          string `json:"reason"`
	Score           int64  `json:"score"`
}

// SiteAppLinkSuggestion lists candidate app environments for one site.
type SiteAppLinkSuggestion struct {
	Candidates  []SiteAppLinkCandidate `json:"candidates"`
	Environment string                 `json:"environment"`
	SiteName    string                 `json:"siteName"`
	SiteUUID    string                 `json:"siteUuid"`
}

// SiteAppLinkSuggestionsResponse wraps all site-to-app-environment link suggestions.
type SiteAppLinkSuggestionsResponse struct {
	Suggestions []SiteAppLinkSuggestion `json:"suggestions"`
}

// ErrorMessageCaptureRequest toggles error message capture on a site or across an environment.
type ErrorMessageCaptureRequest struct {
	Enabled bool `json:"enabled"`
}

// EnvironmentServerErrorSite describes the managed server error site for an app environment.
// WriteKey is returned only when newly created.
type EnvironmentServerErrorSite struct {
	Created bool `json:"created"`
	// Synced reports whether the app received the returned WriteKey. If not, set it there yourself.
	Synced   bool      `json:"synced"`
	Site     AdminSite `json:"site"`
	WriteKey string    `json:"writeKey,omitempty"`
}

// ServerErrorSiteKeyResponse is a managed server error site's new write key. Synced reports whether
// the app received it; if not, set it there yourself.
type ServerErrorSiteKeyResponse struct {
	WriteKey string `json:"writeKey"`
	Synced   bool   `json:"synced"`
}

// ServerErrorSiteEnabledRequest enables or disables an environment's managed server error site.
type ServerErrorSiteEnabledRequest struct {
	Enabled bool `json:"enabled"`
}

// EnvironmentAlertDestination lists alert recipients configured for an app environment.
type EnvironmentAlertDestination struct {
	EnvironmentID string        `json:"environmentId"`
	Recipients    []AlertMember `json:"recipients"`
}

// EnvironmentAlertRecipientsRequest replaces alert recipients for an app environment.
type EnvironmentAlertRecipientsRequest struct {
	MemberUUIDs []string `json:"memberUuids"`
}

// EnvironmentErrorMessageCaptureResponse reports how many sites in the environment were updated.
type EnvironmentErrorMessageCaptureResponse struct {
	UpdatedCount int64 `json:"updatedCount"`
}

// ErrorSourceMapListOptions filters uploaded source maps.
type ErrorSourceMapListOptions struct {
	CompanySlug string
	SiteUUID    string
	ReleaseName string
}

// ErrorSourceMapSummary describes one stored source map artifact.
type ErrorSourceMapSummary struct {
	ArtifactPath  string    `json:"artifactPath"`
	ByteSize      int64     `json:"byteSize"`
	ContentSha256 string    `json:"contentSha256"`
	CreatedAt     time.Time `json:"createdAt"`
	ReleaseName   string    `json:"releaseName"`
	SiteUUID      string    `json:"siteUuid"`
	UUID          string    `json:"uuid"`
}

// ErrorSourceMapListResponse wraps stored source map summaries.
type ErrorSourceMapListResponse struct {
	SourceMaps []ErrorSourceMapSummary `json:"sourceMaps"`
	// Truncated is true when more maps match than the newest 200 listed.
	Truncated bool `json:"truncated"`
}

// ErrorSourceMapUploadRequest uploads a source map artifact for a site release.
type ErrorSourceMapUploadRequest struct {
	ArtifactPath string `json:"artifactPath"`
	Content      string `json:"content"`
	ReleaseName  string `json:"releaseName"`
	SiteUUID     string `json:"siteUuid"`
}

// ErrorSourceMapReleaseDeleteOptions identifies all source maps for a site release.
type ErrorSourceMapReleaseDeleteOptions struct {
	CompanySlug string
	SiteUUID    string
	ReleaseName string
}

// ErrorSourceMapReleaseDeleteResponse reports how many source maps were deleted.
type ErrorSourceMapReleaseDeleteResponse struct {
	DeletedCount int64 `json:"deletedCount"`
}

// ReleaseCommitRequest associates a release name with a repository commit SHA.
type ReleaseCommitRequest struct {
	ActiveUntil *time.Time `json:"activeUntil,omitempty"`
	CommitSha   string     `json:"commitSha"`
	ReleaseName string     `json:"releaseName"`
	Repository  string     `json:"repository"`
}

// ReleaseCommitSummary returns the saved release-to-commit association.
type ReleaseCommitSummary struct {
	ActiveUntil *time.Time `json:"activeUntil,omitempty"`
	CommitSha   string     `json:"commitSha"`
	ReleaseName string     `json:"releaseName"`
	Repository  string     `json:"repository"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// ReleaseRetentionHorizon is every active release whose commit index must be retained.
type ReleaseRetentionHorizon struct {
	Releases []ReleaseCommitSummary `json:"releases"`
}

// ErrorIssueExportFormat selects the output format for an error issue export.
type ErrorIssueExportFormat string

const (
	ErrorIssueExportFormatJSON ErrorIssueExportFormat = "json"
	ErrorIssueExportFormatCSV  ErrorIssueExportFormat = "csv"
)

// ErrorIssueExportStatus reports the lifecycle state of an error issue export.
type ErrorIssueExportStatus string

const (
	ErrorIssueExportStatusPending   ErrorIssueExportStatus = "pending"
	ErrorIssueExportStatusCompleted ErrorIssueExportStatus = "completed"
	ErrorIssueExportStatusFailed    ErrorIssueExportStatus = "failed"
)

// ErrorIssueExport describes one asynchronous error issue export job.
type ErrorIssueExport struct {
	AppEnvironmentID string                 `json:"appEnvironmentId,omitempty"`
	CompletedAt      *time.Time             `json:"completedAt,omitempty"`
	CreatedAt        time.Time              `json:"createdAt"`
	ErrorMessage     string                 `json:"errorMessage,omitempty"`
	ExpiresAt        *time.Time             `json:"expiresAt,omitempty"`
	Format           ErrorIssueExportFormat `json:"format"`
	IssueCount       int64                  `json:"issueCount"`
	ObjectKey        string                 `json:"objectKey,omitempty"`
	Status           ErrorIssueExportStatus `json:"status"`
	UUID             string                 `json:"uuid"`
}

// ErrorIssueExportListResponse wraps error issue export jobs for a tenant.
type ErrorIssueExportListResponse struct {
	Exports []ErrorIssueExport `json:"exports"`
}

// ErrorIssueExportRequest starts an error issue export in JSON or CSV format.
type ErrorIssueExportRequest struct {
	AppEnvironmentID string                 `json:"appEnvironmentId,omitempty"`
	Format           ErrorIssueExportFormat `json:"format"`
}

// ErrorIssueExportDownload summarizes a streamed error issue export download.
type ErrorIssueExportDownload struct {
	ContentType string
	ByteSize    int64
	Metadata    ResponseMetadata
}

// SetAppEnvironment links a site to an app environment, or unlinks it when req.EnvironmentID is nil.
func (c *SiteAdminClient) SetAppEnvironment(
	ctx context.Context, companySlug, siteUUID string, req SiteAppEnvironmentLinkRequest,
) (*AdminSite, error) {
	if strings.TrimSpace(siteUUID) == "" {
		return nil, validationErrorf("custd: siteUuid is required")
	}
	var out AdminSite
	path := siteQueryPath("/sites/"+url.PathEscape(strings.TrimSpace(siteUUID))+"/app-environment", url.Values{companySlugQueryParameter: {companySlug}})
	err := c.admin.requestNonAdmin(ctx, http.MethodPut, c.admin.actingCompanyPath(path), req, &out)
	return &out, err
}

// ListAppLinkSuggestions returns suggested app environments for unlinked sites.
func (c *SiteAdminClient) ListAppLinkSuggestions(
	ctx context.Context, companySlug string,
) (*SiteAppLinkSuggestionsResponse, error) {
	var out SiteAppLinkSuggestionsResponse
	path := siteQueryPath("/sites/app-link-suggestions", url.Values{companySlugQueryParameter: {companySlug}})
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, c.admin.actingCompanyPath(path), nil, &out)
	return &out, err
}

// SetErrorMessageCapture enables or disables scrubbed error message capture for a site.
func (c *SiteAdminClient) SetErrorMessageCapture(
	ctx context.Context, companySlug, siteUUID string, req ErrorMessageCaptureRequest,
) (*AdminSite, error) {
	if strings.TrimSpace(siteUUID) == "" {
		return nil, validationErrorf("custd: siteUuid is required")
	}
	var out AdminSite
	path := siteQueryPath("/sites/"+url.PathEscape(strings.TrimSpace(siteUUID))+"/error-message-capture", url.Values{companySlugQueryParameter: {companySlug}})
	err := c.admin.requestNonAdmin(ctx, http.MethodPut, c.admin.actingCompanyPath(path), req, &out)
	return &out, err
}

func errorEnvAdminPath(environmentID, suffix, companySlug string) (string, error) {
	trimmed := strings.TrimSpace(environmentID)
	if trimmed == "" {
		return "", validationErrorf("custd: environmentId is required")
	}
	return siteQueryPath("/environments/"+url.PathEscape(trimmed)+suffix, url.Values{companySlugQueryParameter: {companySlug}}), nil
}

// EnsureEnvironmentServerErrorSite ensures a managed server error site exists for an environment.
func (c *ErrorIssueAdminClient) EnsureEnvironmentServerErrorSite(
	ctx context.Context, companySlug, environmentID string,
) (*EnvironmentServerErrorSite, error) {
	path, err := errorEnvAdminPath(environmentID, "/server-error-site", companySlug)
	if err != nil {
		return nil, err
	}
	var out EnvironmentServerErrorSite
	err = c.admin.request(ctx, http.MethodPost, c.admin.actingCompanyPath(path), nil, &out)
	return &out, err
}

// RotateEnvironmentServerErrorSiteKey rotates the write key of an environment's managed server error site.
func (c *ErrorIssueAdminClient) RotateEnvironmentServerErrorSiteKey(
	ctx context.Context, companySlug, environmentID string,
) (*ServerErrorSiteKeyResponse, error) {
	path, err := errorEnvAdminPath(environmentID, "/server-error-site/rotate-key", companySlug)
	if err != nil {
		return nil, err
	}
	var out ServerErrorSiteKeyResponse
	err = c.admin.request(ctx, http.MethodPost, c.admin.actingCompanyPath(path), nil, &out)
	return &out, err
}

// SetEnvironmentServerErrorSiteEnabled enables or disables an environment's managed server error site.
func (c *ErrorIssueAdminClient) SetEnvironmentServerErrorSiteEnabled(
	ctx context.Context, companySlug, environmentID string, req ServerErrorSiteEnabledRequest,
) (*AdminSite, error) {
	path, err := errorEnvAdminPath(environmentID, "/server-error-site/enabled", companySlug)
	if err != nil {
		return nil, err
	}
	var out AdminSite
	err = c.admin.request(ctx, http.MethodPut, c.admin.actingCompanyPath(path), req, &out)
	return &out, err
}

// GetEnvironmentAlertRecipients returns alert recipients configured for an environment.
func (c *ErrorIssueAdminClient) GetEnvironmentAlertRecipients(
	ctx context.Context, companySlug, environmentID string,
) (*EnvironmentAlertDestination, error) {
	path, err := errorEnvAdminPath(environmentID, "/alert-recipients", companySlug)
	if err != nil {
		return nil, err
	}
	var out EnvironmentAlertDestination
	err = c.admin.request(ctx, http.MethodGet, c.admin.actingCompanyPath(path), nil, &out)
	return &out, err
}

// SetEnvironmentAlertRecipients replaces alert recipients configured for an environment.
func (c *ErrorIssueAdminClient) SetEnvironmentAlertRecipients(
	ctx context.Context, companySlug, environmentID string, req EnvironmentAlertRecipientsRequest,
) (*EnvironmentAlertDestination, error) {
	path, err := errorEnvAdminPath(environmentID, "/alert-recipients", companySlug)
	if err != nil {
		return nil, err
	}
	var out EnvironmentAlertDestination
	err = c.admin.request(ctx, http.MethodPut, c.admin.actingCompanyPath(path), req, &out)
	return &out, err
}

// SetEnvironmentErrorMessageCapture updates error message capture for all sites linked to an environment.
func (c *ErrorIssueAdminClient) SetEnvironmentErrorMessageCapture(
	ctx context.Context, companySlug, environmentID string, req ErrorMessageCaptureRequest,
) (*EnvironmentErrorMessageCaptureResponse, error) {
	path, err := errorEnvAdminPath(environmentID, "/error-message-capture", companySlug)
	if err != nil {
		return nil, err
	}
	var out EnvironmentErrorMessageCaptureResponse
	err = c.admin.request(ctx, http.MethodPut, c.admin.actingCompanyPath(path), req, &out)
	return &out, err
}

// ListSourceMaps lists uploaded source maps matching the given filters.
func (c *ErrorIssueAdminClient) ListSourceMaps(
	ctx context.Context, options ErrorSourceMapListOptions,
) (*ErrorSourceMapListResponse, error) {
	var out ErrorSourceMapListResponse
	path := siteQueryPath("/error-sourcemaps", url.Values{
		companySlugQueryParameter: {options.CompanySlug},
		"siteUuid":                {options.SiteUUID},
		"releaseName":             {options.ReleaseName},
	})
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, c.admin.actingCompanyPath(path), nil, &out)
	return &out, err
}

// UploadSourceMap uploads a source map artifact for a site release.
func (c *ErrorIssueAdminClient) UploadSourceMap(
	ctx context.Context, companySlug string, req ErrorSourceMapUploadRequest,
) (*ErrorSourceMapSummary, error) {
	var out ErrorSourceMapSummary
	path := siteQueryPath("/error-sourcemaps", url.Values{companySlugQueryParameter: {companySlug}})
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, c.admin.actingCompanyPath(path), req, &out)
	return &out, err
}

// DeleteSourceMap removes one uploaded source map artifact.
func (c *ErrorIssueAdminClient) DeleteSourceMap(
	ctx context.Context, companySlug, sourceMapUUID string,
) error {
	if strings.TrimSpace(sourceMapUUID) == "" {
		return validationErrorf("custd: sourceMapUuid is required")
	}
	path := siteQueryPath("/error-sourcemaps/"+url.PathEscape(strings.TrimSpace(sourceMapUUID)), url.Values{companySlugQueryParameter: {companySlug}})
	return c.admin.requestNonAdmin(ctx, http.MethodDelete, c.admin.actingCompanyPath(path), nil, nil)
}

// DeleteSourceMapsByRelease removes all source maps for a site release.
func (c *ErrorIssueAdminClient) DeleteSourceMapsByRelease(
	ctx context.Context, options ErrorSourceMapReleaseDeleteOptions,
) (*ErrorSourceMapReleaseDeleteResponse, error) {
	if strings.TrimSpace(options.SiteUUID) == "" || strings.TrimSpace(options.ReleaseName) == "" {
		return nil, validationErrorf("custd: siteUuid and releaseName are required")
	}
	var out ErrorSourceMapReleaseDeleteResponse
	path := siteQueryPath("/error-sourcemaps/releases", url.Values{
		companySlugQueryParameter: {options.CompanySlug},
		"siteUuid":                {strings.TrimSpace(options.SiteUUID)},
		"releaseName":             {strings.TrimSpace(options.ReleaseName)},
	})
	err := c.admin.requestNonAdmin(ctx, http.MethodDelete, c.admin.actingCompanyPath(path), nil, &out)
	return &out, err
}

// UpsertReleaseCommit records or updates a release-to-commit mapping.
func (c *ErrorIssueAdminClient) UpsertReleaseCommit(
	ctx context.Context, companySlug string, req ReleaseCommitRequest,
) (*ReleaseCommitSummary, error) {
	var out ReleaseCommitSummary
	path := siteQueryPath("/releases/commits", url.Values{companySlugQueryParameter: {companySlug}})
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, c.admin.actingCompanyPath(path), req, &out)
	return &out, err
}

// GetReleaseRetentionHorizon lists the active releases whose commit indexes must be retained.
func (c *ErrorIssueAdminClient) GetReleaseRetentionHorizon(
	ctx context.Context, companySlug string,
) (*ReleaseRetentionHorizon, error) {
	var out ReleaseRetentionHorizon
	path := siteQueryPath("/releases/retention-horizon", url.Values{companySlugQueryParameter: {companySlug}})
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, c.admin.actingCompanyPath(path), nil, &out)
	return &out, err
}

// ListExports lists error issue export jobs for a tenant.
func (c *ErrorIssueAdminClient) ListExports(
	ctx context.Context, companySlug string,
) (*ErrorIssueExportListResponse, error) {
	var out ErrorIssueExportListResponse
	path := siteQueryPath("/error-issues/exports", url.Values{companySlugQueryParameter: {companySlug}})
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, c.admin.actingCompanyPath(path), nil, &out)
	return &out, err
}

// CreateExport starts a new error issue export job.
func (c *ErrorIssueAdminClient) CreateExport(
	ctx context.Context, companySlug string, req ErrorIssueExportRequest,
) (*ErrorIssueExport, error) {
	var out ErrorIssueExport
	path := siteQueryPath("/error-issues/exports", url.Values{companySlugQueryParameter: {companySlug}})
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, c.admin.actingCompanyPath(path), req, &out)
	return &out, err
}

// GetExport fetches the status and metadata of one error issue export job.
func (c *ErrorIssueAdminClient) GetExport(
	ctx context.Context, companySlug, exportUUID string,
) (*ErrorIssueExport, error) {
	if strings.TrimSpace(exportUUID) == "" {
		return nil, validationErrorf("custd: exportUuid is required")
	}
	var out ErrorIssueExport
	path := siteQueryPath("/error-issues/exports/"+url.PathEscape(strings.TrimSpace(exportUUID)), url.Values{companySlugQueryParameter: {companySlug}})
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, c.admin.actingCompanyPath(path), nil, &out)
	return &out, err
}

// DownloadExport streams the completed error issue export body into w.
func (c *ErrorIssueAdminClient) DownloadExport(
	ctx context.Context, companySlug, exportUUID string, w io.Writer,
) (*ErrorIssueExportDownload, error) {
	if strings.TrimSpace(exportUUID) == "" {
		return nil, validationErrorf("custd: exportUuid is required")
	}
	if w == nil {
		return nil, validationErrorf("custd: export destination writer is required")
	}
	path := siteQueryPath("/error-issues/exports/"+url.PathEscape(strings.TrimSpace(exportUUID))+"/download", url.Values{companySlugQueryParameter: {companySlug}})
	download, err := c.admin.openNonAdminDownload(ctx, c.admin.actingCompanyPath(path), "error issue export download")
	if err != nil {
		return nil, err
	}
	written, copyErr := io.Copy(w, download.body)
	if closeErr := download.body.Close(); copyErr == nil && closeErr != nil {
		return nil, fmt.Errorf("custd: close error issue export download: %w", closeErr)
	}
	if copyErr != nil {
		return nil, fmt.Errorf("custd: read error issue export download: %w", copyErr)
	}
	return &ErrorIssueExportDownload{
		ContentType: download.header.Get("Content-Type"),
		ByteSize:    written,
		Metadata:    download.metadata,
	}, nil
}
