package custd

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestSiteDMARCReportsAddAndRead(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"domainUuid":"d-1","lastReceivedAt":"2026-12-08T09:00:00Z",
		"days":[{"date":"2026-12-07","reports":1,"messages":5,"passed":4,"quarantined":0,"rejected":1}],
		"sources":[{"address":"192.0.2.1","messages":5,"passed":4,"quarantined":0,"rejected":1}]}`)
	domains := newAdminTestClient(t, doer, "http://localhost:8080").Admin.SiteDomains
	ctx := context.Background()
	start := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	if _, err := domains.AddDMARCReport(ctx, "d-1", AdminSiteDMARCReportRequest{
		ReportKey: "google-1", PolicyDomain: "example.com", Reporter: "google.com",
		PeriodStart: start, PeriodEnd: start.Add(24 * time.Hour),
		Sources: []AdminDMARCSource{{Address: "192.0.2.1", Messages: 5, Disposition: AdminDMARCNone, DKIMAligned: new(false), SPFAligned: new(true)}},
	}); err != nil {
		t.Fatal(err)
	}
	reports, err := domains.DMARCReports(ctx, "d-1")
	if err != nil || reports.LastReceivedAt == nil || len(reports.Days) != 1 || reports.Days[0].Rejected != 1 ||
		len(reports.Sources) != 1 || reports.Sources[0].Passed != 4 {
		t.Fatalf("reports = %+v, %v", reports, err)
	}
	path := siteTestBase + "/dmarc-reports"
	assertSiteRequests(t, doer.requests, []string{"POST " + path, "GET " + path})
	assertSiteBody(t, doer.requests[0], `{"reportKey":"google-1","policyDomain":"example.com","reporter":"google.com",
		"periodStart":"2026-12-07T00:00:00Z","periodEnd":"2026-12-08T00:00:00Z","sources":[
		{"address":"192.0.2.1","messages":5,"disposition":"none","dkimAligned":false,"spfAligned":true}]}`)
}
