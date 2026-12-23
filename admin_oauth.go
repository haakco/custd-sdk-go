package custd

import "time"

type AdminOAuthClientCreate struct {
	ClientID    string   `json:"clientId"`
	DisplayName string   `json:"displayName,omitempty"`
	CompanySlug string   `json:"companySlug"`
	Scopes      []string `json:"scopes"`
	// PurposeProfile lets Custd derive the least-privilege scope set and the
	// matching client profile, so a caller states intent rather than scopes.
	Environment    string `json:"environment,omitempty"`
	Profile        string `json:"profile,omitempty"`
	PurposeProfile string `json:"purposeProfile,omitempty"`
	// SiteUUID is the Site a PurposeSiteInsights credential manages; only that purpose takes it.
	SiteUUID string `json:"siteUuid,omitempty"`
	// Roles are the role slugs, built-in or company-defined, a tenant machine credential holds.
	// A tenant credential without a PurposeProfile sends Roles instead of Scopes; Scopes and
	// Profile remain for platform profiles.
	Roles []string `json:"roles,omitempty"`
	// Permissions narrows the credential to this subset of its roles' permissions; empty means
	// the whole roles.
	Permissions []string `json:"permissions,omitempty"`
}

// PurposeSiteInsights mints a credential that manages one existing Site's Site Insights domains.
const PurposeSiteInsights = "site_insights"

// PurposeProtectedDomains mints the credential a hosting platform uses to sync protected
// domain names. Only platform operators may create one.
const PurposeProtectedDomains = "protected_domains"

type AdminOAuthClient struct {
	ClientID       string   `json:"clientId"`
	DisplayName    string   `json:"displayName,omitempty"`
	CompanySlug    string   `json:"companySlug"`
	Environment    string   `json:"environment,omitempty"`
	Scopes         []string `json:"scopes"`
	Profile        string   `json:"profile"`
	PurposeProfile string   `json:"purposeProfile,omitempty"`
	// Roles are the role slugs a tenant machine credential holds; Permissions, when set,
	// narrows it to that subset of their permissions.
	Roles       []string `json:"roles,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
	// CreatedAt tells apart two clients issued the same ID; a machine access override belongs to
	// one of them.
	CreatedAt time.Time `json:"createdAt,omitzero"`
}

// OAuthClientLoginSetup is what a login client must be configured with. It carries no
// secret by construction, because a public client has none.
type OAuthClientLoginSetup struct {
	ClientID     string   `json:"clientId"`
	ProfileName  string   `json:"profileName"`
	APIURL       string   `json:"apiUrl"`
	IssuerURL    string   `json:"issuerUrl"`
	Audience     string   `json:"audience"`
	Scopes       []string `json:"scopes"`
	RedirectURIs []string `json:"redirectUris"`
	// ConfigInitCommand is the ready-to-run configuration line. It carries every value the
	// client needs, so nothing has to be filled in by hand.
	ConfigInitCommand string `json:"configInitCommand"`
}

type AdminOAuthClientCreateResponse struct {
	ClientID       string   `json:"clientId"`
	DisplayName    string   `json:"displayName,omitempty"`
	CompanySlug    string   `json:"companySlug"`
	Scopes         []string `json:"scopes"`
	Profile        string   `json:"profile"`
	PurposeProfile string   `json:"purposeProfile,omitempty"`
	// Roles are the role slugs a tenant machine credential holds; Permissions, when set,
	// narrows it to that subset of their permissions.
	Roles       []string `json:"roles,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
	// ClientSecret is empty for a public client, which has no secret.
	ClientSecret string `json:"clientSecret,omitempty"`
	// LoginSetup is present instead of ClientSecret for a public login client: it has no
	// secret, and what the caller needs is the configuration to run.
	LoginSetup *OAuthClientLoginSetup `json:"loginSetup,omitempty"`
}

type AdminOAuthClientList struct {
	Clients []AdminOAuthClient `json:"clients"`
}

type AdminOAuthClientSecretResponse struct {
	ClientSecret string `json:"clientSecret"`
}

// AdminOAuthClientUpdateScopesRequest matches Stage 1 contract: scope profile
// governs the scope set; explicit Scopes overrides when provided.
type AdminOAuthClientUpdateScopesRequest struct {
	CompanySlug string   `json:"companySlug,omitempty"`
	Profile     string   `json:"profile,omitempty"`
	Scopes      []string `json:"scopes"`
}

// AdminOAuthClientRolesRequest replaces the roles a tenant machine credential holds.
type AdminOAuthClientRolesRequest struct {
	Roles []string `json:"roles"`
	// Permissions narrows the credential to this subset of its roles' permissions; empty means
	// the whole roles.
	Permissions []string `json:"permissions,omitempty"`
	// Capabilities are the credential's own capabilities that are not role permissions, today
	// only site_domains.attest. Nil leaves them unchanged; a non-nil slice, even empty,
	// replaces them.
	Capabilities *[]string `json:"capabilities,omitempty"`
}
