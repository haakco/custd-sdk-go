package custd

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"time"
)

// UsageDefaultLimit and UsageMaxLimit bound one usage request's row count. The
// service applies the default when the request omits a limit and rejects a
// value outside [1, UsageMaxLimit] before loading anything.
const (
	UsageDefaultLimit = 500
	UsageMaxLimit     = 5000
)

// UsageExport is a streamed usage export.
//
// The export is CSV rather than a JSON document, so the body is a stream the
// caller closes instead of a decoded value.
type UsageExport struct {
	// Body carries the exported rows. The caller closes it.
	Body io.ReadCloser
	// Metadata carries the server's request identifier.
	Metadata ResponseMetadata
}

// Get returns the attributed usage for the token's own tenant. The tenant is
// derived from the credential, so the caller never supplies a company slug.
//
// It is the tenant-facing name for the same route ListCurrentUsage reads.
func (c *UsageAdminClient) Get(ctx context.Context, query UsageQuery) (*UsageReport, error) {
	return c.ListCurrentUsage(ctx, query)
}

// ExportUsage streams the reconciled usage as CSV.
//
// The export is CSV rather than a JSON document, so the body is a stream the
// caller closes instead of a decoded value. The request always asks for the
// CSV format the admin API serves for this route.
func (c *UsageAdminClient) ExportUsage(
	ctx context.Context, companySlug string, query UsageQuery,
) (*UsageExport, error) {
	if err := query.Validate(); err != nil {
		return nil, err
	}
	file, err := c.admin.client.openDownload(ctx, apiCall{
		surface: plainSurface, method: http.MethodGet, path: "/api/v1/admin/usage/export",
		query: url.Values{
			companySlugQueryParameter: queryText(companySlug), "meter": queryText(query.MeterSlug),
			"start": queryText(query.Start), "end": queryText(query.End), "limit": queryInteger(query.Limit),
			"format": {"csv"},
		},
		headers: map[string]string{"Accept": usageExportAccept},
	}, "usage export")
	if err != nil {
		return nil, err
	}
	return &UsageExport{Body: file.body, Metadata: file.metadata}, nil
}

// usageExportAccept asks for the CSV the export route serves while still accepting a problem
// document, so a refusal is readable rather than an unparsed body.
const usageExportAccept = "text/csv, application/problem+json"

// Validate refuses a row limit outside the range and a window that does not start before it ends.
func (q UsageQuery) Validate() error {
	if q.Limit < 0 || q.Limit > UsageMaxLimit {
		return validationErrorf("custd: usage limit must be between 1 and %d", UsageMaxLimit)
	}
	start, startErr := time.Parse(time.RFC3339, q.Start)
	end, endErr := time.Parse(time.RFC3339, q.End)
	if startErr == nil && endErr == nil && !start.Before(end) {
		return validationErrorf("custd: usage start must be before end")
	}
	return nil
}
