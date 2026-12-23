package custd

import (
	"context"
	"net/http"
	"net/url"
)

// A hosted environment's releases. A release is created from its manifest, each
// listed file is uploaded as raw bytes, the release is verified once every file
// reads back intact, and a verified release is promoted to the environment's
// host. The environment must have hosting enabled in its desired state.

// UploadAppReleaseFile stores one manifest file of a pending release. The body
// is the file's bytes; the server refuses bytes whose size or sha256 differ
// from the manifest.
func (c *AuthProjectAdminClient) UploadAppReleaseFile(
	ctx context.Context, projectID, environmentID, releaseID, filePath string, data []byte,
	options AuthProjectRequestOptions,
) (*AppReleaseUploadedFile, error) {
	return callFor[AppReleaseUploadedFile](ctx, c.admin.client, apiCall{
		surface: adminSurface, method: http.MethodPost,
		path:   "/api/v1/admin/auth-projects/{projectId}/environments/{environmentId}/releases/{releaseId}/files",
		values: []string{projectID, environmentID, releaseID},
		query:  url.Values{"path": queryText(filePath)}, needs: []string{"path"},
		headers: options.headers(), body: rawBody{"application/octet-stream", data},
	})
}
