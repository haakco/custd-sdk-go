package custd

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

type SiteAIMode string

const (
	SiteAIOff      SiteAIMode = "off"
	SiteAIPlatform SiteAIMode = "platform"
	SiteAIOwnKey   SiteAIMode = "own-key"
)

// SiteAIProvider names the AI provider that holds the key. Platform mode is always DeepSeek.
type SiteAIProvider string

const (
	SiteAIProviderDeepSeek  SiteAIProvider = "deepseek"
	SiteAIProviderOpenAI    SiteAIProvider = "openai"
	SiteAIProviderAnthropic SiteAIProvider = "anthropic"
	SiteAIProviderGoogle    SiteAIProvider = "google"
	SiteAIProviderMeta      SiteAIProvider = "meta"
)

type SiteAIConsentAction string

const (
	SiteAIGrantConsent  SiteAIConsentAction = "grant"
	SiteAIRevokeConsent SiteAIConsentAction = "revoke"
)

type SiteAIUsagePeriod string

const (
	SiteAIUsageDay           SiteAIUsagePeriod = "day"
	SiteAIUsageMonth         SiteAIUsagePeriod = "month"
	SiteAIUsagePreviousMonth SiteAIUsagePeriod = "previous-month"
)

// SiteAIProduct identifies an approved product with attributed answer-sampling usage.
type SiteAIProduct string

const (
	SiteAIProductHosting SiteAIProduct = "hosting"
	SiteAIProductCustd   SiteAIProduct = "custd"
	SiteAIProductCB      SiteAIProduct = "cb"
	SiteAIProductAwthy   SiteAIProduct = "awthy"
)

var siteAIProductValues = map[SiteAIProduct]bool{
	SiteAIProductHosting: true, SiteAIProductCustd: true, SiteAIProductCB: true, SiteAIProductAwthy: true,
}

// Valid reports whether value is one of the SiteAIProduct values this SDK knows.
func (value SiteAIProduct) Valid() bool {
	return siteAIProductValues[value]
}

// SiteAIKeyStatus is what one own key is doing now.
type SiteAIKeyStatus string

const (
	SiteAIKeyChecking  SiteAIKeyStatus = "checking"
	SiteAIKeyInUse     SiteAIKeyStatus = "in-use"
	SiteAIKeyScheduled SiteAIKeyStatus = "scheduled"
	SiteAIKeyStandby   SiteAIKeyStatus = "standby"
	SiteAIKeyExpired   SiteAIKeyStatus = "expired"
	SiteAIKeyRefused   SiteAIKeyStatus = "refused"
	SiteAIKeyUnchecked SiteAIKeyStatus = "unchecked"
)

// SiteAIKeyCheckFailure says why an unchecked key's check could not finish.
type SiteAIKeyCheckFailure string

const (
	SiteAIKeyProviderUnavailable SiteAIKeyCheckFailure = "provider-unavailable"
	SiteAIKeyUnusableResponse    SiteAIKeyCheckFailure = "unusable-response"
	SiteAIKeyUnreadable          SiteAIKeyCheckFailure = "key-unreadable"
)

// SiteAIKeyRefusal says why the provider refused a key. It is absent when the reason is unknown.
type SiteAIKeyRefusal string

const (
	// SiteAIKeyRejected: the provider does not accept the key. Remove it and add a new key.
	SiteAIKeyRejected SiteAIKeyRefusal = "key-rejected"
	// SiteAIKeyAccessDenied: the key may not use the model. Check its project, permissions or region.
	SiteAIKeyAccessDenied SiteAIKeyRefusal = "access-denied"
	// SiteAIKeyNoCredit: the key's account has no credit or reached its spend limit.
	SiteAIKeyNoCredit SiteAIKeyRefusal = "no-credit"
)

// SiteAIKeyAttention asks the tenant to act on its keys.
type SiteAIKeyAttention string

const (
	SiteAIKeyExpiring   SiteAIKeyAttention = "key-expiring"
	SiteAIKeyNoneUsable SiteAIKeyAttention = "no-usable-key"
)

