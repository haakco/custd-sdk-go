package custd

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

// ErrApplicationTokenRefused reports an application access token that is not
// acceptable: malformed, wrongly signed, expired, or issued for another issuer,
// audience or environment. ErrApplicationTokenKeysUnavailable reports that the
// issuer's signing keys could not be read, so the token could not be checked.
var (
	ErrApplicationTokenRefused         = errors.New("custd: application token refused")
	ErrApplicationTokenKeysUnavailable = errors.New("custd: application token signing keys unavailable")
)

const (
	applicationAccessTokenPurpose  = "application_access"
	applicationPrincipalKind       = "application"
	applicationGroupPrefix         = "custd-group-"
	applicationAudienceSlugMax     = 48
	applicationTokenMaxBytes       = 16 << 10
	defaultApplicationTokenLeeway  = 30 * time.Second
	maxApplicationTokenLeeway      = 2 * time.Minute
	defaultApplicationKeysInterval = 15 * time.Minute
	minApplicationKeysRefetch      = 3 * time.Second
	applicationKeysFetchTimeout    = 5 * time.Second
)

// ApplicationTokenVerifierConfig names the one application a server accepts
// tokens for. Issuer, Audience and EnvironmentID are required.
type ApplicationTokenVerifierConfig struct {
	// Issuer is the Custd sign-in issuer, for example https://login.custd.com/.
	// A trailing slash is not significant.
	Issuer string
	// Audience is the application audience the access token is issued for (the
	// carrier audience), not the OAuth client ID.
	Audience string
	// EnvironmentID is the Custd environment the application serves. A token
	// from any other environment is refused.
	EnvironmentID string
	// JWKSURL defaults to the issuer's /.well-known/jwks.json.
	JWKSURL string
	// KeyRefreshInterval bounds how long signing keys are cached. Default 15m.
	KeyRefreshInterval time.Duration
	// Leeway is the allowed clock skew on expiry. Default 30s, at most 2m.
	Leeway time.Duration
	// HTTPClient reads the signing keys. Default has a 5s timeout.
	HTTPClient *http.Client
}

// ApplicationPrincipal is the signed-in person a verified application access
// token acts for. Subject is the stable application principal ID: key accounts
// by (issuer, Subject). OrganisationID is the one organisation this token was
// issued for; a person in several organisations switches by getting a new token.
type ApplicationPrincipal struct {
	Subject        string
	EnvironmentID  string
	OrganisationID string
	Role           string
	Roles          []string
	Permissions    []string
	ACR            string
	AuthTime       time.Time
	// AMR lists the authentication methods, when the token carries them.
	AMR       []string
	Groups    []string
	ExpiresAt time.Time
}

// HasPermission reports whether the principal holds perm.
func (p ApplicationPrincipal) HasPermission(perm string) bool {
	return perm != "" && slices.Contains(p.Permissions, perm)
}

// HasAnyPermission reports whether the principal holds at least one permission
// in perms.
func (p ApplicationPrincipal) HasAnyPermission(perms ...string) bool {
	for _, perm := range perms {
		if p.HasPermission(perm) {
			return true
		}
	}
	return false
}

// HasAllPermissions reports whether the principal holds every permission in
// perms.
func (p ApplicationPrincipal) HasAllPermissions(perms ...string) bool {
	for _, perm := range perms {
		if !p.HasPermission(perm) {
			return false
		}
	}
	return true
}

// ApplicationTokenVerifier checks Custd application access tokens offline
// against the issuer's published signing keys. It is safe for concurrent use.
//
// An offline check trusts a token until it expires (Custd issues 270-second
// access tokens). Use CheckApplicationAuthority when a withdrawal must take
// effect immediately.
type ApplicationTokenVerifier struct {
	issuer        string
	audience      string
	environmentID string
	requiredGroup string
	leeway        time.Duration
	keys          *applicationSigningKeys
	now           func() time.Time
}

