package custd

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestSiteAIClient(t *testing.T) {
	const tenantBase = "http://localhost:8080/api/v1/site-domains"
	var fixture struct {
		Settings, Revoked, TenantUsage, PlatformUsage json.RawMessage
	}
	if err := json.Unmarshal(readContractFixture(t, "site-ai.json"), &fixture); err != nil {
		t.Fatal(err)
	}
	doer := newCaptureDoer(http.StatusOK, string(fixture.Settings))
	admin := newAdminTestClient(t, doer, "http://localhost:8080").Admin
	ctx := context.Background()
	settings, err := admin.SiteDomains.GetAISettings(ctx)
	if err != nil || settings.CurrentTermsVersion != "terms-v1" || settings.ConsentAcceptedAt == nil ||
		settings.Provider != SiteAIProviderOpenAI || settings.KeyAttention != SiteAIKeyExpiring || len(settings.Keys) != 2 ||
		settings.Keys[0].Status != SiteAIKeyInUse || settings.Keys[0].ActiveUntil == nil || settings.Keys[1].RefusedAt == nil ||
		settings.Keys[1].RefusalReason != SiteAIKeyNoCredit {
		t.Fatalf("settings = %+v, %v", settings, err)
	}
	settings, err = admin.SiteDomains.SetAISettings(ctx, SiteAISettingsRequest{Mode: SiteAIOwnKey, Provider: SiteAIProviderOpenAI, MonthlyCapUSDMicros: 10_000_000})
	if err != nil || !settings.OwnKeyAvailable {
		t.Fatalf("updated settings = %+v, %v", settings, err)
	}
	until := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	keyUUID := settings.Keys[1].UUID
	if _, err = admin.SiteDomains.AddAIKey(ctx, SiteAIKeyRequest{Provider: SiteAIProviderOpenAI, APIKey: "test-only-key", ActiveUntil: &until}); err != nil {
		t.Fatal(err)
	}
	if _, err = admin.SiteDomains.CheckAIKey(ctx, keyUUID); err != nil {
		t.Fatal(err)
	}
	if _, err = admin.SiteDomains.RemoveAIKey(ctx, keyUUID); err != nil {
		t.Fatal(err)
	}
	_, err = admin.SiteDomains.SetAIConsent(ctx, SiteAIConsentRequest{Action: SiteAIGrantConsent, TermsVersion: "terms-v1"})
	if err != nil {
		t.Fatal(err)
	}
	doer.body = string(fixture.Revoked)
	settings, err = admin.SiteDomains.SetAIConsent(ctx, SiteAIConsentRequest{Action: SiteAIRevokeConsent})
	if err != nil || settings.Keys == nil || len(settings.Keys) != 0 {
		t.Fatalf("revoked settings = %+v, %v", settings, err)
	}
	doer.body = string(fixture.TenantUsage)
	tenant, err := admin.SiteDomains.GetAIUsage(ctx)
	if err != nil || tenant.MonthlyCapUsedUSDMicros == nil || *tenant.MonthlyCapUsedUSDMicros != 61 || len(tenant.Rows) != 1 || tenant.Rows[0].CapAccountedUSDMicros != 61 || tenant.Rows[0].SamplingProduct != "" {
		t.Fatalf("tenant usage = %+v, %v", tenant, err)
	}
	doer.body = string(fixture.PlatformUsage)
	platform, _, err := admin.System.GetSiteAIUsage(ctx, SiteAIUsagePreviousMonth)
	if err != nil || platform.Period != SiteAIUsagePreviousMonth || len(platform.Rows) != 1 ||
		platform.Rows[0].SamplingProduct != SiteAIProductHosting || platform.Rows[0].EstimatedCostUSDMicros != 27 {
		t.Fatalf("platform usage = %+v, %v", platform, err)
	}
	assertSiteRequests(t, doer.requests, []string{
		"GET " + tenantBase + "/ai-settings",
		"PUT " + tenantBase + "/ai-settings",
		"POST " + tenantBase + "/ai-settings/keys",
		"POST " + tenantBase + "/ai-settings/keys/019b0c6e-1f00-7000-8000-000000000002/check",
		"DELETE " + tenantBase + "/ai-settings/keys/019b0c6e-1f00-7000-8000-000000000002",
		"PUT " + tenantBase + "/ai-settings/consent",
		"PUT " + tenantBase + "/ai-settings/consent",
		"GET " + tenantBase + "/ai-usage",
		"GET http://localhost:8080/api/v1/admin/site-insights/ai-usage?period=previous-month",
	})
	if body := string(doer.requests[1].Body); body != `{"aiMode":"own-key","aiProvider":"openai","monthlyCapUsdMicros":10000000}` {
		t.Fatalf("settings body = %s", body)
	}
	if body := string(doer.requests[2].Body); body != `{"provider":"openai","apiKey":"test-only-key","activeUntil":"2027-01-01T00:00:00Z"}` {
		t.Fatalf("settings body = %s", body)
	}
	if body := string(doer.requests[5].Body); body != `{"action":"grant","termsVersion":"terms-v1"}` {
		t.Fatalf("consent body = %s", body)
	}
}

func TestSiteAIProductKeepsUnknownSampleAttributionAndMarksItInvalid(t *testing.T) {
	var row SiteAIUsageRow
	if err := json.Unmarshal([]byte(`{"samplingProduct":"unregistered"}`), &row); err != nil {
		t.Fatalf("unknown sampling product failed to decode: %v", err)
	}
	if row.SamplingProduct != "unregistered" || row.SamplingProduct.Valid() {
		t.Fatalf("sampling product = %q valid=%v, want the unknown value kept and invalid",
			row.SamplingProduct, row.SamplingProduct.Valid())
	}
	if !SiteAIProductHosting.Valid() {
		t.Fatal("a known sampling product reported invalid")
	}
}