// SiteAIKey is one of the tenant's own provider keys. The key itself is never returned.
type SiteAIKey struct {
	UUID          string                `json:"uuid"`
	Provider      SiteAIProvider        `json:"provider"`
	AddedAt       time.Time             `json:"addedAt"`
	ActiveFrom    *time.Time            `json:"activeFrom,omitempty"`
	ActiveUntil   *time.Time            `json:"activeUntil,omitempty"`
	VerifiedAt    *time.Time            `json:"verifiedAt,omitempty"`
	RefusedAt     *time.Time            `json:"refusedAt,omitempty"`
	RefusalReason SiteAIKeyRefusal      `json:"refusalReason,omitempty"`
	CheckFailure  SiteAIKeyCheckFailure `json:"checkFailure,omitempty"`
	Status        SiteAIKeyStatus       `json:"status"`
}

// SiteAISettings contains the current tenant policy, the tenant's own keys and terms versions.
type SiteAISettings struct {
	Mode                 SiteAIMode         `json:"aiMode"`
	Provider             SiteAIProvider     `json:"aiProvider"`
	MonthlyCapUSDMicros  int64              `json:"monthlyCapUsdMicros"`
	Keys                 []SiteAIKey        `json:"keys"`
	KeyAttention         SiteAIKeyAttention `json:"keyAttention,omitempty"`
	OwnKeyAvailable      bool               `json:"ownKeyAvailable,omitempty"`
	CurrentTermsVersion  string             `json:"currentTermsVersion,omitempty"`
	AcceptedTermsVersion string             `json:"acceptedTermsVersion,omitempty"`
	ConsentAcceptedAt    *time.Time         `json:"consentAcceptedAt,omitempty"`
}

// SiteAISettingsRequest replaces the tenant policy. Own-key mode needs a usable or checking key
// of the chosen provider; add keys with AddAIKey. Omitting Provider keeps the current provider.
type SiteAISettingsRequest struct {
	Mode                SiteAIMode     `json:"aiMode"`
	Provider            SiteAIProvider `json:"aiProvider,omitempty"`
	MonthlyCapUSDMicros int64          `json:"monthlyCapUsdMicros"`
}

// SiteAIKeyRequest adds one own provider key, optionally valid only from ActiveFrom until
// ActiveUntil. Custd checks the key with one small provider call before using it.
type SiteAIKeyRequest struct {
	Provider    SiteAIProvider `json:"provider"`
	APIKey      string         `json:"apiKey"`
	ActiveFrom  *time.Time     `json:"activeFrom,omitempty"`
	ActiveUntil *time.Time     `json:"activeUntil,omitempty"`
}

type SiteAIConsentRequest struct {
	Action       SiteAIConsentAction `json:"action"`
	TermsVersion string              `json:"termsVersion,omitempty"`
}

// SiteAIUsageRow groups attempt counts, provider units and costs in USD micros.
type SiteAIUsageRow struct {
	TenantSlug             string        `json:"tenantSlug,omitempty"`
	Feature                string        `json:"feature"`
	SamplingProduct        SiteAIProduct `json:"samplingProduct,omitempty"`
	Provider               string        `json:"provider"`
	Method                 string        `json:"method"`
	Model                  string        `json:"model"`
	Payer                  string        `json:"payer"`
	PriceRevision          string        `json:"priceRevision"`
	Attempts               int64         `json:"attempts"`
	UnsettledAttempts      int64         `json:"unsettledAttempts"`
	UnknownCostAttempts    int64         `json:"unknownCostAttempts"`
	FailedAttempts         int64         `json:"failedAttempts"`
	NotSentAttempts        int64         `json:"notSentAttempts"`
	InputTokens            int64         `json:"inputTokens"`
	CachedInputTokens      int64         `json:"cachedInputTokens"`
	OutputTokens           int64         `json:"outputTokens"`
	Searches               int64         `json:"searches"`
	Pages                  int64         `json:"pages"`
	AudioMilliseconds      int64         `json:"audioMilliseconds"`
	ConfirmedCostUSDMicros int64         `json:"confirmedCostUsdMicros"`
	EstimatedCostUSDMicros int64         `json:"estimatedCostUsdMicros"`
	CapAccountedUSDMicros  int64         `json:"capAccountedUsdMicros"`
}

