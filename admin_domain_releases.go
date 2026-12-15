package custd

import (
	"context"
	"net/http"
	"net/url"
)

// DomainHoldingSurface is where a company holds a name.
type DomainHoldingSurface string

// The values of DomainHolding.Surface.
const (
	DomainHoldingSurfaceApp           DomainHoldingSurface = "app"
	DomainHoldingSurfaceSignIn        DomainHoldingSurface = "sign_in"
	DomainHoldingSurfaceReplyEmail    DomainHoldingSurface = "reply_email"
	DomainHoldingSurfaceCompanyDomain DomainHoldingSurface = "company_domain"
)

// DomainHoldingState is how far a holding's release has gone.
type DomainHoldingState string

// The values of DomainHolding.State.
const (
	DomainHoldingStateHeld      DomainHoldingState = "held"
	DomainHoldingStateReleasing DomainHoldingState = "releasing"
	DomainHoldingStateReleased  DomainHoldingState = "released"
)

// DomainHoldingInUse is why a holding cannot be released now.
type DomainHoldingInUse string

// The values of DomainHolding.InUse. DomainHoldingInUseResolverUnavailable means the name's DNS
// could not be read, so whether it is in use is unknown.
const (
	DomainHoldingInUseDNSPointsHere       DomainHoldingInUse = "dns_points_here"
	DomainHoldingInUseMailRoutesHere      DomainHoldingInUse = "mail_routes_here"
	DomainHoldingInUsePeopleSignIn        DomainHoldingInUse = "people_sign_in"
	DomainHoldingInUseResolverUnavailable DomainHoldingInUse = "resolver_unavailable"
)

// The problem codes a domain release answers with. A 409 DomainInUseCode or 503
// DomainRouteUnknownCode releases nothing; a 404 DomainNotHeldCode means the company holds no part
// of the name. The two unavailable codes are 503s to retry.
const (
	DomainInUseCode                 = "domain_in_use"
	DomainRouteUnknownCode          = "domain_route_unknown"
	DomainNotHeldCode               = "domain_not_held"
	DomainReleaseReasonRequiredCode = "domain_release_reason_required"
	DomainHoldersUnavailableCode    = "domain_holders_unavailable"
	DomainReleaseUnavailableCode    = "domain_release_unavailable"
)

const (
	domainHoldersPath  = "/domain-holders"
	domainReleasesPath = "/domain-releases"
)

// DomainHolding is one company's hold of a name on one surface. Reference is the surface's own id
// for it; Stops says what stops working for the holder and Permanent what cannot be undone, if
// anything. InUse and InUseDetail say why it cannot be released now.
type DomainHolding struct {
	CompanySlug string               `json:"companySlug"`
	CompanyName string               `json:"companyName"`
	Surface     DomainHoldingSurface `json:"surface"`
	Reference   string               `json:"reference"`
	State       DomainHoldingState   `json:"state"`
	InUse       DomainHoldingInUse   `json:"inUse,omitempty"`
	InUseDetail string               `json:"inUseDetail,omitempty"`
	Stops       string               `json:"stops"`
	Permanent   string               `json:"permanent,omitempty"`
}

// DomainHolderList is every company's holdings of one exact name.
type DomainHolderList struct {
	Name    string          `json:"name"`
	Holders []DomainHolding `json:"holders"`
}

// DomainReleaseRequest releases every holding CompanySlug has of the exact Name; names under it are
// not released. Reason (1 to 512 characters) is shown to the holder in its activity.
type DomainReleaseRequest struct {
	Name        string `json:"name"`
	CompanySlug string `json:"companySlug"`
	Reason      string `json:"reason"`
}

// DomainRelease is the company's holdings of the name after the release.
type DomainRelease struct {
	Name        string          `json:"name"`
	CompanySlug string          `json:"companySlug"`
	Holdings    []DomainHolding `json:"holdings"`
}

// DomainReleaseAdminClient lets HaakCo staff release a name one company holds, so another company
// can prove and hold it. It needs platform.domains.release.
type DomainReleaseAdminClient struct {
	admin *AdminClient
}

// ListDomainHolders returns every company's holdings of the exact name. It changes nothing, so it
// is the dry run of a release.
func (c *DomainReleaseAdminClient) ListDomainHolders(ctx context.Context, name string) (*DomainHolderList, error) {
	var out DomainHolderList
	path := siteQueryPath(domainHoldersPath, url.Values{"name": {name}})
	err := c.admin.request(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}

// ReleaseDomain releases every holding the company has of the name. A name still in use answers
// DomainInUseCode and one whose DNS cannot be read DomainRouteUnknownCode; nothing is released then.
// Repeating a release finishes one left part done.
func (c *DomainReleaseAdminClient) ReleaseDomain(ctx context.Context, req DomainReleaseRequest) (*DomainRelease, error) {
	var out DomainRelease
	err := c.admin.request(ctx, http.MethodPost, domainReleasesPath, req, &out)
	return &out, err
}
