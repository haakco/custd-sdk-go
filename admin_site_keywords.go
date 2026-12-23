package custd

// SiteKeywordListNotFoundCode is the problem code a 404 carries when the Site has no keyword list
// of that name.
const SiteKeywordListNotFoundCode = "site_keyword_list_not_found"

// SiteKeywordListLimitCode is the problem code a 409 carries once the Site keeps its maximum
// number of keyword lists.
const SiteKeywordListLimitCode = "site_keyword_list_limit"

// AdminSiteKeywordDemandSourceBing names where keyword demand and related keywords come from:
// Bing's keyword research for the Site's first market, read with the Site's own Bing key.
const AdminSiteKeywordDemandSourceBing = "bing_keyword_research"
