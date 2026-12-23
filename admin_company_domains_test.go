package custd

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

func companyDomainFixture(t *testing.T, key string) string {
	t.Helper()
	return recordedFixture(t, "company-domains.json", key)
}

func TestCompanyDomainRoutesNameTheActingCompany(t *testing.T) {
	ctx := context.Background()
	doer := newCaptureDoer(http.StatusOK, companyDomainFixture(t, "list"))
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	client.config.ActingCompanySlug = "acme"
	domains := client.Admin.Domains

	list, err := domains.List(ctx)
	if err != nil || len(list.Domains) != 2 || list.Domains[0].ProvenBy != CompanyDomainProofMethodDNS ||
		list.Domains[1].State != CompanyDomainStateUnproven || list.Domains[1].ProvenAt != nil {
		t.Fatalf("list = %+v, %v", list, err)
	}
	doer.status, doer.body = http.StatusCreated, companyDomainFixture(t, "unproven")
	added, err := domains.Add(ctx, CompanyDomainCreateRequest{Name: "www.avantetravel.co.za", Scope: CompanyDomainScopeDomain})
	if err != nil || added.Record != (CompanyDomainRecord{
		Type: "TXT", Name: "_custd-challenge.avantetravel.co.za", Value: "custd-domain-verification=Zx81kQ",
	}) || added.LastCheckFailure == "" {
		t.Fatalf("added = %+v, %v", added, err)
	}
	doer.status = http.StatusOK
	for _, call := range []func(context.Context, string) (*CompanyDomain, error){domains.Get, domains.Check, domains.WithdrawApproval} {
		if _, err := call(ctx, "d/1"); err != nil {
			t.Fatal(err)
		}
	}
	doer.body = companyDomainFixture(t, "proven")
	approved, err := domains.Approve(ctx, "d-1")
	if err != nil || approved.State != CompanyDomainStateProven || approved.ProvenBy != CompanyDomainProofMethodOperator {
		t.Fatalf("approved = %+v, %v", approved, err)
	}
	doer.status, doer.body = http.StatusNoContent, ""
	if err := domains.Remove(ctx, "d-1"); err != nil {
		t.Fatal(err)
	}

	want := []struct {
		method, path string
		body         map[string]any
	}{
		{http.MethodGet, "/domains?companySlug=acme", nil},
		{http.MethodPost, "/domains?companySlug=acme", map[string]any{"name": "www.avantetravel.co.za", "scope": "domain"}},
		{http.MethodGet, "/domains/d%2F1?companySlug=acme", nil},
		{http.MethodPost, "/domains/d%2F1/check?companySlug=acme", nil},
		{http.MethodDelete, "/domains/d%2F1/approval?companySlug=acme", nil},
		{http.MethodPost, "/domains/d-1/approval?companySlug=acme", nil},
		{http.MethodDelete, "/domains/d-1?companySlug=acme", nil},
	}
	for i, expected := range want {
		assertProtectedDomainRequest(t, doer.requests[i], expected.method, expected.path, expected.body)
		if expected.body == nil && len(doer.requests[i].Body) != 0 {
			t.Fatalf("%s %s sent a body %q", expected.method, expected.path, doer.requests[i].Body)
		}
	}
}

func TestCompanyDomainDefaultsToTheCallersCompany(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, companyDomainFixture(t, "emptyList"))
	domains := newAdminTestClient(t, doer, "http://localhost:8080").Admin.Domains

	list, err := domains.List(context.Background())
	if err != nil || len(list.Domains) != 0 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	doer.status, doer.body = http.StatusCreated, companyDomainFixture(t, "unproven")
	if _, err := domains.Add(context.Background(), CompanyDomainCreateRequest{Name: "avantetravel.co.za"}); err != nil {
		t.Fatal(err)
	}
	assertProtectedDomainRequest(t, doer.requests[0], http.MethodGet, "/domains", nil)
	assertProtectedDomainRequest(t, doer.requests[1], http.MethodPost, "/domains", map[string]any{"name": "avantetravel.co.za"})
}

func TestCompanyDomainRefusalCarriesItsCode(t *testing.T) {
	doer := newCaptureDoer(http.StatusUnprocessableEntity, companyDomainFixture(t, "publicSuffixProblem"))
	domains := newAdminTestClient(t, doer, "http://localhost:8080").Admin.Domains

	_, err := domains.Add(context.Background(), CompanyDomainCreateRequest{Name: "co.za"})
	var refusal *RequestError
	if !errors.As(err, &refusal) || refusal.StatusCode != http.StatusUnprocessableEntity ||
		refusal.Problem == nil || refusal.Problem.Code != CompanyDomainPublicSuffixCode {
		t.Fatalf("refusal = %v", err)
	}
}
