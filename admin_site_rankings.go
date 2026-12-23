package custd

// AdminSiteRankAll is the country or device that tracks every country or device.
const AdminSiteRankAll = "all"

// The devices a keyword can be tracked on besides AdminSiteRankAll.
const (
	AdminSiteRankDeviceDesktop = "desktop"
	AdminSiteRankDeviceMobile  = "mobile"
	AdminSiteRankDeviceTablet  = "tablet"
)

// AdminSiteRankSourceNotConnected is AdminSiteRankings.Source when no Search Console connection
// exists; otherwise Source is an AdminSiteSearchConnectionStatus.
const AdminSiteRankSourceNotConnected = "not_connected"

// Rank tracking limits and defaults.
const (
	AdminSiteMaxTrackedKeywords        = 50
	AdminSiteDefaultRankNotifyPosition = 10
	AdminSiteRankingsDefaultDays       = 28
	AdminSiteRankingsMaxDays           = 90
)

// SiteTrackedKeywordInvalidCode is the problem code a 400 carries for a bad keyword, country,
// device or notify position.
const SiteTrackedKeywordInvalidCode = "site_tracked_keyword_invalid"

// SiteTrackedKeywordLimitCode is the problem code a 409 carries once the Site tracks
// AdminSiteMaxTrackedKeywords keywords.
const SiteTrackedKeywordLimitCode = "site_tracked_keyword_limit"

// SiteTrackedKeywordDuplicateCode is the problem code a 409 carries when the domain already
// tracks the keyword in that country and device.
const SiteTrackedKeywordDuplicateCode = "site_tracked_keyword_duplicate"

// SiteTrackedKeywordNotFoundCode is the problem code a 404 carries when the domain does not track
// the keyword.
const SiteTrackedKeywordNotFoundCode = "site_tracked_keyword_not_found"

// SiteRankingsDaysInvalidCode is the problem code a 400 carries unless days is 1 to 90.
const SiteRankingsDaysInvalidCode = "site_rankings_days_invalid"
