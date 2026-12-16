package custd

import (
	"context"
	"net/http"
	"net/url"
)

// CompanyDomainScope is how much a new proof covers.
type CompanyDomainScope string

const (
	// CompanyDomainScopeDomain proves the registrable domain (avantetravel.co.za for
	// go.avantetravel.co.za), so one record covers every name under it. It is the server's default.
	CompanyDomainScopeDomain CompanyDomainScope = "domain"
	// CompanyDomainScopeName proves only the name given, for a company that cannot edit its
	// parent's DNS, such as an agency with a delegated subdomain.
	CompanyDomainScopeName CompanyDomainScope = "name"
)

// CompanyDomainState is whether a company domain is proven.
type CompanyDomainState string

// The values of CompanyDomain.State.
const (
	CompanyDomainStateProven   CompanyDomainState = "proven"
	CompanyDomainStateUnproven CompanyDomainState = "unproven"
)

// CompanyDomainProofMethod is how a company domain was proven: by its DNS record, or by staff.
type CompanyDomainProofMethod string

// The values of CompanyDomain.ProvenBy.
const (
	CompanyDomainProofMethodDNS      CompanyDomainProofMethod = "dns"
	CompanyDomainProofMethodOperator CompanyDomainProofMethod = "operator"
)

// The problem codes company domains answer with. A 422 CompanyDomainPublicSuffixCode means the name
// is a shared ending such as co.za; a protected name answers 422 DomainProtectedCode, and a check
// whose resolver could not answer 503 DomainCheckUnavailableCode.
const (
	CompanyDomainNameInvalidCode  = "company_domain_name_invalid"
	CompanyDomainPublicSuffixCode = "company_domain_public_suffix"
	CompanyDomainPlatformNameCode = "company_domain_platform_name"
	CompanyDomainScopeInvalidCode = "company_domain_scope_invalid"
	CompanyDomainNotFoundCode     = "company_domain_not_found"
)

// The problem codes a takeover answers with, besides CompanyDomainNotFoundCode,
// CompanyDomainPlatformNameCode and DomainProtectedCode. A 409 DomainProofMissingCode means the
// company's own record is not found in DNS now; a 409 DomainTakeoverRefusedCode means another company
// holds names under the domain and none can be taken. A 503 DomainRouteUnknownCode means DNS could not
// be read; retry.
const (
	DomainProofMissingCode    = "domain_proof_missing"
	DomainTakeoverRefusedCode = "domain_takeover_refused"
)

// TakeoverRefusal is why one holding cannot be taken over now. Empty means it can.
type TakeoverRefusal string

// The values of TakeoverHolding.Refusal. TakeoverRefusalOperatorProven means HaakCo staff proved the
// holder's domain, so no record says whether the holder still controls it; staff can release it.
const (
	TakeoverRefusalRecordPublished     TakeoverRefusal = "record_published"
	TakeoverRefusalOperatorProven      TakeoverRefusal = "operator_proven"
	TakeoverRefusalResolverUnavailable TakeoverRefusal = "resolver_unavailable"
)

// CompanyDomainRecord is the one DNS record that proves a domain. Type is always TXT.
type CompanyDomainRecord struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

// CompanyDomain is a domain a company has proven, or asked to prove. A proven domain covers itself
// and every name under it on apps, sign-in, reply email and Site Insights. ProvenAt and ProvenBy are
// set once it is proven; LastCheckFailure says what the last lookup saw when it found no record.
type CompanyDomain struct {
	CompanyDomainUUID string                   `json:"companyDomainUuid"`
	Name              string                   `json:"name"`
	State             CompanyDomainState       `json:"state"`
	ProvenAt          string                   `json:"provenAt,omitempty"`
	ProvenBy          CompanyDomainProofMethod `json:"provenBy,omitempty"`
	LastCheckedAt     string                   `json:"lastCheckedAt,omitempty"`
	LastCheckFailure  string                   `json:"lastCheckFailure,omitempty"`
	Record            CompanyDomainRecord      `json:"record"`
	CreatedAt         string                   `json:"createdAt"`
}

// CompanyDomainList is every domain of the company, by name.
type CompanyDomainList struct {
	Domains []CompanyDomain `json:"domains"`
}

// CompanyDomainCreateRequest asks to prove a domain. Name may be any name under it, such as
// www.example.co.za; an empty Scope uses the server's default, CompanyDomainScopeDomain.
type CompanyDomainCreateRequest struct {
	Name  string             `json:"name"`
	Scope CompanyDomainScope `json:"scope,omitempty"`
}

