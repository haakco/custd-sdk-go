package custd

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// ErrorIssueExportDownload summarizes a streamed error issue export download.
type ErrorIssueExportDownload struct {
	ContentType string
	ByteSize    int64
	Metadata    ResponseMetadata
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
	file, err := c.admin.client.openDownload(ctx, apiCall{
		surface: adminSurface, method: http.MethodGet, path: "/api/v1/error-issues/exports/{exportUuid}/download",
		actingCompany: true,
		values:        []string{strings.TrimSpace(exportUUID)}, query: url.Values{companySlugQueryParameter: queryText(companySlug)},
	}, "error issue export download")
	if err != nil {
		return nil, err
	}
	written, copyErr := io.Copy(w, file.body)
	if closeErr := file.body.Close(); copyErr == nil && closeErr != nil {
		return nil, fmt.Errorf("custd: close error issue export download: %w", closeErr)
	}
	if copyErr != nil {
		return nil, fmt.Errorf("custd: read error issue export download: %w", copyErr)
	}
	return &ErrorIssueExportDownload{
		ContentType: file.header.Get("Content-Type"),
		ByteSize:    written,
		Metadata:    file.metadata,
	}, nil
}
