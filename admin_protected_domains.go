package custd

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// ProtectedDomainSource is why a name is protected.
type ProtectedDomainSource string

// ProtectedDomainSourceRanking is a name in the imported site ranking;
// ProtectedDomainSourceOperator is one staff added.
const (
	ProtectedDomainSourceRanking  ProtectedDomainSource = "ranking"
	ProtectedDomainSourceOperator ProtectedDomainSource = "operator"
)

// ProtectedDomainSurface is where a company uses a held name.
type ProtectedDomainSurface string

// The values of ProtectedDomainHeldName.Surface.
const (
	ProtectedDomainSurfaceSite       ProtectedDomainSurface = "site"
	ProtectedDomainSurfaceSignIn     ProtectedDomainSurface = "sign_in"
	ProtectedDomainSurfaceReplyEmail ProtectedDomainSurface = "reply_email"
	ProtectedDomainSurfaceApp        ProtectedDomainSurface = "app"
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

// ProtectedDomain is one protected name. Reason is empty for a ranking name.
type ProtectedDomain struct {
	ProtectedDomainUUID string                `json:"protectedDomainUuid"`
	Name                string                `json:"name"`
	Source              ProtectedDomainSource `json:"source"`
	Reason              string                `json:"reason"`
	CreatedAt           string                `json:"createdAt"`
}

// ProtectedDomainList is one page of protected names, sorted by name. Total counts every match.
type ProtectedDomainList struct {
	ProtectedDomains []ProtectedDomain `json:"protectedDomains"`
	Total            int64             `json:"total"`
}

// ProtectedDomainListOptions narrows and pages a list. Search matches part of a name; an unset
// field uses the server's default.
type ProtectedDomainListOptions struct {
	Search string
	Source ProtectedDomainSource
	Limit  int
	Offset int
}

// ProtectedDomainAddRequest is a name staff protect, and why.
type ProtectedDomainAddRequest struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// ProtectedDomainException is a company allowed to use a protected name.
type ProtectedDomainException struct {
	ExceptionUUID string `json:"exceptionUuid"`
	CompanySlug   string `json:"companySlug"`
	CompanyName   string `json:"companyName"`
	Name          string `json:"name"`
	Reason        string `json:"reason"`
	CreatedAt     string `json:"createdAt"`
}

// ProtectedDomainExceptionList is one page of exceptions. Total counts every match.
type ProtectedDomainExceptionList struct {
	Exceptions []ProtectedDomainException `json:"exceptions"`
	Total      int64                      `json:"total"`
}

// ProtectedDomainExceptionListOptions narrows and pages a list. Search matches part of the name,
// company slug or company name; an unset field uses the server's default.
type ProtectedDomainExceptionListOptions struct {
	Search string
	Limit  int
	Offset int
}

// ProtectedDomainExceptionRequest allows one company to use one protected name.
type ProtectedDomainExceptionRequest struct {
	CompanySlug string `json:"companySlug"`
	Name        string `json:"name"`
	Reason      string `json:"reason"`
}

// ProtectedDomainHeldName is a company name in use that the protected name ProtectedBy covers.
type ProtectedDomainHeldName struct {
	CompanySlug string                 `json:"companySlug"`
	CompanyName string                 `json:"companyName"`
	Surface     ProtectedDomainSurface `json:"surface"`
	Name        string                 `json:"name"`
	ProtectedBy string                 `json:"protectedBy"`
}

// ProtectedDomainHeldNameList is every company name in use that a protected name covers.
type ProtectedDomainHeldNameList struct {
	HeldNames []ProtectedDomainHeldName `json:"heldNames"`
}

type protectedDomainReason struct {
	Reason string `json:"reason"`
}

const (
	protectedDomainsPath          = "/protected-domains"
	protectedDomainExceptionsPath = "/protected-domain-exceptions"
)

// ProtectedDomainAdminClient is the platform operator's control of protected names and the
// companies allowed to use one. It needs platform.protected_domains.manage.
type ProtectedDomainAdminClient struct {
	admin *AdminClient
}

// List returns one page of protected names.
func (c *ProtectedDomainAdminClient) List(
	ctx context.Context, options ProtectedDomainListOptions,
) (*ProtectedDomainList, error) {
	var out ProtectedDomainList
	path := siteQueryPath(protectedDomainsPath, url.Values{
		"search": {options.Search},
		"source": {string(options.Source)},
		"limit":  {sitePositiveInt(options.Limit)},
		"offset": {sitePositiveInt(options.Offset)},
	})
	err := c.admin.request(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}

// Add protects a name. Repeating it returns the existing name.
func (c *ProtectedDomainAdminClient) Add(
	ctx context.Context, req ProtectedDomainAddRequest,
) (*ProtectedDomain, error) {
	var out ProtectedDomain
	err := c.admin.request(ctx, http.MethodPost, protectedDomainsPath, req, &out)
	return &out, err
}

// Remove stops protecting a name staff added; a ranking name is refused.
func (c *ProtectedDomainAdminClient) Remove(ctx context.Context, protectedDomainUUID, reason string) error {
	path := protectedDomainsPath + "/" + url.PathEscape(protectedDomainUUID)
	return c.admin.request(ctx, http.MethodDelete, path, protectedDomainReason{Reason: reason}, nil)
}

// ListHeldNames returns the names companies already use that a protected name covers.
func (c *ProtectedDomainAdminClient) ListHeldNames(ctx context.Context) (*ProtectedDomainHeldNameList, error) {
	var out ProtectedDomainHeldNameList
	err := c.admin.request(ctx, http.MethodGet, protectedDomainsPath+"/held", nil, &out)
	return &out, err
}

// ListExceptions returns one page of the companies allowed to use a protected name.
func (c *ProtectedDomainAdminClient) ListExceptions(
	ctx context.Context, options ProtectedDomainExceptionListOptions,
) (*ProtectedDomainExceptionList, error) {
	var out ProtectedDomainExceptionList
	path := siteQueryPath(protectedDomainExceptionsPath, url.Values{
		"search": {options.Search},
		"limit":  {sitePositiveInt(options.Limit)},
		"offset": {sitePositiveInt(options.Offset)},
	})
	err := c.admin.request(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}

// AllowException lets a company use a protected name. Repeating it returns the existing exception.
func (c *ProtectedDomainAdminClient) AllowException(
	ctx context.Context, req ProtectedDomainExceptionRequest,
) (*ProtectedDomainException, error) {
	var out ProtectedDomainException
	err := c.admin.request(ctx, http.MethodPost, protectedDomainExceptionsPath, req, &out)
	return &out, err
}

// WithdrawException ends a company's exception.
func (c *ProtectedDomainAdminClient) WithdrawException(ctx context.Context, exceptionUUID, reason string) error {
	path := protectedDomainExceptionsPath + "/" + url.PathEscape(exceptionUUID)
	return c.admin.request(ctx, http.MethodDelete, path, protectedDomainReason{Reason: reason}, nil)
}

// ProtectedDomainExportName is one exported name. A name held by both sources appears once per
// source.
type ProtectedDomainExportName struct {
	Name   string                `json:"name"`
	Source ProtectedDomainSource `json:"source"`
}

// ProtectedDomainExport is the whole protected list. Keep ETag and send it on the next export.
// When NotModified is true the caller's copy still holds and Names is nil. Otherwise treat an
// export with no names as a failed pull.
type ProtectedDomainExport struct {
	NotModified bool                        `json:"-"`
	ETag        string                      `json:"-"`
	Names       []ProtectedDomainExportName `json:"names"`
}

// ProtectedDomainSyncAddRequest protects a name for another product. StaffReference is that
// product's own opaque staff identifier, never an email address.
type ProtectedDomainSyncAddRequest struct {
	Name           string `json:"name"`
	Reason         string `json:"reason"`
	StaffReference string `json:"staffReference"`
}

// ProtectedDomainSyncRemoveRequest says why a name stops being protected. StaffReference is the
// product's own opaque staff identifier, never an email address.
type ProtectedDomainSyncRemoveRequest struct {
	Reason         string `json:"reason"`
	StaffReference string `json:"staffReference"`
}

// ProtectedDomainSyncClient keeps another product's copy of the protected names in step with
// Custd. Its machine credential needs protected_domains.read to export and protected_domains.write
// to change.
type ProtectedDomainSyncClient struct {
	admin *AdminClient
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
		URL:     strings.TrimRight(client.config.BaseURL, "/") + "/api/v1" + protectedDomainsPath + "/export",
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

// Add protects a name. Repeating it returns the existing name.
func (c *ProtectedDomainSyncClient) Add(
	ctx context.Context, req ProtectedDomainSyncAddRequest,
) (*ProtectedDomain, error) {
	var out ProtectedDomain
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, protectedDomainsPath, req, &out)
	return &out, err
}

// Remove stops protecting a name staff added. ProtectedDomainNotFoundCode means it is already
// removed and ProtectedDomainRankingCode that only the ranking protects it.
func (c *ProtectedDomainSyncClient) Remove(
	ctx context.Context, name string, req ProtectedDomainSyncRemoveRequest,
) error {
	path := protectedDomainsPath + "/" + url.PathEscape(name)
	return c.admin.requestNonAdmin(ctx, http.MethodDelete, path, req, nil)
}
