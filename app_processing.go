package custd

import (
	"context"
	"fmt"
	"io"
	"net/http"
)

// ProcessingCSVExportRequest configures a formula-safe RFC-4180 CSV export.
type ProcessingCSVExportRequest struct {
	Filename           string           `json:"filename,omitempty"`
	Columns            []string         `json:"columns"`
	Rows               []map[string]any `json:"rows"`
	NeutralizeFormulas bool             `json:"neutralizeFormulas"`
}

// ProcessingCSVExportResult holds the exported CSV bytes and response content type.
type ProcessingCSVExportResult struct {
	ContentType string
	Data        []byte
}

// ListAppProcessingJobs lists recent processing jobs for one organisation.
func (c *AuthProjectAdminClient) ListAppProcessingJobs(
	ctx context.Context, slug, organisationID string,
) (*AppProcessingJobList, error) {
	return c.ListAppProcessingJobsPage(ctx, slug, AppProcessingListJobsOptions{OrganisationID: organisationID})
}

// ExportProcessingCSV exports rows as RFC-4180 CSV with optional formula neutralization.
func (c *AuthProjectAdminClient) ExportProcessingCSV(
	ctx context.Context,
	environmentID string,
	organisationID string,
	req ProcessingCSVExportRequest,
	options AuthProjectRequestOptions,
) (*ProcessingCSVExportResult, error) {
	file, err := c.admin.client.openDownload(ctx, apiCall{
		surface: adminSurface,
		method:  http.MethodPost,
		path:    "/api/v1/processing/environments/{environmentId}/organisations/{organisationId}/exports/csv",
		values:  []string{environmentID, organisationID},
		headers: options.headers(),
		body:    req,
	}, "processing csv export")
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.body.Close() }()
	data, readErr := io.ReadAll(file.body)
	if readErr != nil {
		return nil, fmt.Errorf("custd: read processing csv export: %w", readErr)
	}
	return &ProcessingCSVExportResult{
		ContentType: file.header.Get("Content-Type"),
		Data:        data,
	}, nil
}
