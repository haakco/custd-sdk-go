package custd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// CampaignMessageArchiveExport describes the archive that ExportMessageArchives wrote.
type CampaignMessageArchiveExport struct {
	ContentType string
	ByteSize    int64
	Metadata    ResponseMetadata
}

// ExportMessageArchives streams the archived campaign messages into w as JSON lines, one message on each.
// On error w may hold a part of the archive.
func (c *CampaignEmailAdminClient) ExportMessageArchives(
	ctx context.Context, companySlug string, filter CampaignMessageArchiveFilter, w io.Writer,
) (*CampaignMessageArchiveExport, error) {
	if w == nil {
		return nil, validationErrorf("custd: export destination writer is required")
	}
	file, err := c.admin.client.openDownload(ctx, apiCall{
		surface: adminSurface, method: http.MethodGet, path: "/api/v1/campaign-email/archives/{companySlug}/export",
		values: []string{companySlug},
		query:  url.Values{"recipient": queryText(filter.Recipient), "deliveryUuid": queryText(filter.DeliveryUUID)},
	}, "campaign message archive export")
	if err != nil {
		return nil, err
	}
	written, copyErr := io.Copy(w, file.body)
	if err := errors.Join(copyErr, file.body.Close()); err != nil {
		return nil, fmt.Errorf("custd: stream campaign message archive export: %w", err)
	}
	return &CampaignMessageArchiveExport{
		ContentType: file.header.Get("Content-Type"), ByteSize: written, Metadata: file.metadata,
	}, nil
}
