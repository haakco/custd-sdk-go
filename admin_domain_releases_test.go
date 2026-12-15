package custd

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

func domainReleaseFixture(t *testing.T, key string) string {
	t.Helper()
	return recordedFixture(t, "domain-releases.json", key)
}

func TestDomainReleaseListsHoldersThenReleases(t *testing.T) {
	ctx := context.Background()
	doer := newCaptureDoer(http.StatusOK, domainReleaseFixture(t, "holders"))
	releases := newAdminTestClient(t, doer, "http://localhost:8080").Admin.DomainReleases

	holders, err := releases.ListDomainHolders(ctx, "www.avantetravel.co.za")
	if err != nil || len(holders.Holders) != 2 || holders.Holders[0].Surface != DomainHoldingSurfaceApp ||
		holders.Holders[0].Permanent == "" || holders.Holders[0].InUse != "" ||
		holders.Holders[1].InUse != DomainHoldingInUseMailRoutesHere || holders.Holders[1].State != DomainHoldingStateHeld {
		t.Fatalf("holders = %+v, %v", holders, err)
	}
	doer.body = domainReleaseFixture(t, "release")
	released, err := releases.ReleaseDomain(ctx, DomainReleaseRequest{
		Name: "www.avantetravel.co.za", CompanySlug: "avante", Reason: "Owner proved it elsewhere",
	})
	if err != nil || released.CompanySlug != "avante" || len(released.Holdings) != 2 ||
		released.Holdings[0].State != DomainHoldingStateReleased || released.Holdings[1].Surface != DomainHoldingSurfaceSignIn {
		t.Fatalf("released = %+v, %v", released, err)
	}
	assertProtectedDomainRequest(t, doer.requests[0], http.MethodGet, "/admin/domain-holders?name=www.avantetravel.co.za", nil)
	assertProtectedDomainRequest(t, doer.requests[1], http.MethodPost, "/admin/domain-releases", map[string]any{
		"name": "www.avantetravel.co.za", "companySlug": "avante", "reason": "Owner proved it elsewhere",
	})
}

func TestDomainReleaseWithNoHoldersIsEmpty(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, domainReleaseFixture(t, "emptyHolders"))
	holders, err := newAdminTestClient(t, doer, "http://localhost:8080").Admin.DomainReleases.
		ListDomainHolders(context.Background(), "nobody.example.com")
	if err != nil || len(holders.Holders) != 0 || holders.Name != "nobody.example.com" {
		t.Fatalf("holders = %+v, %v", holders, err)
	}
}

func TestDomainReleaseInUseCarriesItsCode(t *testing.T) {
	doer := newCaptureDoer(http.StatusConflict, domainReleaseFixture(t, "inUseProblem"))
	_, err := newAdminTestClient(t, doer, "http://localhost:8080").Admin.DomainReleases.
		ReleaseDomain(context.Background(), DomainReleaseRequest{Name: "www.avantetravel.co.za", CompanySlug: "avante", Reason: "r"})
	var refusal *RequestError
	if !errors.As(err, &refusal) || refusal.StatusCode != http.StatusConflict ||
		refusal.Problem == nil || refusal.Problem.Code != DomainInUseCode {
		t.Fatalf("refusal = %v", err)
	}
}