// NewApplicationTokenVerifier validates the configuration. It does not contact
// the issuer; signing keys are read on first use.
func NewApplicationTokenVerifier(config ApplicationTokenVerifierConfig) (*ApplicationTokenVerifier, error) {
	issuer := strings.TrimRight(strings.TrimSpace(config.Issuer), "/")
	audience := strings.TrimSpace(config.Audience)
	environmentID := strings.ToLower(strings.TrimSpace(config.EnvironmentID))
	if issuer == "" || audience == "" || environmentID == "" {
		return nil, errors.New("custd: application token verifier requires Issuer, Audience and EnvironmentID")
	}
	jwksURL := strings.TrimSpace(config.JWKSURL)
	if jwksURL == "" {
		jwksURL = issuer + "/.well-known/jwks.json"
	}
	if !isSecureOrLocalHTTP(issuer) || !isSecureOrLocalHTTP(jwksURL) {
		return nil, errors.New("custd: issuer and JWKS URL must use https unless they target localhost")
	}
	leeway := config.Leeway
	if leeway <= 0 {
		leeway = defaultApplicationTokenLeeway
	}
	if leeway > maxApplicationTokenLeeway {
		return nil, fmt.Errorf("custd: application token leeway must be at most %s", maxApplicationTokenLeeway)
	}
	verifier := &ApplicationTokenVerifier{
		issuer: issuer, audience: audience, environmentID: environmentID,
		requiredGroup: applicationAudienceGroup(environmentID, audience),
		leeway:        leeway, now: time.Now,
	}
	verifier.keys = newApplicationSigningKeys(jwksURL, config.HTTPClient, config.KeyRefreshInterval, func() time.Time {
		return verifier.now()
	})
	return verifier, nil
}

// Verify checks the token's signature, issuer, audience, expiry, environment
// and audience group, and returns the principal it acts for. A refusal wraps
// ErrApplicationTokenRefused; an unreadable key set wraps
// ErrApplicationTokenKeysUnavailable. Neither error contains the token.
func (v *ApplicationTokenVerifier) Verify(ctx context.Context, token string) (ApplicationPrincipal, error) {
	parts, header, err := splitApplicationToken(token)
	if err != nil {
		return ApplicationPrincipal{}, err
	}
	key, err := v.keys.key(ctx, header.KeyID)
	if err != nil {
		return ApplicationPrincipal{}, err
	}
	if err := verifyRS256(key, parts); err != nil {
		return ApplicationPrincipal{}, err
	}
	claims, err := decodeApplicationClaims(parts[1])
	if err != nil {
		return ApplicationPrincipal{}, err
	}
	if reason := v.refusal(&claims); reason != "" {
		return ApplicationPrincipal{}, fmt.Errorf("%w: %s", ErrApplicationTokenRefused, reason)
	}
	return claims.principal(), nil
}

type applicationTokenHeader struct {
	Algorithm string `json:"alg"`
	KeyID     string `json:"kid"`
}

// applicationAccessTokenClaims is the signed access token. Custd's token hook
// claims sit under Hydra's `ext` object; the registered claims are top-level.
type applicationAccessTokenClaims struct {
	Issuer      string               `json:"iss"`
	Subject     string               `json:"sub"`
	Audience    applicationAudiences `json:"aud"`
	ExpiresAt   int64                `json:"exp"`
	NotBefore   int64                `json:"nbf"`
	AuthTime    int64                `json:"auth_time"`
	ACR         string               `json:"acr"`
	AMR         []string             `json:"amr"`
	Roles       []string             `json:"application_roles"`
	Permissions []string             `json:"permissions"`
	Extension   struct {
		EnvironmentID  string   `json:"environment_id"`
		OrganisationID string   `json:"organisation_id"`
		PrincipalKind  string   `json:"principal_kind"`
		PrincipalID    string   `json:"application_principal_id"`
		Role           string   `json:"application_role"`
		Roles          []string `json:"application_roles"`
		Permissions    []string `json:"permissions"`
		TokenPurpose   string   `json:"token_purpose"`
		Groups         []string `json:"groups"`
		AMR            []string `json:"amr"`
		ACR            string   `json:"acr"`
		AuthTime       int64    `json:"auth_time"`
	} `json:"ext"`
}

// applicationAudiences accepts the JWT `aud` claim as a string or a list.
type applicationAudiences []string

func (a *applicationAudiences) UnmarshalJSON(data []byte) error {
	var single string
	if err := json.Unmarshal(data, &single); err == nil {
		*a = applicationAudiences{single}
		return nil
	}
	var list []string
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	*a = list
	return nil
}

