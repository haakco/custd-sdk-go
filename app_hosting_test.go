package custd

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// A secret value travels only in the request body: a refusal must not carry it into the error a
// caller may log.
func TestAppHostingSetSecretKeepsTheValueOutOfErrors(t *testing.T) {
	const value = "s3cr3t-value-never-logged"
	doer := newCaptureDoer(http.StatusConflict,
		`{"type":"about:blank","title":"Conflict","status":409,"code":"secrets_not_ready","detail":"not yet"}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")

	err := client.AppHosting.SetSecret(context.Background(), appHostingSurfaceEnv, "API_KEY", value)
	if err == nil {
		t.Fatal("SetSecret accepted a 409")
	}
	if strings.Contains(err.Error(), value) {
		t.Fatalf("error carries the secret value: %v", err)
	}
	if body := string(doer.requests[0].Body); body != `{"value":"`+value+`"}` {
		t.Fatalf("body = %s", body)
	}
	if err := client.AppHosting.SetSecret(context.Background(), appHostingSurfaceEnv, " ", value); err == nil {
		t.Fatal("SetSecret accepted an empty name")
	}
}

// A removal names the environment it removes, and the status it answers carries the receipt.
func TestAppHostingRemoveSendsTheConfirmationAndReadsTheReceipt(t *testing.T) {
	doer := newCaptureDoer(http.StatusAccepted, `{"state":"removing","declaredRevision":1,"appliedRevision":1,`+
		`"attempts":0,"deployPending":false,"removalRequested":true,"running":false,`+
		`"removal":{"reference":"ref-1","dataRecoverableUntil":"2027-01-01T00:00:00Z"}}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")

	if _, err := client.AppHosting.Remove(context.Background(), appHostingSurfaceEnv, " "); err == nil {
		t.Fatal("Remove accepted an empty confirmation")
	}
	status, err := client.AppHosting.Remove(context.Background(), appHostingSurfaceEnv, "env-1")
	if err != nil {
		t.Fatal(err)
	}
	if got := doer.requests[0].URL; !strings.HasSuffix(got, appHostingSurfacePath+"?confirm=env-1") {
		t.Fatalf("url = %s", got)
	}
	if status.Removal == nil || status.Removal.Reference != "ref-1" || status.Removal.DataRecoverableUntil == nil {
		t.Fatalf("receipt = %+v", status.Removal)
	}
}

func TestAppHostingLogHistoryAndDatabaseRestoreAndSchedules(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"start":"2026-12-08T10:00:00Z","end":"2026-12-08T11:00:00Z","entries":[],"excludedEntries":2,"readable":true,"truncated":false}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")

	history, err := client.AppHosting.LogHistory(context.Background(), appHostingSurfaceEnv, AppHostingLogHistoryOptions{
		Start: "2026-12-08T10:00:00Z", End: "2026-12-08T11:00:00Z", Limit: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(doer.requests[0].URL, appHostingSurfacePath+"/log-history?end=2026-12-08T11%3A00%3A00Z&limit=50&start=2026-12-08T10%3A00%3A00Z") {
		t.Fatalf("log-history url = %s", doer.requests[0].URL)
	}
	if !history.Readable || history.ExcludedEntries != 2 {
		t.Fatalf("history = %+v", history)
	}

	restoreDoer := newCaptureDoer(http.StatusCreated, `{"id":"res-1","status":"queued","phase":"pending","isOpen":true,"holdsWriters":false}`)
	restoreClient := newAdminTestClient(t, restoreDoer, "http://localhost:8080")
	if _, err := restoreClient.AppHosting.RequestDatabaseRestore(context.Background(), appHostingSurfaceEnv, AppHostingDatabaseRestoreRequest{}); err == nil {
		t.Fatal("RequestDatabaseRestore accepted an empty export id")
	}
	restore, err := restoreClient.AppHosting.RequestDatabaseRestore(context.Background(), appHostingSurfaceEnv, AppHostingDatabaseRestoreRequest{
		ExportID: "exp-1", Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if body := string(restoreDoer.requests[0].Body); body != `{"exportId":"exp-1","confirm":true}` {
		t.Fatalf("restore body = %s", body)
	}
	if restore.ID != "res-1" || !restore.IsOpen {
		t.Fatalf("restore = %+v", restore)
	}
	if _, err := restoreClient.AppHosting.DatabaseRestore(context.Background(), appHostingSurfaceEnv, " "); err == nil {
		t.Fatal("DatabaseRestore accepted an empty restore id")
	}
	if _, err := restoreClient.AppHosting.ScheduleRunLog(context.Background(), appHostingSurfaceEnv, " "); err == nil {
		t.Fatal("ScheduleRunLog accepted an empty run name")
	}
	if err := restoreClient.AppHosting.PauseSchedule(context.Background(), appHostingSurfaceEnv, " "); err == nil {
		t.Fatal("PauseSchedule accepted an empty key")
	}
	if err := restoreClient.AppHosting.ResumeSchedule(context.Background(), appHostingSurfaceEnv, " "); err == nil {
		t.Fatal("ResumeSchedule accepted an empty key")
	}
	if _, err := restoreClient.AppHosting.RunScheduleNow(context.Background(), appHostingSurfaceEnv, " "); err == nil {
		t.Fatal("RunScheduleNow accepted an empty key")
	}
}

// A domain names the company domain whose record proves it, and a domain without one still decodes.
func TestAppHostingDomainReadsTheCompanyDomain(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"domains":[`+
		`{"id":"d1","hostname":"app.example.com","target":"pages","state":"proof_needed","main":true,`+
		`"companyDomain":"example.com","records":[{"purpose":"ownership","type":"TXT",`+
		`"name":"_custd-challenge.example.com","value":"custd-domain-verification=tok"}]},`+
		`{"id":"d2","hostname":"api.example.org","target":"server","state":"proof_needed","main":false,"records":[]}]}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")

	list, err := client.AppHosting.Domains(context.Background(), appHostingSurfaceEnv)
	if err != nil {
		t.Fatal(err)
	}
	if got := list.Domains[0]; got.CompanyDomain != "example.com" || got.Records[0].Name != "_custd-challenge.example.com" {
		t.Fatalf("covered = %+v", got)
	}
	if got := list.Domains[1]; got.CompanyDomain != "" || len(got.Records) != 0 {
		t.Fatalf("unknown = %+v", got)
	}
}

func TestAppHostingDatabaseExportRoundTripsOptionalFields(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"exports":[`+
		`{"id":"exp-1","status":"ready","format":"pg_dump_custom","restoreTool":"pg_restore","downloadable":true,`+
		`"sourceLabel":"scheduled-backup","capturedAt":"2026-12-15T10:30:00Z","restorable":true},`+
		`{"id":"exp-2","status":"ready","format":"pg_dump_custom","restoreTool":"pg_restore","downloadable":true}]}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")

	list, err := client.AppHosting.DatabaseExports(context.Background(), appHostingSurfaceEnv)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Exports) != 2 {
		t.Fatalf("len(exports) = %d, want 2", len(list.Exports))
	}

	full := list.Exports[0]
	wantCaptured := time.Date(2026, 12, 15, 10, 30, 0, 0, time.UTC)
	if full.SourceLabel != "scheduled-backup" || full.CapturedAt == nil || !full.CapturedAt.Equal(wantCaptured) || !full.Restorable {
		t.Fatalf("full export = %+v", full)
	}
	encoded, err := json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	var roundTripped AppHostingDatabaseExport
	if err := json.Unmarshal(encoded, &roundTripped); err != nil {
		t.Fatal(err)
	}
	if roundTripped.SourceLabel != "scheduled-backup" || roundTripped.CapturedAt == nil || !roundTripped.CapturedAt.Equal(wantCaptured) || !roundTripped.Restorable {
		t.Fatalf("round-tripped export = %+v", roundTripped)
	}

	legacy := list.Exports[1]
	if legacy.SourceLabel != "" || legacy.CapturedAt != nil || legacy.Restorable {
		t.Fatalf("legacy export = %+v", legacy)
	}
	legacyEncoded, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	for _, omitted := range []string{"sourceLabel", "capturedAt", "restorable"} {
		if strings.Contains(string(legacyEncoded), `"`+omitted+`"`) {
			t.Fatalf("legacy marshal unexpectedly included %s: %s", omitted, legacyEncoded)
		}
	}
}
