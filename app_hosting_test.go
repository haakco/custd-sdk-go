package custd

import (
	"context"
	"net/http"
	"strings"
	"testing"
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
