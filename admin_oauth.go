package custd

// PurposeSiteInsights mints a credential that manages one existing Site's Site Insights domains.
const PurposeSiteInsights = "site_insights"

// PurposeTelemetry mints a credential that can only send the telemetry of one existing Site: pass SiteUUID with it.
// Custd takes the Site from the credential, so the telemetry itself need not name one.
const PurposeTelemetry = "telemetry"

// PurposeProtectedDomains mints the credential a hosting platform uses to sync protected
// domain names. Only platform operators may create one.
const PurposeProtectedDomains = "protected_domains"