// TakeoverHolding is one name under the domain another company holds, and whether it can be taken.
// The holder is named by its company name only. An empty Refusal means it can be taken; Stops says
// what stops working for the holder and Permanent what cannot be undone, if anything.
type TakeoverHolding struct {
	Name          string               `json:"name"`
	CompanyName   string               `json:"companyName"`
	Surface       DomainHoldingSurface `json:"surface"`
	State         DomainHoldingState   `json:"state"`
	Refusal       TakeoverRefusal      `json:"refusal,omitempty"`
	RefusalDetail string               `json:"refusalDetail,omitempty"`
	Stops         string               `json:"stops"`
	Permanent     string               `json:"permanent,omitempty"`
}

// DomainTakeover is every name under the company's domain another company holds: before a takeover,
// what it would take; after, what it took (released, or releasing) and what it refused.
type DomainTakeover struct {
	Domain   string            `json:"domain"`
	Holdings []TakeoverHolding `json:"holdings"`
}

const (
	companyDomainsPath  = "/domains"
	companyTakeoverPath = "/take-over"
)

// CompanyDomainAdminClient manages the domains a company proves it controls. It works on the
// credential's own company; a platform operator names another with ClientConfig.ActingCompanySlug.
// Approve and WithdrawApproval need platform.sites.approve; the rest need sites.manage.
type CompanyDomainAdminClient struct {
	admin *AdminClient
}

// List returns every domain of the company, by name.
func (c *CompanyDomainAdminClient) List(ctx context.Context) (*CompanyDomainList, error) {
	var out CompanyDomainList
	err := c.request(ctx, http.MethodGet, companyDomainsPath, nil, &out)
	return &out, err
}

// Add asks to prove a domain and returns the one TXT record to publish. A domain the company
// already has is returned as it is.
func (c *CompanyDomainAdminClient) Add(ctx context.Context, req CompanyDomainCreateRequest) (*CompanyDomain, error) {
	var out CompanyDomain
	err := c.request(ctx, http.MethodPost, companyDomainsPath, req, &out)
	return &out, err
}

// Get returns one domain and its record.
func (c *CompanyDomainAdminClient) Get(ctx context.Context, domainUUID string) (*CompanyDomain, error) {
	return c.domain(ctx, http.MethodGet, companyDomainPath(domainUUID))
}

// Check looks the domain's record up now. A found record proves the domain; a missing one is
// recorded in LastCheckFailure and never unproves a proven domain.
func (c *CompanyDomainAdminClient) Check(ctx context.Context, domainUUID string) (*CompanyDomain, error) {
	return c.domain(ctx, http.MethodPost, companyDomainPath(domainUUID)+"/check")
}

// Remove removes a domain. Names already in use keep working; new names under it need a proof again.
func (c *CompanyDomainAdminClient) Remove(ctx context.Context, domainUUID string) error {
	return c.request(ctx, http.MethodDelete, companyDomainPath(domainUUID), nil, nil)
}

// Approve proves a domain on staff confirmation, for a company that cannot publish to its DNS.
func (c *CompanyDomainAdminClient) Approve(ctx context.Context, domainUUID string) (*CompanyDomain, error) {
	return c.domain(ctx, http.MethodPost, companyDomainPath(domainUUID)+"/approval")
}

// WithdrawApproval withdraws a staff approval. A domain proven by its record stays proven.
func (c *CompanyDomainAdminClient) WithdrawApproval(ctx context.Context, domainUUID string) (*CompanyDomain, error) {
	return c.domain(ctx, http.MethodDelete, companyDomainPath(domainUUID)+"/approval")
}

// PreviewTakeover lists the names under the domain another company holds and whether each can be
// taken over now. It changes nothing, so it is the dry run of TakeOver.
func (c *CompanyDomainAdminClient) PreviewTakeover(ctx context.Context, domainUUID string) (*DomainTakeover, error) {
	return c.takeover(ctx, http.MethodGet, domainUUID)
}

// TakeOver takes the names under the domain that another company holds, when the domain's record is
// found in DNS now and the holder's own record is gone. Holdings that cannot be taken are listed with
// a refusal; repeating a takeover resumes one left part done.
func (c *CompanyDomainAdminClient) TakeOver(ctx context.Context, domainUUID string) (*DomainTakeover, error) {
	return c.takeover(ctx, http.MethodPost, domainUUID)
}

func (c *CompanyDomainAdminClient) takeover(ctx context.Context, method, domainUUID string) (*DomainTakeover, error) {
	var out DomainTakeover
	err := c.request(ctx, method, companyDomainPath(domainUUID)+companyTakeoverPath, nil, &out)
	return &out, err
}

func (c *CompanyDomainAdminClient) domain(ctx context.Context, method, path string) (*CompanyDomain, error) {
	var out CompanyDomain
	err := c.request(ctx, method, path, nil, &out)
	return &out, err
}

func (c *CompanyDomainAdminClient) request(ctx context.Context, method, path string, payload, out any) error {
	return c.admin.requestNonAdmin(ctx, method, c.admin.actingCompanyPath(path), payload, out)
}

func companyDomainPath(domainUUID string) string {
	return companyDomainsPath + "/" + url.PathEscape(domainUUID)
}
