package custd

// SiteAnalyticsPropertyInvalidCode is the problem code a 400 carries when propertyId is not a GA4
// numeric property ID (123456789 or properties/123456789).
const SiteAnalyticsPropertyInvalidCode = "site_analytics_property_invalid"

// SiteAnalyticsConnectionNotFoundCode is the problem code a 404 carries when disconnecting a
// domain that has no GA4 property.
const SiteAnalyticsConnectionNotFoundCode = "site_analytics_connection_not_found"
