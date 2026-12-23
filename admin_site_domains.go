package custd

// SiteDomainNotVerifiedCode is the problem code a 409 carries when an audit is
// requested for a domain whose tenant has not yet proven control of it. Branch on
// it with errors.As(err, &requestErr) and requestErr.Problem.Code.
const SiteDomainNotVerifiedCode = "site_domain_not_verified"
