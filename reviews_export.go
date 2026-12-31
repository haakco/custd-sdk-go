package custd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// ExportReviews streams the environment's review types, reviews and decisions into w, one JSON object a line, and returns the
// number of bytes written. A reference limits it to the reviews about that reference. The last line has the type "end":
// a file without it is not complete.
func (c *ReviewsClient) ExportReviews(ctx context.Context, environmentUUID, reference string, w io.Writer) (int64, error) {
	if w == nil {
		return 0, validationErrorf("custd: export destination writer is required")
	}
	file, err := c.client.openDownload(ctx, apiCall{
		surface: reviewsSurface, method: http.MethodGet, path: "/api/v1/reviews/environments/{environmentUuid}/export",
		values: []string{environmentUUID}, query: url.Values{"reference": queryText(reference)},
	}, "review export")
	if err != nil {
		return 0, err
	}
	written, err := io.Copy(w, file.body)
	if err = errors.Join(err, file.body.Close()); err != nil {
		return written, fmt.Errorf("custd: read review export: %w", err)
	}
	return written, nil
}