func splitApplicationToken(token string) ([]string, applicationTokenHeader, error) {
	var header applicationTokenHeader
	token = strings.TrimSpace(token)
	if token == "" || len(token) > applicationTokenMaxBytes {
		return nil, header, fmt.Errorf("%w: token is empty or too large", ErrApplicationTokenRefused)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, header, fmt.Errorf("%w: token is not a signed JWT", ErrApplicationTokenRefused)
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || json.Unmarshal(raw, &header) != nil {
		return nil, header, fmt.Errorf("%w: token header is malformed", ErrApplicationTokenRefused)
	}
	if header.Algorithm != "RS256" || header.KeyID == "" {
		return nil, header, fmt.Errorf("%w: token must be RS256 with a key ID", ErrApplicationTokenRefused)
	}
	return parts, header, nil
}

func verifyRS256(key *rsa.PublicKey, parts []string) error {
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return fmt.Errorf("%w: token signature is malformed", ErrApplicationTokenRefused)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], signature) != nil {
		return fmt.Errorf("%w: token signature is invalid", ErrApplicationTokenRefused)
	}
	return nil
}

func decodeApplicationClaims(payload string) (applicationAccessTokenClaims, error) {
	var claims applicationAccessTokenClaims
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil || json.Unmarshal(raw, &claims) != nil {
		return claims, fmt.Errorf("%w: token claims are malformed", ErrApplicationTokenRefused)
	}
	return claims, nil
}

// refusal names the first failed check, or "" when the token is acceptable.
func (v *ApplicationTokenVerifier) refusal(claims *applicationAccessTokenClaims) string {
	now := v.now()
	ext := &claims.Extension
	switch {
	case strings.TrimRight(claims.Issuer, "/") != v.issuer:
		return "issuer mismatch"
	case !slices.Equal(claims.Audience, applicationAudiences{v.audience}):
		return "audience mismatch"
	case claims.ExpiresAt == 0 || now.After(time.Unix(claims.ExpiresAt, 0).Add(v.leeway)):
		return "token expired"
	case claims.NotBefore != 0 && now.Add(v.leeway).Before(time.Unix(claims.NotBefore, 0)):
		return "token not yet valid"
	case ext.PrincipalKind != applicationPrincipalKind || ext.TokenPurpose != applicationAccessTokenPurpose:
		return "not an application access token"
	case !strings.EqualFold(ext.EnvironmentID, v.environmentID):
		return "environment mismatch"
	case !slices.Contains(ext.Groups, v.requiredGroup):
		return "audience group missing"
	case claims.Subject == "" || claims.Subject != ext.PrincipalID || ext.OrganisationID == "":
		return "principal incomplete"
	}
	return ""
}

func (c *applicationAccessTokenClaims) principal() ApplicationPrincipal {
	amr := c.AMR
	if len(amr) == 0 {
		amr = c.Extension.AMR
	}
	roles := c.Extension.Roles
	if len(roles) == 0 {
		roles = c.Roles
	}
	if len(roles) == 0 && c.Extension.Role != "" {
		roles = []string{c.Extension.Role}
	}
	permissions := c.Extension.Permissions
	if len(permissions) == 0 {
		permissions = c.Permissions
	}
	acr := c.ACR
	if acr == "" {
		acr = c.Extension.ACR
	}
	authTimeUnix := c.AuthTime
	if authTimeUnix <= 0 {
		authTimeUnix = c.Extension.AuthTime
	}
	var authTime time.Time
	if authTimeUnix > 0 {
		authTime = time.Unix(authTimeUnix, 0).UTC()
	}
	return ApplicationPrincipal{
		Subject: c.Subject, EnvironmentID: c.Extension.EnvironmentID,
		OrganisationID: c.Extension.OrganisationID, Role: c.Extension.Role,
		Roles: slices.Clone(roles), Permissions: slices.Clone(permissions),
		ACR: acr, AuthTime: authTime,
		AMR: slices.Clone(amr), Groups: slices.Clone(c.Extension.Groups),
		ExpiresAt: time.Unix(c.ExpiresAt, 0).UTC(),
	}
}

// applicationAudienceGroup is the group Custd derives for one environment and
// audience: custd-group-<environmentID>-<audienceSlug>. An audience over 48
// characters is shortened and suffixed with a digest, as Custd does.
func applicationAudienceGroup(environmentID, audience string) string {
	slug := audience
	if len(audience) > applicationAudienceSlugMax {
		sum := sha256.Sum256([]byte(audience))
		slug = strings.Trim(audience[:applicationAudienceSlugMax], "-") + "-" + hex.EncodeToString(sum[:4])
	}
	return applicationGroupPrefix + strings.ToLower(environmentID) + "-" + slug
}
