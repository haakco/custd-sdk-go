package custd

// SitePageNotOnDomainCode is the problem code a 400 carries when a page tool is given a URL on
// another host than the domain's own.
const SitePageNotOnDomainCode = "site_page_not_on_domain"

// SitePageNotReadCode is the problem code a 404 from GetPageFacts carries when the page is on the
// tenant's verified domain but no audit or recheck has read it yet; RequestPageRecheck reads it.
const SitePageNotReadCode = "site_page_not_read"

// SitePageRecheckReadLimit bounds how many rechecks ListPageRechecks reads in one call.
const SitePageRecheckReadLimit = 30

// SiteChoiceRequiredCode is the problem code a 422 carries when a domain created without a Site
// matches no one Site; name the Site with AdminSiteDomainCreate.SiteUUID.
const SiteChoiceRequiredCode = "site_choice_required"

// SitePageRecheckLimitCode is the problem code a 429 carries once the domain has used its hourly
// page rechecks.
const SitePageRecheckLimitCode = "site_page_recheck_limit"
