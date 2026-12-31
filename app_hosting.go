package custd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"time"
)

// Problem codes app hosting answers with, beyond the generic ones.
const (
	// ProblemCodeRemovalNotConfirmed refuses a removal whose confirmation does not name the
	// project environment it removes; nothing was removed.
	ProblemCodeRemovalNotConfirmed = "removal_not_confirmed"
	// ProblemCodeEnvironmentLimitReached refuses a first declaration past the company's limit.
	ProblemCodeEnvironmentLimitReached = "environment_limit_reached"
	// ProblemCodeInvalidLimit refuses an environment limit outside 0 to 100.
	ProblemCodeInvalidLimit = "invalid_limit"
	// ProblemCodeNoDatabase refuses an export of an app that has no database.
	ProblemCodeNoDatabase = "no_database"
	// ProblemCodeDatabaseExportRefused is Hosting's refusal of an export or download, in its words.
	ProblemCodeDatabaseExportRefused = "database_export_refused"
	// ProblemCodeDatabaseExportNotFound answers a download of an export the app does not have.
	ProblemCodeDatabaseExportNotFound = "database_export_not_found"
	// ProblemCodeLogHistoryRangeTooLong refuses a log-history window longer than six hours.
	ProblemCodeLogHistoryRangeTooLong = "log_history_range_too_long"
	// ProblemCodeLogHistoryTooOld refuses a log-history window older than 30 days.
	ProblemCodeLogHistoryTooOld = "log_history_too_old"
	// ProblemCodeInvalidLogHistoryRange refuses malformed start, end or limit parameters.
	ProblemCodeInvalidLogHistoryRange = "invalid_log_history_range"
	// ProblemCodeInvalidUsageRange refuses a usage range other than the ResourceUsageRange values.
	ProblemCodeInvalidUsageRange = "invalid_usage_range"
	// ProblemCodeInvalidUsageSpeed refuses a live usage speed other than the ResourceUsageSpeed values.
	ProblemCodeInvalidUsageSpeed = "invalid_usage_speed"
	// ProblemCodeDatabaseRestoreNotConfirmed refuses a restore without confirm: true.
	ProblemCodeDatabaseRestoreNotConfirmed = "database_restore_not_confirmed"
	// ProblemCodeDatabaseRestoreRefused is Hosting's refusal of a restore, in its words.
	ProblemCodeDatabaseRestoreRefused = "database_restore_refused"
	// ProblemCodeDatabaseRestoreNotFound answers a read of a restore the app does not have.
	ProblemCodeDatabaseRestoreNotFound = "database_restore_not_found"
	// ProblemCodeNotProvisioned refuses schedule calls before the environment has been provisioned.
	ProblemCodeNotProvisioned = "not_provisioned"
	// ProblemCodeInvalidScheduleKey refuses a malformed scheduled job key.
	ProblemCodeInvalidScheduleKey = "invalid_schedule_key"
	// ProblemCodeInvalidScheduleRun refuses a malformed scheduled job run name.
	ProblemCodeInvalidScheduleRun = "invalid_schedule_run"
	// ProblemCodeHostingConflict answers when an active conflicting run prevents queuing a run.
	ProblemCodeHostingConflict = "hosting_conflict"
	// ProblemCodeNotPerOrgDatabase refuses org-database calls when database.perOrganisation is false.
	ProblemCodeNotPerOrgDatabase = "not_per_organisation_database"
	// ProblemCodeOrgDBNotReady refuses operations before the organisation database is provisioned.
	ProblemCodeOrgDBNotReady = "org_database_not_ready"
	// ProblemCodeConfirmRequired refuses destructive org-database requests without confirm: true.
	ProblemCodeConfirmRequired = "confirm_required"
	// ProblemCodeBucketNotDeclared refuses bucket operations when the environment has no bucket.
	ProblemCodeBucketNotDeclared = "bucket_not_declared"
	// ProblemCodeBucketRestoreNotConfirmed refuses a bucket object restore without confirm: true.
	ProblemCodeBucketRestoreNotConfirmed = "bucket_restore_not_confirmed"
	// ProblemCodeInvalidBucketRestoreRequest refuses a bucket object restore missing key or versionId.
	ProblemCodeInvalidBucketRestoreRequest = "invalid_bucket_restore_request"
	// ProblemCodeBucketObjectNotFound answers when the named object or version does not exist.
	ProblemCodeBucketObjectNotFound = "bucket_object_not_found"
	// ProblemCodeInvalidBucketVersionQuery refuses malformed bucket version listing parameters.
	ProblemCodeInvalidBucketVersionQuery = "invalid_bucket_version_query"
	// ProblemCodeBucketOperationRefused is Hosting's refusal of a bucket object operation.
	ProblemCodeBucketOperationRefused = "bucket_operation_refused"
)

