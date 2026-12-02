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
