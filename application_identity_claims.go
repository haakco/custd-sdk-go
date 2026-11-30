package custd

// Scopes an application client may request beyond sign-in (`openid`). Each releases
// the OIDC standard claims named for it on the ID token and userinfo. Request only
// the scopes the application needs.
const (
	ApplicationProfileScope = "profile"
	ApplicationEmailScope   = "email"
	ApplicationPhoneScope   = "phone"
	ApplicationAddressScope = "address"
)

// ApplicationIdentityClaims are the OIDC standard claims Custd issues on an
// application ID token and serves from userinfo. A claim is absent when its scope
// was not granted, its field is hidden from the application, or it has no value.
// Subject is the application principal ID: key accounts by (issuer, subject), never
// by Email, and trust Email only when EmailVerified is true.
type ApplicationIdentityClaims struct {
	Subject    string `json:"sub"`
	Name       string `json:"name,omitempty"`
	GivenName  string `json:"given_name,omitempty"`
	FamilyName string `json:"family_name,omitempty"`
	// Picture is only a public http(s) URL; a Custd-managed photo issues none.
	Picture string `json:"picture,omitempty"`
	Locale  string `json:"locale,omitempty"`
	// Zoneinfo is an IANA time zone name.
	Zoneinfo string `json:"zoneinfo,omitempty"`
	// UpdatedAt is the newest issued profile value, in epoch seconds.
	UpdatedAt     int64  `json:"updated_at,omitempty"`
	Email         string `json:"email,omitempty"`
	EmailVerified *bool  `json:"email_verified,omitempty"`
	// PhoneNumber is E.164; PhoneNumberVerified is false until Custd verifies phones.
	PhoneNumber         string                           `json:"phone_number,omitempty"`
	PhoneNumberVerified *bool                            `json:"phone_number_verified,omitempty"`
	Address             *ApplicationIdentityAddressClaim `json:"address,omitempty"`
}

// ApplicationIdentityAddressClaim is the OIDC address claim. Its keys are snake_case,
// unlike the profile API's ApplicationProfileAddress.
type ApplicationIdentityAddressClaim struct {
	StreetAddress string `json:"street_address,omitempty"`
	Locality      string `json:"locality,omitempty"`
	Region        string `json:"region,omitempty"`
	PostalCode    string `json:"postal_code,omitempty"`
	Country       string `json:"country,omitempty"`
	Formatted     string `json:"formatted,omitempty"`
}
