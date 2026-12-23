package custd

import (
	"context"
	"net/http"
	"testing"
)

func TestSiteProbesSetReadAndClear(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK,
		`{"probes":[{"kind":"tcp","port":443,"status":"down","detail":{"resolvedIp":"1.1.1.1"}}]}`)
	domains := newAdminTestClient(t, doer, "http://localhost:8080").Admin.SiteDomains
	ctx := context.Background()
	_, err := domains.SetProbes(ctx, "d-1", []AdminSiteProbeSpec{{Kind: AdminSiteProbeTCP, Port: new(int64(443))}})
	if err != nil {
		t.Fatal(err)
	}
	list, err := domains.ListProbes(ctx, "d-1")
	if err != nil || len(list.Probes) != 1 || list.Probes[0].Status != AdminSiteProbeStatus(AdminSiteUptimeDown) || list.Probes[0].Detail == nil {
		t.Fatalf("probe list = %+v, %v", list, err)
	}
	if probe := list.Probes[0]; *probe.Port != 443 || probe.Detail.ResolvedIP != "1.1.1.1" {
		t.Fatalf("tcp probe = %+v", probe)
	}
	doer.body = `{"probes":[]}`
	cleared, err := domains.SetProbes(ctx, "d-1", nil)
	if err != nil || len(cleared.Probes) != 0 {
		t.Fatalf("cleared probes = %+v, %v", cleared, err)
	}
	path := siteTestBase + "/probes"
	assertSiteRequests(t, doer.requests, []string{"PUT " + path, "GET " + path, "PUT " + path})
	assertSiteBody(t, doer.requests[0], `{"probes":[{"kind":"tcp","port":443}]}`)
	assertSiteBody(t, doer.requests[2], `{"probes":[]}`)
}
