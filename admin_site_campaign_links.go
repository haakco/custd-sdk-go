package custd

// AdminSiteMaxCampaignLinks is how many active campaign links a domain keeps.
const AdminSiteMaxCampaignLinks = 500

// SiteCampaignLinkTakenCode is the problem code a 409 carries when the domain already has an
// active link with the same tagged URL.
const SiteCampaignLinkTakenCode = "site_campaign_link_taken"

// SiteCampaignLinkLimitCode is the problem code a 409 carries once the domain keeps
// AdminSiteMaxCampaignLinks active links; archive one first.
const SiteCampaignLinkLimitCode = "site_campaign_link_limit"
