package custd

import (
	"context"
	"net/http"
	"testing"
)

func TestSiteRegistrationHistoryAndDNSHealth(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"periods":[{
		"domain":"example.com","source":"https://rdap.example","registrar":"Example Registrar",
		"statuses":["clientTransferProhibited"],"nameservers":["ns1.example.com"],
		"fromStart":true,"startedAt":"2026-12-20T08:00:00Z","confirmedAt":"2026-12-21T08:00:00Z"}]}`)
	domains := newAdminTestClient(t, doer, "http://localhost:8080").Admin.SiteDomains
	history, err := domains.RegistrationHistory(context.Background(), "d-1")
	if err != nil || len(history.Periods) != 1 || history.Periods[0].Registrar != "Example Registrar" {
		t.Fatalf("history = %+v, %v", history, err)
	}
	assertSiteRequests(t, doer.requests, []string{"GET " + siteTestBase + "/registration-history"})

	dnsDoer := newCaptureDoer(http.StatusOK, `{"domainUuid":"d-1","state":"completed","snapshot":{
		"checkedAt":"2026-12-21T08:00:00Z","lookups":[],
		"health":{"distinctNetworks":2,"dsMatchesDnskey":true,"dnssecAlgorithms":"DQ==","caaIssuers":["letsencrypt.org"]}}}`)
	dnsDomains := newAdminTestClient(t, dnsDoer, "http://localhost:8080").Admin.SiteDomains
	check, err := dnsDomains.DNSCheck(context.Background(), "d-1")
	if err != nil || check.Snapshot == nil || check.Snapshot.Health == nil || *check.Snapshot.Health.DistinctNetworks != 2 {
		t.Fatalf("check = %+v, %v", check, err)
	}
	if len(check.Snapshot.Health.DNSSECAlgorithms) != 1 || check.Snapshot.Health.DNSSECAlgorithms[0] != 13 {
		t.Fatalf("dnssecAlgorithms = %+v", check.Snapshot.Health.DNSSECAlgorithms)
	}
}

func TestSiteDomainMovesLifecycle(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"uuid":"m-1","domainUuid":"d-1","direction":"move_in","state":"active",
		"expectedRecords":[],"steps":[],"warnings":[],"consecutiveMatches":0,"requiredMatches":3,
		"startedAt":"2026-12-21T08:00:00Z","expiresAt":"2026-12-24T08:00:00Z"}`)
	domains := newAdminTestClient(t, doer, "http://localhost:8080").Admin.SiteDomains
	ctx := context.Background()

	listDoer := newCaptureDoer(http.StatusOK, `{"moves":[]}`)
	listClient := newAdminTestClient(t, listDoer, "http://localhost:8080").Admin.SiteDomains
	if _, err := listClient.DomainMoves(ctx, "d-1"); err != nil {
		t.Fatal(err)
	}
	assertSiteRequests(t, listDoer.requests, []string{"GET " + siteTestBase + "/moves"})

	req := AdminStartDomainMoveRequest{
		Direction: AdminMoveDirectionIn,
		ExpectedRecords: []AdminDNSExpectation{
			{Host: "example.com", RecordType: AdminDNSExpectationRecordType(AdminDNSRecordTypeA), Match: AdminDNSMatchExact, Values: []string{"203.0.113.1"}},
		},
		DurationHours: new(int64(72)),
	}
	if _, err := domains.StartDomainMove(ctx, "d-1", req); err != nil {
		t.Fatal(err)
	}
	if _, err := domains.DomainMove(ctx, "d-1", "m-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := domains.ExtendDomainMove(ctx, "d-1", "m-1", AdminExtendDomainMoveRequest{AddHours: 24}); err != nil {
		t.Fatal(err)
	}
	if _, err := domains.CancelDomainMove(ctx, "d-1", "m-1"); err != nil {
		t.Fatal(err)
	}
	assertSiteRequests(t, doer.requests, []string{
		"POST " + siteTestBase + "/moves",
		"GET " + siteTestBase + "/moves/m-1",
		"POST " + siteTestBase + "/moves/m-1/extend",
		"POST " + siteTestBase + "/moves/m-1/cancel",
	})
}
