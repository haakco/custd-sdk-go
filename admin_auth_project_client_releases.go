package custd

import (
	"context"
	"net/http"
)

// A hosted environment's downloadable client releases: one immutable published version of
// the app's desktop or CLI program, files per OS and architecture with sha256 and size.
// A release is created from its manifest, each file is uploaded as raw bytes, the release
// is verified once every file reads back intact, and withdrawing a bad version makes the
// newest verified one latest again. The app signs its own files; Custd never holds a key.

// UploadClientReleaseFile stores one manifest file of a pending client release. The bytes
// are checked against the manifest's size and sha256 before anything is written.
func (c *AuthProjectAdminClient) UploadClientReleaseFile(
	ctx context.Context, projectID, environmentID, releaseID, osName, arch, name string, data []byte,
	options AuthProjectRequestOptions,
) (*ClientReleaseUploadedFile, error) {
	return callFor[ClientReleaseUploadedFile](ctx, c.admin.client, apiCall{
		surface: adminSurface, method: http.MethodPost,
		path:    "/api/v1/admin/auth-projects/{projectId}/environments/{environmentId}/client-releases/{releaseId}/files/{os}/{arch}/{name}",
		values:  []string{projectID, environmentID, releaseID, osName, arch, name},
		headers: options.headers(), body: rawBody{"application/octet-stream", data},
	})
}
