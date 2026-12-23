package custd

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

const siteDomainFixture = `{"domainUuid":"d-1","siteUuid":"s-1","host":"www.example.com",
	"ownership":{"verified":true,"verifiedAt":"2026-11-10T08:00:00Z","verifiedBy":"dns",
		"companyDomainUuid":"cd-1","companyDomain":"example.com",
		"instructions":{"dnsRecordName":"_custd-challenge.example.com",
			"dnsRecordValue":"custd-domain-verification=tok","dnsRecordDomain":"example.com","fileUrl":"https://www.example.com/.well-known/custd-verification.txt",
			"fileContent":"tok"}},
	"audit":{"lastAuditedAt":"2026-11-11T08:00:00Z","lastSummary":{"high":1,"medium":2,"low":0,"info":3,
		"pagesChecked":4,"requests":9,"truncated":false}},
	"createdAt":"2026-11-09T08:00:00Z"}`

func TestSiteDomainOperationsSendTheirRoutesWithActingCompany(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, siteDomainFixture)
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	client.config.ActingCompanySlug = "acme"
	domains := client.Admin.SiteDomains
	ctx := context.Background()

	if _, err := domains.Create(ctx, AdminSiteDomainCreate{SiteUUID: "s-1", Host: "www.example.com"}); err != nil {
		t.Fatal(err)
	}
	if got := string(doer.requests[0].Body); !sameJSON(got, `{"siteUuid":"s-1","host":"www.example.com"}`) {
		t.Fatalf("create body = %s", got)
	}
	calls := []func() error{
		func() error { _, err := domains.List(ctx, "s-1"); return err },
		func() error { _, err := domains.Get(ctx, "d-1"); return err },
		func() error { _, err := domains.Verify(ctx, "d-1"); return err },
		func() error {
			watch := AdminSiteDomainWatchUptime
			kind := AdminSiteDomainAddressKindTemporary
			_, err := domains.UpdateSettings(ctx, "d-1", AdminSiteDomainSettings{Watch: watch, AddressKind: kind})
			return err
		},
		func() error { _, err := domains.RequestAudit(ctx, "d-1"); return err },
		func() error { _, err := domains.ListFindings(ctx, "d-1", AdminSiteFindingStateAll); return err },
		func() error { return domains.Delete(ctx, "d-1") },
	}
	for _, call := range calls {
		if err := call(); err != nil {
			t.Fatal(err)
		}
	}
	base := "http://localhost:8080/api/v1/site-domains"
	assertSiteRequests(t, doer.requests, []string{
		"POST " + base + "?companySlug=acme",
		"GET " + base + "?companySlug=acme&siteUuid=s-1",
		"GET " + base + "/d-1?companySlug=acme",
		"POST " + base + "/d-1/verify?companySlug=acme",
		"PUT " + base + "/d-1/settings?companySlug=acme",
		"POST " + base + "/d-1/audit?companySlug=acme",
		"GET " + base + "/d-1/findings?companySlug=acme&state=all",
		"DELETE " + base + "/d-1?companySlug=acme",
	})
}

// A site-bound credential names no Site: neither the body nor the query carries one.
func TestSiteBoundCredentialOmitsItsSite(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, siteDomainFixture)
	domains := newAdminTestClient(t, doer, "http://localhost:8080").Admin.SiteDomains
	ctx := context.Background()

	if _, err := domains.Create(ctx, AdminSiteDomainCreate{Host: "shop.example.com"}); err != nil {
		t.Fatal(err)
	}
	if _, err := domains.List(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if got := string(doer.requests[0].Body); got != `{"host":"shop.example.com"}` {
		t.Fatalf("create body = %s", got)
	}
	assertSiteRequests(t, doer.requests, []string{
		"POST http://localhost:8080/api/v1/site-domains", "GET http://localhost:8080/api/v1/site-domains",
	})
}

