package custd

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestSiteMailComplaintsAddAndRead(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"domainUuid":"d-1","lastReceivedAt":"2026-12-12T10:00:00Z","totalIncidents":3,
		"days":[{"date":"2026-12-12","reports":1,"incidents":3}],
		"recent":[{"reportKey":"yahoo-1","provider":"yahoo","incidents":3,"reportedDomains":["mail.example.com"],
		"reportedAt":"2026-12-12T09:30:00Z","receivedAt":"2026-12-12T10:00:00Z"}]}`)
	domains := newAdminTestClient(t, doer, "http://localhost:8080").Admin.SiteDomains
	ctx := context.Background()
	reportedAt := time.Date(2026, 12, 12, 9, 30, 0, 0, time.UTC)
	if _, err := domains.AddMailComplaint(ctx, "d-1", AdminSiteMailComplaintRequest{
		ReportKey:       "yahoo-1",
		Provider:        AdminMailComplaintProviderYahoo,
		Incidents:       3,
		ReportedDomains: []string{"mail.example.com"},
		ReportedAt:      &reportedAt,
	}); err != nil {
		t.Fatal(err)
	}
	complaints, err := domains.MailComplaints(ctx, "d-1")
	if err != nil || complaints.LastReceivedAt == nil || complaints.TotalIncidents != 3 ||
		len(complaints.Days) != 1 || complaints.Days[0].Incidents != 3 ||
		len(complaints.Recent) != 1 || complaints.Recent[0].Provider != AdminMailComplaintProviderYahoo {
		t.Fatalf("complaints = %+v, %v", complaints, err)
	}
	path := siteTestBase + "/mail-complaints"
	assertSiteRequests(t, doer.requests, []string{"POST " + path, "GET " + path})
	assertSiteBody(t, doer.requests[0], `{"reportKey":"yahoo-1","provider":"yahoo","incidents":3,
		"reportedDomains":["mail.example.com"],"reportedAt":"2026-12-12T09:30:00Z"}`)
}

func TestSiteMailPostmasterAddAndRead(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"domainUuid":"d-1","status":"ok","stale":false,
		"lastPolledAt":"2026-12-12T10:00:00Z","latestMetricDate":"2026-12-11","latestSpamRate":0.002,
		"days":[{"date":"2026-12-11","status":"ok","spamRate":0.002,"polledAt":"2026-12-12T10:00:00Z"}]}`)
	domains := newAdminTestClient(t, doer, "http://localhost:8080").Admin.SiteDomains
	ctx := context.Background()
	rate := 0.002
	polledAt := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	if _, err := domains.AddMailPostmasterReading(ctx, "d-1", AdminSitePostmasterReadingRequest{
		MetricDate: "2026-12-11",
		Status:     AdminSitePostmasterDayStatus(AdminSitePostmasterStatusOK),
		SpamRate:   &rate,
		PolledAt:   polledAt,
	}); err != nil {
		t.Fatal(err)
	}
	summary, err := domains.MailPostmaster(ctx, "d-1")
	if err != nil || summary.Status != AdminSitePostmasterStatusOK || summary.Stale ||
		summary.LatestSpamRate == nil || *summary.LatestSpamRate != 0.002 || len(summary.Days) != 1 {
		t.Fatalf("summary = %+v, %v", summary, err)
	}
	path := siteTestBase + "/mail-postmaster"
	assertSiteRequests(t, doer.requests, []string{"POST " + path, "GET " + path})
	assertSiteBody(t, doer.requests[0], `{"metricDate":"2026-12-11","status":"ok","spamRate":0.002,"polledAt":"2026-12-12T10:00:00Z"}`)
}
