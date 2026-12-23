package custd

// The kinds of AdminSiteNextAction, in the order Custd ranks them: proving ownership, an open
// outage, the certificate, search access, serious findings, first-run setup, then findings worth
// fixing. Custd may add kinds; show one this SDK does not name by its Title and Why.
const (
	AdminSiteNextActionVerify            = "verify"
	AdminSiteNextActionOutage            = "outage"
	AdminSiteNextActionCertificate       = "certificate"
	AdminSiteNextActionReconnectSearch   = "reconnect-search"
	AdminSiteNextActionFinding           = "finding"
	AdminSiteNextActionFirstAuditPending = "first-audit-pending"
	AdminSiteNextActionConnectSearch     = "connect-search"
)

// The places of AdminSiteNextActionTarget.Place: the ownership proof steps, the uptime and
// certificate section, search settings, the latest audit, a finding group (FindingUUID) or one
// page (PageURL). Custd may add places.
const (
	AdminSiteNextActionPlaceOwnership      = "ownership"
	AdminSiteNextActionPlaceUptime         = "uptime"
	AdminSiteNextActionPlaceSearchSettings = "search-settings"
	AdminSiteNextActionPlaceAudit          = "audit"
	AdminSiteNextActionPlaceFinding        = "finding"
	AdminSiteNextActionPlacePage           = "page"
)

// The values of AdminSiteNextActions.NotChecked: what Custd cannot check yet.
const (
	AdminSiteNotCheckedUptime = "uptime"
	AdminSiteNotCheckedAudit  = "audit"
	AdminSiteNotCheckedSearch = "search"
)

// AdminSiteNextActionsMax is how many actions a next-actions read returns.
const AdminSiteNextActionsMax = 3
