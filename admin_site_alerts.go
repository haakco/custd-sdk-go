package custd

import (
	"context"
	"net/http"
	"net/url"
)

// AdminSiteAlertDestination is where one Site's finding, outage and error alerts go. With no
// Recipients the tenant's own alert destinations apply; with some, the Site's alerts are emailed to
// those company members instead, so a reseller can alert the member who looks after the site.
type AdminSiteAlertDestination struct {
	SiteUUID    string               `json:"siteUuid"`
	Recipients  []AlertMember        `json:"recipients"`
	ErrorAlerts *SiteErrorAlertRoute `json:"errorAlerts,omitempty"`
}

// SiteErrorAlertRoute describes the effective destination without exposing recipient addresses.
type SiteErrorAlertRoute struct {
	Source         string `json:"source"`
	Channel        string `json:"channel,omitempty"`
	RecipientCount int    `json:"recipientCount"`
}

// AdminSiteAlertDestinationList is every Site's alert destination.
type AdminSiteAlertDestinationList struct {
	Destinations []AdminSiteAlertDestination `json:"destinations"`
}

// AdminSiteAlertDestinationRequest names the company members, by user UUID, who receive a Site's
// alerts. An empty list sends them to the tenant's destinations again.
type AdminSiteAlertDestinationRequest struct {
	MemberUUIDs []string `json:"memberUuids"`
}

const siteAlertsPath = siteDomainsPath + "/alert-destination"

// GetAlertDestination returns a Site's alert recipients. A site-bound credential may pass an empty
// siteUUID for its own Site.
func (c *SiteDomainAdminClient) GetAlertDestination(ctx context.Context, siteUUID string) (*AdminSiteAlertDestination, error) {
	var destination AdminSiteAlertDestination
	err := c.request(ctx, http.MethodGet, siteAlertsPathFor(siteUUID), nil, &destination)
	return &destination, err
}

// ListAlertDestinations returns every Site's alert recipients and who its error alerts reach.
func (c *SiteDomainAdminClient) ListAlertDestinations(ctx context.Context) (*AdminSiteAlertDestinationList, error) {
	var list AdminSiteAlertDestinationList
	err := c.request(ctx, http.MethodGet, siteDomainsPath+"/alert-destinations", nil, &list)
	return &list, err
}

// SetAlertDestination emails a Site's alerts to the named members, or sends them to the tenant's
// destinations again when the list is empty. A site-bound credential may pass an empty siteUUID.
// A UUID that is not a current company member is refused with alert_member_unknown.
func (c *SiteDomainAdminClient) SetAlertDestination(
	ctx context.Context, siteUUID string, request AdminSiteAlertDestinationRequest,
) (*AdminSiteAlertDestination, error) {
	if request.MemberUUIDs == nil {
		request.MemberUUIDs = []string{}
	}
	var destination AdminSiteAlertDestination
	err := c.request(ctx, http.MethodPut, siteAlertsPathFor(siteUUID), request, &destination)
	return &destination, err
}

func siteAlertsPathFor(siteUUID string) string {
	if siteUUID == "" {
		return siteAlertsPath
	}
	return siteAlertsPath + "?" + url.Values{"siteUuid": {siteUUID}}.Encode()
}
