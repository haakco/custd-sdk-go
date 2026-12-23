package custd

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
)

type platformBillingFixture struct {
	CompanySlug         string          `json:"companySlug"`
	BuyerEmail          string          `json:"buyerEmail"`
	PartnerProductTerms json.RawMessage `json:"partnerProductTerms"`
	ReferralTerms       json.RawMessage `json:"referralTerms"`
	UsageSchedule       json.RawMessage `json:"usageSchedule"`
	IssuedUsage         json.RawMessage `json:"issuedUsage"`
}

func loadPlatformBilling(t *testing.T) platformBillingFixture {
	t.Helper()
	var fixture platformBillingFixture
	if err := json.Unmarshal(readContractFixture(t, "storefront-platform-billing.json"), &fixture); err != nil {
		t.Fatal(err)
	}
	return fixture
}

func platformBillingClient(t *testing.T, body string) (*StorefrontClient, *captureDoer) {
	t.Helper()
	doer := newCaptureDoer(http.StatusOK, body)
	client := NewClient(&ClientConfig{BaseURL: "https://store.example", APIKey: "token", HTTPClient: fakeTransport(doer)})
	t.Cleanup(func() { _ = client.Close(t.Context()) })
	return client.Storefronts, doer
}

func TestEveryBillingCallNamesTheActingCompanyOnce(t *testing.T) {
	// The seller's machine and the platform's own capacity offer act for no company, so these routes read none.
	companyless := []string{
		"billing GET /api/v1/billing/storefronts/{storefront}/purchase-handoffs/{handoff}",
		"billing POST /api/v1/billing/storefronts/{storefront}/capacity-offers",
		"billing POST /api/v1/billing/storefronts/{storefront}/purchase-handoffs",
		"billing POST /api/v1/billing/storefronts/{storefront}/purchase-handoffs/{handoff}/cancel",
	}
	for _, row := range allSurfaceRows() {
		if !strings.HasPrefix(row.id, "billing ") {
			continue
		}
		want := []string{"acme"}
		if slices.Contains(companyless, row.id) {
			want = nil
		}
		if got := surfaceQuerySent(t, row)[companySlugQueryParameter]; !slices.Equal(got, want) {
			t.Errorf("%s: companySlug = %v, want %v", row.id, got, want)
		}
		env := newSurfaceEnv(t, `{}`)
		_ = row.call(env)
		if strings.Contains(env.doer.requests[0].URL, companySlugQueryParameter) {
			t.Errorf("%s names a company without an acting company: %s", row.id, env.doer.requests[0].URL)
		}
	}
}

func TestActingCompanyKeepsABillingCallsOwnQuery(t *testing.T) {
	storefronts, doer := platformBillingClient(t, `{"invoices":[]}`)
	storefronts.client.config.ActingCompanySlug = loadPlatformBilling(t).CompanySlug
	if _, err := storefronts.ListSellerInvoices(t.Context(), SellerInvoiceListRequest{Storefront: "shop", Before: "previous"}); err != nil {
		t.Fatal(err)
	}
	sent, err := url.Parse(doer.requests[0].URL)
	if err != nil {
		t.Fatal(err)
	}
	if sent.Query().Get("before") != "previous" || sent.Query().Get(companySlugQueryParameter) != "acme" {
		t.Fatalf("query = %s", sent.RawQuery)
	}
}

