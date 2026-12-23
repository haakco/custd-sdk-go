package custd

import (
	"errors"
	"strings"
)

// The shared search pool's rules and the bounds of ListSearchPoolQueries.
const (
	AdminSiteSearchPoolMinContributors     = 5
	AdminSiteSearchPoolMinImpressions      = 100
	AdminSiteSearchPoolWindowDays          = 28
	AdminSiteSearchPoolQueriesDefaultLimit = 50
	AdminSiteSearchPoolQueriesMaxLimit     = 200
	AdminSiteSearchPoolSearchMaxLength     = 100
)

// AdminSiteSearchPoolTermsVersion is the shared search pool terms version current when this SDK
// was released (https://custd.com/docs/terms/shared-search-pool/). A join must name the version
// the server currently requires, which GetSearchPool reports as TermsVersion; prefer that live
// value, since this constant goes stale when the terms change.
const AdminSiteSearchPoolTermsVersion = "2026-11-18"

// SiteSearchPoolNotJoinedCode is the problem code a 403 carries when a tenant that has not joined
// the shared search pool reads it.
const SiteSearchPoolNotJoinedCode = "site_search_pool_not_joined"

// SiteSearchPoolSiteBoundCode is the problem code a 403 carries when a credential bound to one Site
// reads or changes the tenant's search pool setting.
const SiteSearchPoolSiteBoundCode = "site_search_pool_site_bound"

// SiteSearchPoolSettingInvalidCode is the problem code a 400 carries when a setting change does
// not say joined true or false.
const SiteSearchPoolSettingInvalidCode = "site_search_pool_setting_invalid"

// SiteSearchPoolQueryInvalidCode is the problem code a 400 carries unless search is at most 100
// characters and limit 1 to 200.
const SiteSearchPoolQueryInvalidCode = "site_search_pool_query_invalid"

// ErrSearchPoolTermsVersionRequired refuses a join that names no terms version, before any request.
var ErrSearchPoolTermsVersionRequired = errors.New(
	"custd: joining the shared search pool requires the terms version the caller accepts")

// Validate refuses a join that names no terms version.
func (r AdminSiteSearchPoolRequest) Validate() error {
	if r.Joined && strings.TrimSpace(r.TermsVersion) == "" {
		return ErrSearchPoolTermsVersionRequired
	}
	return nil
}
