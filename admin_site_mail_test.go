package custd

import (
	"context"
	"net/http"
	"testing"
)

func TestSiteMailSendersSetCheckAndClear(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"domainUuid":"d-1","state":"completed",
		"senders":[{"address":"192.0.2.1","name":"mail1.example.com"}],
		"snapshot":{"checkedAt":"2026-12-08T09:00:00Z","subjects":[
			{"host":"mx.example.com","checks":[{"kind":"encryption","result":"failed","detail":"No STARTTLS"}]},
			{"host":"mail1.example.com","address":"192.0.2.1","checks":[{"kind":"blocklist-psbl","result":"unknown",
			 "detail":"No answer","lastResult":"passed","since":"2026-12-07T09:00:00Z"}]}]}}`)
	domains := newAdminTestClient(t, doer, "http://localhost:8080").Admin.SiteDomains
	ctx := context.Background()
	request := AdminSiteMailSendersRequest{Senders: []AdminMailSender{{Address: "192.0.2.1", Name: "mail1.example.com"}}}
	if _, err := domains.SetMailSenders(ctx, "d-1", request); err != nil {
		t.Fatal(err)
	}
	check, err := domains.MailCheck(ctx, "d-1")
	if err != nil || check.State != AdminSiteDNSCheckCompleted || len(check.Senders) != 1 ||
		check.Snapshot == nil || len(check.Snapshot.Subjects) != 2 {
		t.Fatalf("mail check = %+v, %v", check, err)
	}
	server, sender := check.Snapshot.Subjects[0], check.Snapshot.Subjects[1]
	if got := server.Checks[0]; server.Address != "" || got.Result != AdminMailCheckFailed || got.Since != nil {
		t.Fatalf("server = %+v", server)
	}
	if got := sender.Checks[0]; sender.Address != "192.0.2.1" || got.Kind != AdminMailCheckBlocklistPSBL ||
		got.Result != AdminMailCheckUnknown || got.LastResult != AdminMailCheckLastResult(AdminMailCheckPassed) || got.Since == nil {
		t.Fatalf("sender = %+v", sender)
	}
	doer.body = `{"domainUuid":"d-1","state":"queued","senders":[]}`
	if cleared, err := domains.SetMailSenders(ctx, "d-1", AdminSiteMailSendersRequest{}); err != nil || cleared.Snapshot != nil {
		t.Fatalf("cleared = %+v, %v", cleared, err)
	}
	if _, err := domains.RequestMailCheck(ctx, "d-1"); err != nil {
		t.Fatal(err)
	}
	checkPath, senders := siteTestBase+"/mail-check", siteTestBase+"/mail-senders"
	assertSiteRequests(t, doer.requests, []string{"PUT " + senders, "GET " + checkPath, "PUT " + senders, "POST " + checkPath})
	assertSiteBody(t, doer.requests[0], `{"senders":[{"address":"192.0.2.1","name":"mail1.example.com"}]}`)
	assertSiteBody(t, doer.requests[2], `{"senders":[]}`)
}
