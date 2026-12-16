package custd

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

// siteDomainsPath is the site ownership collection. It lives on the top-level
// /api/v1 surface, not under /api/v1/admin.
const siteDomainsPath = "/site-domains"

// SiteDomainNotVerifiedCode is the problem code a 409 carries when an audit is
// requested for a domain whose tenant has not yet proven control of it. Branch on
// it with errors.As(err, &requestErr) and requestErr.Problem.Code.
const SiteDomainNotVerifiedCode = "site_domain_not_verified"

// AdminSiteFindingState selects which findings a list returns.
type AdminSiteFindingState string

const (
	AdminSiteFindingStateOpen  AdminSiteFindingState = "open"
	AdminSiteFindingStateFixed AdminSiteFindingState = "fixed"
	AdminSiteFindingStateAll   AdminSiteFindingState = "all"
)

// AdminSiteDomainCreate claims a host for one of the tenant's sites. A site-bound credential
// (site_domains.manage) may leave SiteUUID empty and gets its own Site. Anyone else may leave it
// empty too: Custd places the host on the Site holding it with or without www., else the Site
// named after it, else the only Site, and refuses with SiteChoiceRequiredCode when that names no
// one Site. A tenant with no Site gets one named after the host, which needs tenant-admin access.
type AdminSiteDomainCreate struct {
	SiteUUID string `json:"siteUuid,omitempty"`
	Host     string `json:"host"`
	// Watch defaults to AdminSiteDomainWatchWebsite on the server when empty.
	Watch AdminSiteDomainWatch `json:"watch,omitempty"`
	// AddressKind defaults to AdminSiteDomainAddressKindCanonical on the server when empty.
	AddressKind AdminSiteDomainAddressKind `json:"addressKind,omitempty"`
}

// AdminSiteDomainSettings updates a claimed domain's watch mode and/or addressKind.
type AdminSiteDomainSettings struct {
	Watch       *AdminSiteDomainWatch       `json:"watch,omitempty"`
	AddressKind *AdminSiteDomainAddressKind `json:"addressKind,omitempty"`
}

// AdminSiteDomainWatch is what Custd checks about a domain.
type AdminSiteDomainWatch string

// The values of AdminSiteDomain.Watch.
const (
	AdminSiteDomainWatchWebsite AdminSiteDomainWatch = "website"
	// AdminSiteDomainWatchUptime runs scheduled availability and TLS checks without audits or RUM.
	AdminSiteDomainWatchUptime AdminSiteDomainWatch = "uptime"
	// AdminSiteDomainWatchRecords reads DNS only, for a domain with no website.
	AdminSiteDomainWatchRecords AdminSiteDomainWatch = "records"
)

// AdminSiteDomainAddressKind classifies whether a domain is canonical or a temporary address.
type AdminSiteDomainAddressKind string

// The values of AdminSiteDomain.AddressKind.
const (
	AdminSiteDomainAddressKindCanonical AdminSiteDomainAddressKind = "canonical"
	AdminSiteDomainAddressKindTemporary AdminSiteDomainAddressKind = "temporary"
)

// AdminSiteDomainVerification tells the tenant how to prove control: publish either
// the DNS TXT record or the well-known file. Either one is enough. The record proves the
// company domain DNSRecordDomain and every name under it, once for the whole company; the
// file proves this host alone. The DNS fields are empty when the company has no domain to
// prove for the host yet.
type AdminSiteDomainVerification struct {
	DNSRecordName   string `json:"dnsRecordName,omitempty"`
	DNSRecordValue  string `json:"dnsRecordValue,omitempty"`
	DNSRecordDomain string `json:"dnsRecordDomain,omitempty"`
	FileURL         string `json:"fileUrl"`
	FileContent     string `json:"fileContent"`
}

// AdminSiteDomainAttestation records which credential vouched for a domain, and when.
type AdminSiteDomainAttestation struct {
	ClientID   string    `json:"clientId"`
	AttestedAt time.Time `json:"attestedAt"`
}

// AdminSiteDomainVerifiedBy is how a domain's ownership was proved.
type AdminSiteDomainVerifiedBy string

const (
	AdminSiteDomainVerifiedByDNS      AdminSiteDomainVerifiedBy = "dns"
	AdminSiteDomainVerifiedByFile     AdminSiteDomainVerifiedBy = "file"
	AdminSiteDomainVerifiedByAttested AdminSiteDomainVerifiedBy = "attested"
	AdminSiteDomainVerifiedByParent   AdminSiteDomainVerifiedBy = "parent"
	AdminSiteDomainVerifiedByOperator AdminSiteDomainVerifiedBy = "operator"
)

