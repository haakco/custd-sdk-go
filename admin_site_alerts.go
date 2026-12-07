package custd

import (
	"context"
	"net/http"
	"net/url"
)

// AdminSiteAlertDestination is where one Site's finding and outage alerts go. An empty
// EmailRecipient means the tenant's own alert destinations; a set one emails that Site's alerts
// there instead, so a reseller can alert the customer whose site it is.
type AdminSiteAlertDestination struct {
	SiteUUID       string               `json:"siteUuid"`
	EmailRecipient string               `json:"emailRecipient,omitempty"`
	ErrorAlerts    *SiteErrorAlertRoute `json:"errorAlerts,omitempty"`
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

type adminSiteAlertDestinationRequest struct {
	EmailRecipient string `json:"emailRecipient"`
}

const siteAlertsPath = siteDomainsPath + "/alert-destination"

// GetAlertDestination returns a Site's alert address. A site-bound credential may pass an empty
// siteUUID for its own Site.
func (c *SiteDomainAdminClient) GetAlertDestination(ctx context.Context, siteUUID string) (*AdminSiteAlertDestination, error) {
	var destination AdminSiteAlertDestination
	err := c.request(ctx, http.MethodGet, siteAlertsPathFor(siteUUID), nil, &destination)
	return &destination, err
}

// ListAlertDestinations returns every Site's alert address and who its error alerts reach.
func (c *SiteDomainAdminClient) ListAlertDestinations(ctx context.Context) (*AdminSiteAlertDestinationList, error) {
	var list AdminSiteAlertDestinationList
	err := c.request(ctx, http.MethodGet, siteDomainsPath+"/alert-destinations", nil, &list)
	return &list, err
}

// SetAlertDestination emails a Site's alerts to emailRecipient, or sends them to the tenant's
// destinations again when it is empty. A site-bound credential may pass an empty siteUUID.
func (c *SiteDomainAdminClient) SetAlertDestination(
	ctx context.Context, siteUUID, emailRecipient string,
) (*AdminSiteAlertDestination, error) {
	var destination AdminSiteAlertDestination
	err := c.request(ctx, http.MethodPut, siteAlertsPathFor(siteUUID),
		adminSiteAlertDestinationRequest{EmailRecipient: emailRecipient}, &destination)
	return &destination, err
}

func siteAlertsPathFor(siteUUID string) string {
	if siteUUID == "" {
		return siteAlertsPath
	}
	return siteAlertsPath + "?" + url.Values{"siteUuid": {siteUUID}}.Encode()
}