func TestSiteDomainResponsesDecode(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, siteDomainFixture)
	client := newAdminTestClient(t, doer, "http://localhost:8080")

	domain, err := client.Admin.SiteDomains.Get(context.Background(), "d-1")
	if err != nil {
		t.Fatal(err)
	}
	summary := domain.Audit.LastSummary
	ownership := domain.Ownership
	if ownership.CompanyDomainUUID != "cd-1" || ownership.CompanyDomain != "example.com" ||
		ownership.Instructions.DNSRecordDomain != "example.com" {
		t.Fatalf("ownership = %+v", ownership)
	}
	if !ownership.Verified || ownership.Instructions.FileContent != "tok" ||
		summary == nil || summary.High != 1 || summary.PagesChecked != 4 || domain.CreatedAt.IsZero() {
		t.Fatalf("domain = %+v", domain)
	}

	doer.body = `{"findings":[{"findingUuid":"f-1","rule":"tls.expiring","severity":"high","title":"Certificate expires soon",
		"url":"https://www.example.com/","evidence":"9 days","fix":"Renew it","source":"tls",
		"history":{"firstSeenAt":"2026-11-10T08:00:00Z","lastSeenAt":"2026-11-11T08:00:00Z","fixed":false}}]}`
	findings, err := client.Admin.SiteDomains.ListFindings(context.Background(), "d-1", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := doer.requests[1].URL; got != "http://localhost:8080/api/v1/site-domains/d-1/findings" {
		t.Fatalf("findings URL = %s", got)
	}
	if len(findings.Findings) != 1 || findings.Findings[0].Severity != "high" || findings.Findings[0].History.Fixed {
		t.Fatalf("findings = %+v", findings)
	}
}

func TestSiteDomainAuditOfUnverifiedDomainSurfacesProblemCode(t *testing.T) {
	doer := newCaptureDoer(http.StatusConflict, `{"type":"about:blank","title":"Conflict","status":409,
		"detail":"site domain: verify the domain before asking for an audit","code":"site_domain_not_verified"}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")

	_, err := client.Admin.SiteDomains.RequestAudit(context.Background(), "d-1")
	var requestErr *RequestError
	if !errors.As(err, &requestErr) || requestErr.StatusCode != http.StatusConflict ||
		requestErr.Problem == nil || requestErr.Problem.Code != SiteDomainNotVerifiedCode {
		t.Fatalf("err = %#v", err)
	}
}

// A reseller names the company member who gets one Site's alerts; a site-bound credential names no
// Site, and an empty member list is sent as [] so the Site goes back to the tenant's destinations.
func TestSiteAlertDestinationRoutes(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"siteUuid":"s-1","recipients":[{"userUuid":"u-1","name":"Owner","email":"owner@customer.example"}],"errorAlerts":{"source":"site","recipientCount":1}}`)
	domains := newAdminTestClient(t, doer, "http://localhost:8080").Admin.SiteDomains
	ctx := context.Background()

	set, err := domains.SetAlertDestination(ctx, "s-1", AdminSiteAlertDestinationRequest{MemberUUIDs: []string{"u-1"}})
	if err != nil || len(set.Recipients) != 1 || set.Recipients[0].Email != "owner@customer.example" {
		t.Fatalf("set = %+v err=%v", set, err)
	}
	if _, err := domains.GetAlertDestination(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := domains.SetAlertDestination(ctx, "s-1", AdminSiteAlertDestinationRequest{}); err != nil {
		t.Fatal(err)
	}
	if got := string(doer.requests[0].Body) + string(doer.requests[2].Body); got != `{"memberUuids":["u-1"]}{"memberUuids":[]}` {
		t.Fatalf("set bodies = %s", got)
	}
	base := "http://localhost:8080/api/v1/site-domains/alert-destination"
	assertSiteRequests(t, doer.requests, []string{"PUT " + base + "?siteUuid=s-1", "GET " + base, "PUT " + base + "?siteUuid=s-1"})
}