// AdminSiteDomainOwnership is the proof of control and what the last check saw. VerifiedBy is
// "dns", "file", "attested", "parent" or "operator".
type AdminSiteDomainOwnership struct {
	Verified         bool                        `json:"verified"`
	VerifiedAt       *time.Time                  `json:"verifiedAt,omitempty"`
	VerifiedBy       AdminSiteDomainVerifiedBy   `json:"verifiedBy,omitempty"`
	LastCheckedAt    *time.Time                  `json:"lastCheckedAt,omitempty"`
	LastCheckFailure string                      `json:"lastCheckFailure,omitempty"`
	Instructions     AdminSiteDomainVerification `json:"instructions"`
	// CompanyDomainUUID and CompanyDomain name the company domain whose proof verifies this
	// one, set when VerifiedBy is "dns", "operator" or "parent".
	CompanyDomainUUID string `json:"companyDomainUuid,omitempty"`
	CompanyDomain     string `json:"companyDomain,omitempty"`
	// Attestation is a broker's standing attestation of this domain. It verifies this one host
	// unless its own file proof already does.
	Attestation *AdminSiteDomainAttestation `json:"attestation,omitempty"`
}

// AdminSiteAuditSummary counts the findings of one audit run by severity.
type AdminSiteAuditSummary struct {
	High         int  `json:"high"`
	Medium       int  `json:"medium"`
	Low          int  `json:"low"`
	Info         int  `json:"info"`
	PagesChecked int  `json:"pagesChecked"`
	Requests     int  `json:"requests"`
	Truncated    bool `json:"truncated"`
}

// AdminSiteDomainAudit is the scheduled audit's state for one domain.
type AdminSiteDomainAudit struct {
	RequestedAt   *time.Time             `json:"requestedAt,omitempty"`
	LastAuditedAt *time.Time             `json:"lastAuditedAt,omitempty"`
	LastSummary   *AdminSiteAuditSummary `json:"lastSummary,omitempty"`
	LastFailure   string                 `json:"lastFailure,omitempty"`
}

// AdminSiteDomain is a host a site has claimed, whether its tenant has proven
// control, its latest audit and its uptime, certificate and warming checks. Only a
// verified domain is audited or checked. Watch is empty from a server older than the field.
type AdminSiteDomain struct {
	DomainUUID  string                     `json:"domainUuid"`
	SiteUUID    string                     `json:"siteUuid"`
	Host        string                     `json:"host"`
	Watch       AdminSiteDomainWatch       `json:"watch"`
	AddressKind AdminSiteDomainAddressKind `json:"addressKind"`
	Ownership   AdminSiteDomainOwnership   `json:"ownership"`
	Audit       AdminSiteDomainAudit       `json:"audit"`
	Checks      AdminSiteDomainChecks      `json:"checks"`
	CreatedAt   time.Time                  `json:"createdAt"`
}

// AdminSiteDomainList lists one Site's domains, or every Site's the caller can see.
type AdminSiteDomainList struct {
	Domains []AdminSiteDomain `json:"domains"`
}

// AdminSiteFindingHistory says when a finding was seen and whether it is fixed.
type AdminSiteFindingHistory struct {
	FirstSeenAt time.Time  `json:"firstSeenAt"`
	LastSeenAt  time.Time  `json:"lastSeenAt"`
	Fixed       bool       `json:"fixed"`
	FixedAt     *time.Time `json:"fixedAt,omitempty"`
}

// AdminSiteFindingSeverity is how much a finding matters.
type AdminSiteFindingSeverity string

const (
	AdminSiteFindingSeverityHigh   AdminSiteFindingSeverity = "high"
	AdminSiteFindingSeverityMedium AdminSiteFindingSeverity = "medium"
	AdminSiteFindingSeverityLow    AdminSiteFindingSeverity = "low"
	AdminSiteFindingSeverityInfo   AdminSiteFindingSeverity = "info"
)

// AdminSiteFinding is one problem an audit found on a verified domain, with the
// advice to fix it.
type AdminSiteFinding struct {
	FindingUUID string                  `json:"findingUuid"`
	Rule        string                  `json:"rule"`
	Severity    string                  `json:"severity"`
	Title       string                  `json:"title"`
	URL         string                  `json:"url"`
	Evidence    string                  `json:"evidence"`
	Fix         string                  `json:"fix"`
	Source      string                  `json:"source"`
	Remedy      AdminSiteRemedy         `json:"remedy"`
	History     AdminSiteFindingHistory `json:"history"`
	Dismissible bool                    `json:"dismissible,omitempty"`
	// Recheckable says a one-page recheck decides this rule, so RequestPageRecheck can confirm the
	// fix. A finding from a server before 3.51 reads false.
	Recheckable bool                        `json:"recheckable"`
	Suggestion  *AdminSiteFindingSuggestion `json:"suggestion,omitempty"`
}

// AdminSiteFindingSuggestion is a cached AI explanation and next step for an active finding.
type AdminSiteFindingSuggestion struct {
	Explanation string `json:"explanation"`
	NextStep    string `json:"nextStep"`
}

// AdminSiteFindingList lists a domain's findings, most severe first.
type AdminSiteFindingList struct {
	Findings []AdminSiteFinding `json:"findings"`
}

// SiteDomainAdminClient claims, verifies and audits the domains a site serves. A
// system administrator names the tenant with ClientConfig.ActingCompanySlug.
type SiteDomainAdminClient struct {
	admin *AdminClient
}

