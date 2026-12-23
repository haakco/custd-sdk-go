package custd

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
