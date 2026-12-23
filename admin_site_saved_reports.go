package custd

// AdminSiteMaxSavedReports is how many saved reports a domain keeps.
const AdminSiteMaxSavedReports = 20

// SavedSiteReportNameTakenCode is the problem code a 409 carries when the domain already has a
// saved report with that name.
const SavedSiteReportNameTakenCode = "saved_site_report_name_taken"

// SavedSiteReportLimitCode is the problem code a 409 carries once the domain keeps
// AdminSiteMaxSavedReports saved reports.
const SavedSiteReportLimitCode = "saved_site_report_limit"
