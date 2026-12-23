package custd

// The paging bounds of ListAuditPages.
const (
	AdminSiteAuditPagesDefaultLimit = 50
	AdminSiteAuditPagesMaxLimit     = 200
)

// AdminSiteLighthouseMaxExtraPages is how many pages beyond the home page Lighthouse measures.
const AdminSiteLighthouseMaxExtraPages = 5

// SiteLighthousePageNotExtraCode is the problem code a 400 carries when a Lighthouse page is not
// on the domain's host or is its home page.
const SiteLighthousePageNotExtraCode = "site_lighthouse_page_not_extra"
