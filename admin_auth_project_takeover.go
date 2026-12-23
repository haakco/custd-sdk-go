package custd

import (
	"context"
	"net/http"
)

// ImportApplicationPrincipalsCSV bulk imports application principals from raw CSV bytes.
func (c *AuthProjectAdminClient) ImportApplicationPrincipalsCSV(
	ctx context.Context,
	projectID string,
	environmentID string,
	csvData []byte,
	options AuthProjectRequestOptions,
) (*PrincipalImportResponse, error) {
	return callFor[PrincipalImportResponse](ctx, c.admin.client, apiCall{
		surface: adminSurface, method: http.MethodPost, path: "/api/v1/admin/auth-projects/{projectId}/environments/{environmentId}/principals/import",
		values: []string{projectID, environmentID}, headers: options.headers(), body: rawBody{"text/csv", csvData},
	})
}

// Validate refuses an update that leaves mfaRequired unset: the server has no unchanged value for it.
func (r AuthProjectOrganisationUpdateRequest) Validate() error {
	if r.MFARequired == nil {
		return validationErrorf("custd: auth-project organisation update requires mfaRequired")
	}
	return nil
}
