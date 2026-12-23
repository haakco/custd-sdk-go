package custd

// SiteIndexNowDomainUnverifiedCode is the problem code a 409 carries when IndexNow is enabled on
// a domain that is not verified.
const SiteIndexNowDomainUnverifiedCode = "site_indexnow_domain_unverified"

// SiteIndexNowNotEnabledCode is the problem code a 409 carries when the domain has not enabled
// IndexNow.
const SiteIndexNowNotEnabledCode = "site_indexnow_not_enabled"

// SiteIndexNowKeyUnverifiedCode is the problem code a 409 carries when URLs are submitted before
// the key file is hosted and verified.
const SiteIndexNowKeyUnverifiedCode = "site_indexnow_key_unverified"

// SiteIndexNowURLsInvalidCode is the problem code a 400 carries unless the URLs are 1 to 100
// distinct http(s) URLs on the domain's own host.
const SiteIndexNowURLsInvalidCode = "site_indexnow_urls_invalid"

// SiteIndexNowLimitCode is the problem code a 429 carries once the tenant has used its daily
// IndexNow URLs.
const SiteIndexNowLimitCode = "site_indexnow_limit"
