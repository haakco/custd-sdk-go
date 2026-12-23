package custd

import (
	"context"
	"net/http"
	"reflect"
	"testing"
)

func TestSiteDNSExpectationsSetReadAndClear(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"expectations":[
		{"host":"example.com","recordType":"MX","match":"exact","values":["10 mx.example.net"],"result":"different",
		 "observed":["10 old.example.net"],"since":"2026-12-07T08:00:00Z","checkedAt":"2026-12-07T09:00:00Z"},
		{"host":"_dmarc.example.com","recordType":"TXT","match":"dmarc","values":[],"result":"pending","observed":null}]}`)
	domains := newAdminTestClient(t, doer, "http://localhost:8080").Admin.SiteDomains
	ctx := context.Background()
	mx := AdminDNSExpectation{Host: "example.com", RecordType: AdminDNSExpectationRecordType(AdminDNSRecordTypeMX), Match: AdminDNSMatchExact, Values: []string{"10 mx.example.net"}}
	dmarc := AdminDNSExpectation{Host: "_dmarc.example.com", RecordType: AdminDNSExpectationRecordType(AdminDNSRecordTypeTXT), Match: AdminDNSMatchDMARC}
	request := AdminSiteDNSExpectationsRequest{Expectations: []AdminDNSExpectation{mx, dmarc}}
	if _, err := domains.SetDNSExpectations(ctx, "d-1", request); err != nil {
		t.Fatal(err)
	}
	list, err := domains.DNSExpectations(ctx, "d-1")
	if err != nil || len(list.Expectations) != 2 {
		t.Fatalf("expectations = %+v, %v", list, err)
	}
	first, second := list.Expectations[0], list.Expectations[1]
	if first.Host != mx.Host || first.RecordType != mx.RecordType || first.Match != mx.Match || !reflect.DeepEqual(first.Values, mx.Values) || first.Result != AdminDNSExpectationDifferent ||
		len(first.Observed) != 1 || first.Since == nil || first.CheckedAt == nil {
		t.Fatalf("mx = %+v", first)
	}
	if second.Result != AdminDNSExpectationPending || second.Since != nil || second.CheckedAt != nil {
		t.Fatalf("dmarc = %+v", second)
	}
	if _, err := domains.SetDNSExpectations(ctx, "d-1", AdminSiteDNSExpectationsRequest{}); err != nil {
		t.Fatal(err)
	}
	path := siteTestBase + "/dns-expectations"
	assertSiteRequests(t, doer.requests, []string{"PUT " + path, "GET " + path, "PUT " + path})
	assertSiteBody(t, doer.requests[0], `{"expectations":[{"host":"example.com","recordType":"MX","match":"exact","values":["10 mx.example.net"]},`+
		`{"host":"_dmarc.example.com","recordType":"TXT","match":"dmarc","values":[]}]}`)
	assertSiteBody(t, doer.requests[2], `{"expectations":[]}`)
}

func TestSiteDomainWatchIsSentAndReturned(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"host":"mail.example.com","watch":"records"}`)
	domains := newAdminTestClient(t, doer, "http://localhost:8080").Admin.SiteDomains
	domain, err := domains.Create(context.Background(), AdminSiteDomainCreate{Host: "mail.example.com", Watch: AdminSiteDomainWatchRecords})
	if err != nil || domain.Watch != AdminSiteDomainWatchRecords {
		t.Fatalf("domain = %+v, %v", domain, err)
	}
	assertSiteBody(t, doer.requests[0], `{"host":"mail.example.com","watch":"records"}`)
}

func TestSiteDNSHistoryReadsCurrentAndEndedPeriods(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"periods":[
		{"host":"example.com","recordKind":"SPF","contents":null,"state":"steady","fromStart":false,
		 "startedAt":"2026-12-07T08:00:00Z","confirmedAt":"2026-12-07T09:00:00Z"},
		{"host":"example.com","recordKind":"SPF","contents":["v=spf1 -all"],"state":"mixed","fromStart":true,
		 "startedAt":"2026-12-06T08:00:00Z","confirmedAt":"2026-12-07T07:00:00Z","endedAt":"2026-12-07T08:00:00Z"}]}`)
	domains := newAdminTestClient(t, doer, "http://localhost:8080").Admin.SiteDomains
	history, err := domains.DNSHistory(context.Background(), "d-1")
	if err != nil || len(history.Periods) != 2 {
		t.Fatalf("history = %+v, %v", history, err)
	}
	if current := history.Periods[0]; current.EndedAt != nil || len(current.Contents) != 0 || current.RecordKind != AdminDNSRecordKindSPF {
		t.Fatalf("current = %+v", current)
	}
	if ended := history.Periods[1]; ended.EndedAt == nil || ended.State != AdminDNSAnswerStateMixed || !ended.FromStart {
		t.Fatalf("ended = %+v", ended)
	}
	assertSiteRequests(t, doer.requests, []string{"GET " + siteTestBase + "/dns-history"})
}
