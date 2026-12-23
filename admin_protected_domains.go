package custd

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// The problem codes protected names answer with. A 404 ProtectedDomainNotFoundCode means staff do
// not protect the name, so a removal is already done; a 409 ProtectedDomainRankingCode means only
// the ranking protects it. A customer surface answers 422 DomainProtectedCode for a protected
// domain and 503 DomainCheckUnavailableCode when it could not check.
const (
	ProtectedDomainNotFoundCode          = "protected_domain_not_found"
	ProtectedDomainRankingCode           = "protected_domain_ranking"
	ProtectedDomainNameInvalidCode       = "protected_domain_name_invalid"
	ProtectedDomainExceptionNotFoundCode = "protected_domain_exception_not_found"
	DomainProtectedCode                  = "domain_protected"
	DomainCheckUnavailableCode           = "domain_check_unavailable"
)

// ProtectedDomainExport is the whole protected list. Keep ETag and send it on the next export.
// When NotModified is true the caller's copy still holds and Names is nil. Otherwise treat an
// export with no names as a failed pull.
type ProtectedDomainExport struct {
	NotModified bool                        `json:"-"`
	ETag        string                      `json:"-"`
	Names       []ProtectedDomainExportName `json:"names"`
}

// Export reads the whole protected list. etag is the last export's, or empty for the first.
func (c *ProtectedDomainSyncClient) Export(ctx context.Context, etag string) (*ProtectedDomainExport, error) {
	client := c.admin.client
	headers := map[string]string{}
	if etag != "" {
		headers["If-None-Match"] = etag
	}
	response, err := client.exchange(ctx, &bufferedRequest{
		Method:  http.MethodGet,
		URL:     strings.TrimRight(client.config.BaseURL, "/") + "/api/v1/protected-domains/export",
		Headers: client.withCredentials(headers),
	})
	if err != nil {
		return nil, fmt.Errorf("custd: protected domain export failed: %w", err)
	}
	recordMetadata(ctx, response.Header.Get(requestIDHeader))
	if response.StatusCode == http.StatusNotModified {
		return &ProtectedDomainExport{NotModified: true, ETag: etag}, nil
	}
	if err := client.checkStatus(response.StatusCode, response.Body); err != nil {
		return nil, err
	}
	out := ProtectedDomainExport{ETag: response.Header.Get("ETag")}
	if err := decodeAdminResponse(response.Body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
