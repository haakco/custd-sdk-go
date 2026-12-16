package custd

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

func domainTakeoverFixture(t *testing.T, key string) string {
	t.Helper()
	return recordedFixture(t, "domain-takeover.json", key)
}

func TestCompanyDomainTakeoverPreviewsThenTakesOver(t *testing.T) {
	ctx := context.Background()
	doer := newCaptureDoer(http.StatusOK, domainTakeoverFixture(t, "preview"))
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	client.config.ActingCompanySlug = "acme"
	domains := client.Admin.Domains

	preview, err := domains.PreviewTakeover(ctx, "d/1")
	if err != nil || preview.Domain != "avantetravel.co.za" || len(preview.Holdings) != 2 {
		t.Fatalf("preview = %+v, %v", preview, err)
	}
	takeable, refused := preview.Holdings[0], preview.Holdings[1]
	if takeable.Refusal != "" || takeable.Surface != DomainHoldingSurfaceApp || takeable.Permanent == "" ||
		refused.Refusal != TakeoverRefusalRecordPublished || refused.RefusalDetail == "" ||
		refused.Surface != DomainHoldingSurfaceSignIn || refused.State != DomainHoldingStateHeld {
		t.Fatalf("holdings = %+v", preview.Holdings)
	}
	doer.body = domainTakeoverFixture(t, "takeOver")
	taken, err := domains.TakeOver(ctx, "d-1")
	if err != nil || taken.Holdings[0].State != DomainHoldingStateReleased ||
		taken.Holdings[1].Surface != DomainHoldingSurfaceCompanyDomain || taken.Holdings[1].State != DomainHoldingStateReleasing {
		t.Fatalf("taken = %+v, %v", taken, err)
	}
	assertProtectedDomainRequest(t, doer.requests[0], http.MethodGet, "/domains/d%2F1/take-over?companySlug=acme", nil)
	assertProtectedDomainRequest(t, doer.requests[1], http.MethodPost, "/domains/d-1/take-over?companySlug=acme", nil)
	if len(doer.requests[1].Body) != 0 {
		t.Fatalf("take over sent a body %q", doer.requests[1].Body)
	}
}

func TestCompanyDomainTakeoverWithNoHoldingsIsEmpty(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, domainTakeoverFixture(t, "emptyPreview"))
	preview, err := newAdminTestClient(t, doer, "http://localhost:8080").Admin.Domains.
		PreviewTakeover(context.Background(), "d-1")
	if err != nil || len(preview.Holdings) != 0 || preview.Domain != "go.example.com" {
		t.Fatalf("preview = %+v, %v", preview, err)
	}
}

func TestCompanyDomainTakeoverRefusalsCarryTheirCodes(t *testing.T) {
	for key, code := range map[string]string{
		"refusedProblem":      DomainTakeoverRefusedCode,
		"proofMissingProblem": DomainProofMissingCode,
	} {
		doer := newCaptureDoer(http.StatusConflict, domainTakeoverFixture(t, key))
		_, err := newAdminTestClient(t, doer, "http://localhost:8080").Admin.Domains.TakeOver(context.Background(), "d-1")
		var refusal *RequestError
		if !errors.As(err, &refusal) || refusal.StatusCode != http.StatusConflict ||
			refusal.Problem == nil || refusal.Problem.Code != code {
			t.Fatalf("%s: refusal = %v", key, err)
		}
	}
}
