package custd

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
)

// SetAuthProjectBrandLogo uploads one realm logo as a multipart form with a
// single "logo" part. The server validates the real format from the bytes, so
// the SDK asserts no content type beyond the form boundary.
//
// The answer carries the server's request identifier, because an upload that
// the operator cannot quote is an upload they cannot follow up.
func (c *AuthProjectAdminClient) SetAuthProjectBrandLogo(
	ctx context.Context,
	projectID string,
	environmentID string,
	filename string,
	data []byte,
	options AuthProjectRequestOptions,
) (*AuthProjectBrandLogo, ResponseMetadata, error) {
	return c.setBrandImage(ctx, projectID, environmentID, brandImage{"logo", filename, data}, options)
}

// SetAuthProjectBrandFavicon uploads the realm's browser-tab icon under the same
// rules as its logo. A realm without a favicon shows its logo instead.
func (c *AuthProjectAdminClient) SetAuthProjectBrandFavicon(
	ctx context.Context,
	projectID string,
	environmentID string,
	filename string,
	data []byte,
	options AuthProjectRequestOptions,
) (*AuthProjectBrandLogo, ResponseMetadata, error) {
	return c.setBrandImage(ctx, projectID, environmentID, brandImage{"favicon", filename, data}, options)
}

// brandImage is one image to upload. field names both the form part and the
// route's last segment.
type brandImage struct {
	field    string
	filename string
	data     []byte
}

func (c *AuthProjectAdminClient) setBrandImage(
	ctx context.Context,
	projectID string,
	environmentID string,
	image brandImage,
	options AuthProjectRequestOptions,
) (*AuthProjectBrandLogo, ResponseMetadata, error) {
	body, contentType, err := image.form()
	if err != nil {
		return nil, ResponseMetadata{}, err
	}
	return callWithMetadata[AuthProjectBrandLogo](ctx, c.admin.client, apiCall{
		surface: adminSurface, method: http.MethodPost, path: "/api/v1/admin/auth-projects/{projectId}/environments/{environmentId}/brand/{image}",
		values: []string{projectID, environmentID, image.field}, headers: options.headers(), body: rawBody{contentType, body},
	})
}

// form packs the image under its field and returns the body with the
// boundary-bearing content type the route reads.
func (image *brandImage) form() ([]byte, string, error) {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile(image.field, image.filename)
	if err != nil {
		return nil, "", fmt.Errorf("custd: build realm %s upload: %w", image.field, err)
	}
	if _, err := part.Write(image.data); err != nil {
		return nil, "", fmt.Errorf("custd: build realm %s upload: %w", image.field, err)
	}
	if err := writer.Close(); err != nil {
		return nil, "", fmt.Errorf("custd: build realm %s upload: %w", image.field, err)
	}
	return body.Bytes(), writer.FormDataContentType(), nil
}