type SiteAIUsage struct {
	Period SiteAIUsagePeriod `json:"period"`
	From   time.Time         `json:"from"`
	Until  time.Time         `json:"until"`
	Rows   []SiteAIUsageRow  `json:"rows"`
}

type SiteAITenantUsage struct {
	SiteAIUsage
	Mode                    SiteAIMode `json:"aiMode"`
	MonthlyCapUSDMicros     int64      `json:"monthlyCapUsdMicros"`
	MonthlyCapUsedUSDMicros *int64     `json:"monthlyCapUsedUsdMicros,omitempty"`
}

type SiteAIPlatformUsage struct {
	SiteAIUsage
	SamplingMonthlyCapUSDMicros int64 `json:"samplingMonthlyCapUsdMicros"`
}

const siteAISettingsPath = siteDomainsPath + "/ai-settings"
const siteAIKeysPath = siteAISettingsPath + "/keys"
const siteAITenantUsagePath = siteDomainsPath + "/ai-usage"
const siteAIPlatformUsagePath = "/site-insights/ai-usage"

// GetAISettings reads the tenant's current AI policy and provider terms version.
func (c *SiteDomainAdminClient) GetAISettings(ctx context.Context) (*SiteAISettings, error) {
	var out SiteAISettings
	err := c.request(ctx, http.MethodGet, siteAISettingsPath, nil, &out)
	return &out, err
}

// SetAISettings replaces the tenant's AI mode, provider and cap.
func (c *SiteDomainAdminClient) SetAISettings(ctx context.Context, body SiteAISettingsRequest) (*SiteAISettings, error) {
	var out SiteAISettings
	err := c.request(ctx, http.MethodPut, siteAISettingsPath, body, &out)
	return &out, err
}

// AddAIKey adds one own provider key. The key is write-only.
func (c *SiteDomainAdminClient) AddAIKey(ctx context.Context, body SiteAIKeyRequest) (*SiteAISettings, error) {
	var out SiteAISettings
	err := c.request(ctx, http.MethodPost, siteAIKeysPath, body, &out)
	return &out, err
}

// RemoveAIKey deletes one own provider key.
func (c *SiteDomainAdminClient) RemoveAIKey(ctx context.Context, keyUUID string) (*SiteAISettings, error) {
	var out SiteAISettings
	err := c.request(ctx, http.MethodDelete, siteAIKeysPath+"/"+url.PathEscape(keyUUID), nil, &out)
	return &out, err
}

// CheckAIKey asks Custd to check an unchecked or refused key again.
func (c *SiteDomainAdminClient) CheckAIKey(ctx context.Context, keyUUID string) (*SiteAISettings, error) {
	var out SiteAISettings
	err := c.request(ctx, http.MethodPost, siteAIKeysPath+"/"+url.PathEscape(keyUUID)+"/check", nil, &out)
	return &out, err
}

// SetAIConsent records explicit acceptance of the supplied terms version or revokes consent.
func (c *SiteDomainAdminClient) SetAIConsent(ctx context.Context, body SiteAIConsentRequest) (*SiteAISettings, error) {
	var out SiteAISettings
	err := c.request(ctx, http.MethodPut, siteAISettingsPath+"/consent", body, &out)
	return &out, err
}

// GetAIUsage reads the tenant's current UTC month's AI usage.
func (c *SiteDomainAdminClient) GetAIUsage(ctx context.Context) (*SiteAITenantUsage, error) {
	var out SiteAITenantUsage
	err := c.request(ctx, http.MethodGet, siteAITenantUsagePath, nil, &out)
	return &out, err
}

// GetSiteAIUsage reads AI usage across tenants. It requires a system administrator.
// An empty period uses the server default.
func (c *SystemAdminClient) GetSiteAIUsage(ctx context.Context, period SiteAIUsagePeriod) (*SiteAIPlatformUsage, ResponseMetadata, error) {
	path := siteAIPlatformUsagePath
	if period != "" {
		path += "?" + url.Values{"period": {string(period)}}.Encode()
	}
	var out SiteAIPlatformUsage
	metadata, err := c.admin.requestWithMetadata(ctx, http.MethodGet, path, nil, &out)
	return &out, metadata, err
}
