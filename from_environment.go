package custd

import (
	"fmt"
	"os"
	"strings"
)

const (
	envCustdAPIURL                    = "CUSTD_API_URL"
	envCustdTokenURL                  = "CUSTD_TOKEN_URL"
	envCustdAPIAudience               = "CUSTD_API_AUDIENCE"
	envCustdAppClientID               = "CUSTD_APP_CLIENT_ID"
	envCustdAppClientSecret           = "CUSTD_APP_CLIENT_SECRET"
	envCustdEnvironmentID             = "CUSTD_ENVIRONMENT_ID"
	envCustdIssuer                    = "CUSTD_ISSUER"
	envCustdApplicationAudience       = "CUSTD_APPLICATION_AUDIENCE"
	envCustdApplicationNativeAudience = "CUSTD_APPLICATION_NATIVE_AUDIENCE"
	envCustdErrorWriteKey             = "CUSTD_ERROR_WRITE_KEY"
)

// FromEnvironment constructs a CustdClient configured for a running application
// server from process environment variables.
func FromEnvironment() (*CustdClient, error) {
	return FromEnvironmentLookup(os.Getenv)
}

// FromEnvironmentLookup constructs a CustdClient from the provided environment
// lookup function. It fails with an explicit error listing every missing
// required variable name.
func FromEnvironmentLookup(getenv func(string) string) (*CustdClient, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	read := func(name string) string {
		return strings.TrimSpace(getenv(name))
	}

	required := []struct {
		name  string
		value string
	}{
		{name: envCustdAPIURL, value: read(envCustdAPIURL)},
		{name: envCustdTokenURL, value: read(envCustdTokenURL)},
		{name: envCustdAPIAudience, value: read(envCustdAPIAudience)},
		{name: envCustdAppClientID, value: read(envCustdAppClientID)},
		{name: envCustdAppClientSecret, value: read(envCustdAppClientSecret)},
		{name: envCustdEnvironmentID, value: read(envCustdEnvironmentID)},
	}

	missing := make([]string, 0, len(required))
	for _, entry := range required {
		if entry.value == "" {
			missing = append(missing, entry.name)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("custd: missing required environment variables: %s", strings.Join(missing, ", "))
	}

	apiURL := required[0].value
	tokenURL := required[1].value
	if !isSecureOrLocalHTTP(apiURL) {
		return nil, fmt.Errorf("custd: %s must use https unless it targets localhost", envCustdAPIURL)
	}
	if !isSecureOrLocalHTTP(tokenURL) {
		return nil, fmt.Errorf("custd: %s must use https unless it targets localhost", envCustdTokenURL)
	}

	issuer := read(envCustdIssuer)
	if issuer != "" && !isSecureOrLocalHTTP(issuer) {
		return nil, fmt.Errorf("custd: %s must use https unless it targets localhost", envCustdIssuer)
	}

	cfg := &ClientConfig{
		BaseURL:                   apiURL,
		TokenURL:                  tokenURL,
		Audience:                  required[2].value,
		ClientID:                  required[3].value,
		ClientSecret:              required[4].value,
		EnvironmentID:             required[5].value,
		Issuer:                    issuer,
		ApplicationAudience:       read(envCustdApplicationAudience),
		ApplicationNativeAudience: read(envCustdApplicationNativeAudience),
		ErrorWriteKey:             read(envCustdErrorWriteKey),
	}
	return NewClient(cfg), nil
}
