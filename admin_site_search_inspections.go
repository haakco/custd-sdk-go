package custd

// SiteSearchInspectionURLInvalidCode is the problem code a 400 carries when the URL to inspect is
// not an http(s) URL of at most 2048 bytes on the domain's own host.
const SiteSearchInspectionURLInvalidCode = "site_search_inspection_url_invalid"

// SiteSearchInspectionNotConnectedCode is the problem code a 409 carries when the domain is not
// verified and connected to Google Search Console.
const SiteSearchInspectionNotConnectedCode = "site_search_inspection_not_connected"

// SiteSearchInspectionLimitCode is the problem code a 429 carries once the tenant has used its
// daily URL inspections.
const SiteSearchInspectionLimitCode = "site_search_inspection_limit"
