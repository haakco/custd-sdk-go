package custd

// SiteSearchNotConfiguredCode is the problem code a 409 carries when this Custd deployment has
// no account or key for the provider being connected.
const SiteSearchNotConfiguredCode = "site_search_not_configured"

// SiteSearchConnectionNotFoundCode is the problem code a 404 carries when disconnecting a
// provider the domain is not connected to.
const SiteSearchConnectionNotFoundCode = "site_search_connection_not_found"

// SiteSearchRetryNotFailingCode is the problem code a 409 carries when RetrySearchImport names a
// connection that is not failing: connect a revoked one again, and a pending or active one is
// already due on schedule.
const SiteSearchRetryNotFailingCode = "site_search_retry_not_failing"
