package custd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// ExportWorkflowData streams the environment's definitions and runs into w, one JSON object a line, and returns the
// number of bytes written. A reference limits it to the runs about that reference. The last line has the type "end":
// a file without it is not complete.
func (c *WorkflowsClient) ExportWorkflowData(ctx context.Context, environmentUUID, reference string, w io.Writer) (int64, error) {
	if w == nil {
		return 0, validationErrorf("custd: export destination writer is required")
	}
	file, err := c.client.openDownload(ctx, apiCall{
		surface: workflowsSurface, method: http.MethodGet, path: "/api/v1/workflows/environments/{environmentUuid}/export",
		values: []string{environmentUUID}, query: url.Values{"reference": queryText(reference)},
	}, "workflow export")
	if err != nil {
		return 0, err
	}
	written, err := io.Copy(w, file.body)
	if err = errors.Join(err, file.body.Close()); err != nil {
		return written, fmt.Errorf("custd: read workflow export: %w", err)
	}
	return written, nil
}
