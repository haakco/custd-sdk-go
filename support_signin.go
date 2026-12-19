package custd

import (
	"encoding/base64"
	"encoding/json"
	"strings"
)

// SupportActor holds the account and acting user extracted from a verified Custd sign-in token.
type SupportActor struct {
	Account SupportAccount   `json:"account"`
	User    SupportActorUser `json:"user"`
}

// SupportActorFromSignInToken decodes a Custd sign-in JWT's claims, populates the Support account
// and acting user, and refuses any token whose environment claim is missing or does not match
// expectedEnvironmentUUID. Callers must verify the token signature/expiry via Custd sign-in
// before calling this helper.
func SupportActorFromSignInToken(token, expectedEnvironmentUUID string) (*SupportActor, error) {
	expectedEnv := strings.TrimSpace(expectedEnvironmentUUID)
	if expectedEnv == "" {
		return nil, validationErrorf("custd support: expectedEnvironmentUUID is required")
	}
	claims, err := decodeJWTPayloadClaims(token)
	if err != nil {
		return nil, err
	}
	tokenEnv := firstStringClaim(claims, "env_id", "environment_id", "environmentId")
	if tokenEnv == "" {
		return nil, validationErrorf("custd support: sign-in token is missing environment claim")
	}
	if !strings.EqualFold(tokenEnv, expectedEnv) {
		return nil, validationErrorf("custd support: sign-in token environment %q does not match expected environment %q", tokenEnv, expectedEnv)
	}
	accountID := firstStringClaim(claims, "org_id", "organisation_id", "organization_id", "orgId", "organisationId")
	if accountID == "" {
		return nil, validationErrorf("custd support: sign-in token is missing organisation/account claim")
	}
	userID := firstStringClaim(claims, "user_id", "sub", "userId")
	if userID == "" {
		return nil, validationErrorf("custd support: sign-in token is missing user claim")
	}
	return &SupportActor{
		Account: SupportAccount{
			ID:   accountID,
			Name: firstStringClaim(claims, "org_name", "organisation_name", "organization_name", "orgName", "organisationName"),
		},
		User: SupportActorUser{
			ID:            userID,
			Name:          firstStringClaim(claims, "name", "display_name", "preferred_username"),
			Email:         firstStringClaim(claims, "email"),
			EmailVerified: firstBoolClaim(claims, "email_verified", "emailVerified"),
		},
	}, nil
}

func decodeJWTPayloadClaims(raw string) (map[string]any, error) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) > 7 && strings.EqualFold(trimmed[:7], "Bearer ") {
		trimmed = strings.TrimSpace(trimmed[7:])
	}
	parts := strings.Split(trimmed, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return nil, validationErrorf("custd support: sign-in token must be a compact JWT")
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return nil, validationErrorf("custd support: decode sign-in token payload: %v", err)
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil || claims == nil {
		return nil, validationErrorf("custd support: sign-in token payload must be a JSON object")
	}
	return claims, nil
}

func firstStringClaim(claims map[string]any, keys ...string) string {
	for _, key := range keys {
		if raw, ok := claims[key]; ok {
			if s, ok := raw.(string); ok {
				if trimmed := strings.TrimSpace(s); trimmed != "" {
					return trimmed
				}
			}
		}
	}
	return ""
}

func firstBoolClaim(claims map[string]any, keys ...string) bool {
	for _, key := range keys {
		if raw, ok := claims[key]; ok {
			if b, ok := raw.(bool); ok {
				return b
			}
		}
	}
	return false
}