func TestInvoicesNameTheBuyerAddressOnlyWhenGiven(t *testing.T) {
	fixture := loadPlatformBilling(t)
	storefronts, doer := platformBillingClient(t, string(fixture.IssuedUsage))
	buyer := StorefrontInvoiceBuyer{BuyerEmail: fixture.BuyerEmail}
	ctx := t.Context()
	calls := []func() error{
		func() error { _, err := storefronts.Checkout(ctx, "shop", "quote"); return err },
		func() error { _, err := storefronts.CheckoutWithBuyer(ctx, "shop", "quote", buyer); return err },
		func() error {
			_, err := storefronts.IssueStorefrontInvoiceWithBuyer(ctx, "shop", "quote", buyer)
			return err
		},
		func() error {
			result, err := storefronts.IssueUsageInvoiceWithBuyer(ctx, "shop", "enrollment", buyer)
			if err == nil && (result.Invoice.BuyerClientID != "platform-operator" || result.Invoice.BuyerUserUUID != "") {
				t.Errorf("invoice buyer = %+v", result.Invoice)
			}
			return err
		},
		func() error {
			_, err := storefronts.ScheduleUsageInvoice(ctx, "shop", "enrollment", UsageInvoiceOptIn{InvoiceOnlyAttested: true, BuyerEmail: fixture.BuyerEmail})
			return err
		},
	}
	const named = `{"buyerEmail":"accounts@example.com"}`
	want := []struct{ path, body string }{
		{"/api/v1/storefronts/shop/quotes/quote/checkout", ""},
		{"/api/v1/storefronts/shop/quotes/quote/checkout", named},
		{"/api/v1/storefronts/shop/quotes/quote/invoice", named},
		{"/api/v1/storefronts/shop/usage-enrollments/enrollment/issue", named},
		{"/api/v1/storefronts/shop/usage-enrollments/enrollment/scheduled-issuance", `{"invoiceOnlyAttested":true,"buyerEmail":"accounts@example.com"}`},
	}
	for i, call := range calls {
		if err := call(); err != nil {
			t.Fatal(err)
		}
		if request := doer.requests[i]; request.URL != "https://store.example"+want[i].path || string(request.Body) != want[i].body {
			t.Errorf("call %d sent %s %q", i, request.URL, request.Body)
		}
	}
}

func TestPartnerTermsNameThePersonOrMachineThatRecordedThem(t *testing.T) {
	fixture := loadPlatformBilling(t)
	products, _ := platformBillingClient(t, string(fixture.PartnerProductTerms))
	page, err := products.ListPartnerProductTerms(t.Context(), PartnerProductTermsPageRequest{Storefront: "shop", OfferUUID: "offer"})
	if err != nil {
		t.Fatal(err)
	}
	referrals, _ := platformBillingClient(t, string(fixture.ReferralTerms))
	terms, err := referrals.ListPartnerReferralTerms(t.Context(), "partner", PartnerReferralPageRequest{})
	if err != nil {
		t.Fatal(err)
	}
	const person = "0198a3b2-0000-7000-8000-000000000011"
	product, referral := page.Versions, terms.Versions
	if product[0].RecordedByClientID != "platform-operator" || product[0].RecordedByUserUUID != "" ||
		product[1].RecordedByUserUUID != person || product[1].RecordedByClientID != "" {
		t.Errorf("product terms recorders = %+v", product)
	}
	if referral[0].RecordedByClientID != "platform-operator" || referral[0].RecordedByUserUUID != "" ||
		referral[1].RecordedByUserUUID != person || referral[1].RecordedByClientID != "" {
		t.Errorf("referral terms recorders = %+v", referral)
	}
}

func TestUsageScheduleSaysWhoConsentedAndOnWhatBasis(t *testing.T) {
	storefronts, _ := platformBillingClient(t, string(loadPlatformBilling(t).UsageSchedule))
	schedule, err := storefronts.GetUsageSchedule(t.Context(), "shop", "enrollment")
	if err != nil {
		t.Fatal(err)
	}
	if schedule.ConsentBasis != UsageConsentPlatformOperator || schedule.ConsentedByClientID != "platform-operator" ||
		schedule.ConsentedByUserUUID != "" || schedule.Reason != "support_automation_off" {
		t.Fatalf("schedule = %+v", schedule)
	}
}

func TestAuditEventsKeepTheRequestTheyDescribe(t *testing.T) {
	var page AuditListResponse
	if err := json.Unmarshal(readContractFixture(t, "audit-request-details.json"), &page); err != nil {
		t.Fatal(err)
	}
	viewed, unrecorded, plain := page.Events[0], page.Events[1], page.Events[2]
	if viewed.Outcome != AuditOutcomeViewed || viewed.Service != "billing" || viewed.Method != http.MethodGet ||
		viewed.Path != "/api/v1/billing/storefronts/{storefront}/invoices" || viewed.Permission != "billing.storefronts.manage" {
		t.Errorf("viewed event = %+v", viewed)
	}
	if unrecorded.Outcome != AuditOutcomeNotRecorded || unrecorded.OperationID != "operation-2" || unrecorded.CorrelationID != "request-2" {
		t.Errorf("unrecorded event = %+v", unrecorded)
	}
	if plain.Service+plain.Method+plain.Path+plain.Permission != "" {
		t.Errorf("plain event = %+v", plain)
	}
}
