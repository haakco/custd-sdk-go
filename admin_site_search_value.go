package custd

// The values of AdminSiteFindingImpact.Status and of a source's or period's Status (measured or
// insufficient).
const (
	AdminSiteSearchImpactOpen AdminSiteSearchImpactStatus = "open"
)

// The bounds of GetFindingSearchImpact's days.
const (
	AdminSiteSearchImpactDefaultDays = 28
	AdminSiteSearchImpactMinDays     = 7
	AdminSiteSearchImpactMaxDays     = 90
)

// The bounds of GetSearchValue: days, goals per request and pages returned.
const (
	AdminSiteSearchValueDefaultDays = 28
	AdminSiteSearchValueMaxDays     = 90
	AdminSiteSearchValueMaxGoals    = 5
	AdminSiteSearchValuePages       = 50
)