// AppHostingBucket versioning modes and status states.
const (
	AppHostingBucketVersioningStateNotConfigured = "not_configured"
	AppHostingBucketVersioningStatePending       = "pending"
	AppHostingBucketVersioningStateApplied       = "applied"
	AppHostingBucketVersioningStateDegraded      = "degraded"
	AppHostingBucketVersioningStateRefused       = "refused"
)

// Validate refuses a negative limit.
func (q AppHostingBucketVersionQuery) Validate() error {
	if q.Limit < 0 {
		return validationErrorf("custd: app hosting bucket version limit must be positive")
	}
	return nil
}

// Validate refuses a restore that does not name the object and its version.
func (r AppHostingBucketObjectRestoreRequest) Validate() error {
	return errors.Join(requireText("key", r.Key), requireText("versionId", r.VersionID))
}

// AppHostingPrivateAccessExport is a streamed private-access export (CSV or JSON).
type AppHostingPrivateAccessExport struct {
	// Body carries the exported payload. The caller closes it.
	Body io.ReadCloser
	// ContentType carries the server's response content type.
	ContentType string
	// ContentDisposition carries the attachment filename header when sent.
	ContentDisposition string
	// Metadata carries the server's request identifier.
	Metadata ResponseMetadata
}

// ExportAppHostingPrivateAccessHistory sends GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/history/export:
// streams the private-access history as CSV or JSON.
func (c *AppHostingClient) ExportAppHostingPrivateAccessHistory(
	ctx context.Context,
	target AppHostingEnvironment,
	format ExportAppHostingPrivateAccessHistoryFormat,
	since time.Time,
	until time.Time,
) (*AppHostingPrivateAccessExport, error) {
	return c.exportPrivateAccess(ctx, apiCall{
		path:   "/api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/history/export",
		values: []string{target.CompanySlug, target.ProjectEnvironmentUUID},
		query:  url.Values{"format": queryText(format), "since": queryTime(since), "until": queryTime(until)},
	}, "private access history export")
}

// ExportAppHostingPrivateAccessCurrentAccess sends GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/current-access/export:
// streams who has private access now as CSV or JSON.
func (c *AppHostingClient) ExportAppHostingPrivateAccessCurrentAccess(
	ctx context.Context,
	target AppHostingEnvironment,
	format ExportAppHostingPrivateAccessCurrentAccessFormat,
) (*AppHostingPrivateAccessExport, error) {
	return c.exportPrivateAccess(ctx, apiCall{
		path:   "/api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/current-access/export",
		values: []string{target.CompanySlug, target.ProjectEnvironmentUUID},
		query:  url.Values{"format": queryText(format)},
	}, "private access export")
}

// exportPrivateAccess opens an export; the server sends CSV unless the query asks for JSON.
func (c *AppHostingClient) exportPrivateAccess(
	ctx context.Context, call apiCall, name string,
) (*AppHostingPrivateAccessExport, error) {
	call.surface, call.method = appHostingSurface, http.MethodGet
	call.headers = map[string]string{"Accept": "text/csv, application/json, application/problem+json"}
	if call.query.Get("format") == "json" {
		call.headers["Accept"] = "application/json, application/problem+json"
	}
	file, err := c.client.openDownload(ctx, call, name)
	if err != nil {
		return nil, err
	}
	return &AppHostingPrivateAccessExport{
		Body:               file.body,
		ContentType:        file.header.Get("Content-Type"),
		ContentDisposition: file.header.Get("Content-Disposition"),
		Metadata:           file.metadata,
	}, nil
}

// UploadSiteCopyImportFile sends POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies/{siteCopyUuid}/imports/{importUuid}/files:
// uploads one backup file as a multipart form with a single "file" part.
func (c *AppHostingClient) UploadSiteCopyImportFile(
	ctx context.Context,
	target AppHostingEnvironment,
	siteCopyUUID string,
	importUUID string,
	filename string,
	data []byte,
) (*AppHostingSiteCopyImport, error) {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return nil, fmt.Errorf("custd: build site copy import upload: %w", err)
	}
	if _, err := part.Write(data); err != nil {
		return nil, fmt.Errorf("custd: build site copy import upload: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("custd: build site copy import upload: %w", err)
	}
	return callFor[AppHostingSiteCopyImport](ctx, c.client, apiCall{
		surface: appHostingSurface,
		method:  http.MethodPost,
		path:    "/api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies/{siteCopyUuid}/imports/{importUuid}/files",
		values:  []string{target.CompanySlug, target.ProjectEnvironmentUUID, siteCopyUUID, importUUID},
		body:    rawBody{writer.FormDataContentType(), body.Bytes()},
	})
}
