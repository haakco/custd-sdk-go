package custd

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