// Create claims a host for a site and returns the verification instructions.
func (c *SiteDomainAdminClient) Create(ctx context.Context, req AdminSiteDomainCreate) (*AdminSiteDomain, error) {
	var domain AdminSiteDomain
	err := c.request(ctx, http.MethodPost, siteDomainsPath, req, &domain)
	return &domain, err
}

// List returns one Site's domains, or with an empty siteUUID every Site's in one request; each
// domain names its SiteUUID. A site-bound credential (site_domains.manage) always gets only its
// own Site's domains; naming another Site is a not-found error.
func (c *SiteDomainAdminClient) List(ctx context.Context, siteUUID string) (*AdminSiteDomainList, error) {
	var domains AdminSiteDomainList
	path := siteDomainsPath
	if siteUUID != "" {
		path += "?" + url.Values{"siteUuid": {siteUUID}}.Encode()
	}
	err := c.request(ctx, http.MethodGet, path, nil, &domains)
	return &domains, err
}

// Get returns one domain.
func (c *SiteDomainAdminClient) Get(ctx context.Context, domainUUID string) (*AdminSiteDomain, error) {
	var domain AdminSiteDomain
	err := c.request(ctx, http.MethodGet, siteDomainPath(domainUUID), nil, &domain)
	return &domain, err
}

// Verify checks the domain's DNS record or well-known file now and returns the
// result. An unproven domain comes back with Ownership.Verified false and the
// reason in Ownership.LastCheckFailure.
func (c *SiteDomainAdminClient) Verify(ctx context.Context, domainUUID string) (*AdminSiteDomain, error) {
	var domain AdminSiteDomain
	err := c.request(ctx, http.MethodPost, siteDomainPath(domainUUID)+"/verify", nil, &domain)
	return &domain, err
}

// UpdateSettings updates how Custd watches a claimed domain and whether it is canonical or temporary.
func (c *SiteDomainAdminClient) UpdateSettings(
	ctx context.Context, domainUUID string, req AdminSiteDomainSettings,
) (*AdminSiteDomain, error) {
	var domain AdminSiteDomain
	err := c.request(ctx, http.MethodPut, siteDomainPath(domainUUID)+"/settings", req, &domain)
	return &domain, err
}

// Attest records that the calling credential has proven the tenant controls the domain, which
// verifies it (VerifiedBy "attested") and its subdomains. Only a site-bound credential holding
// site_domains.attest may attest, and only its own Site's domains.
func (c *SiteDomainAdminClient) Attest(ctx context.Context, domainUUID string) (*AdminSiteDomain, error) {
	var domain AdminSiteDomain
	err := c.request(ctx, http.MethodPost, siteDomainAttestationPath(domainUUID), nil, &domain)
	return &domain, err
}

// Unattest withdraws the calling credential's attestation. The domain stays verified only by its
// own proof or a verified parent.
func (c *SiteDomainAdminClient) Unattest(ctx context.Context, domainUUID string) (*AdminSiteDomain, error) {
	var domain AdminSiteDomain
	err := c.request(ctx, http.MethodDelete, siteDomainAttestationPath(domainUUID), nil, &domain)
	return &domain, err
}

// RequestAudit asks for the domain to be audited on the scheduler's next tick. An
// unverified domain is refused with a 409 carrying SiteDomainNotVerifiedCode.
func (c *SiteDomainAdminClient) RequestAudit(ctx context.Context, domainUUID string) (*AdminSiteDomain, error) {
	var domain AdminSiteDomain
	err := c.request(ctx, http.MethodPost, siteDomainPath(domainUUID)+"/audit", nil, &domain)
	return &domain, err
}

// ListFindings returns a domain's findings in the given state. An empty state lets
// the server default to open findings.
func (c *SiteDomainAdminClient) ListFindings(
	ctx context.Context, domainUUID string, state AdminSiteFindingState,
) (*AdminSiteFindingList, error) {
	var findings AdminSiteFindingList
	path := siteDomainPath(domainUUID) + "/findings"
	if state != "" {
		path += "?" + url.Values{"state": {string(state)}}.Encode()
	}
	err := c.request(ctx, http.MethodGet, path, nil, &findings)
	return &findings, err
}

// Delete removes a domain and its findings.
func (c *SiteDomainAdminClient) Delete(ctx context.Context, domainUUID string) error {
	return c.request(ctx, http.MethodDelete, siteDomainPath(domainUUID), nil, nil)
}

func (c *SiteDomainAdminClient) request(ctx context.Context, method, path string, payload, out any) error {
	return c.admin.requestNonAdmin(ctx, method, c.admin.actingCompanyPath(path), payload, out)
}

func siteDomainPath(domainUUID string) string {
	return siteDomainsPath + "/" + url.PathEscape(domainUUID)
}

func siteDomainAttestationPath(domainUUID string) string {
	return siteDomainPath(domainUUID) + "/attestation"
}
