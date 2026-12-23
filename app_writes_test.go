package custd

import (
	"context"
	"net/http"
	"testing"
)

func TestCreateAppServerCredentialSendsChosenServices(t *testing.T) {
	doer := newCaptureDoer(http.StatusCreated, `{"clientId":"c1","clientSecret":"s1","app":"shop","environmentId":"e1","scope":"apps.files.read","scopes":["apps.files.read"],"services":["files"]}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	credential, err := client.Admin.AuthProjects.CreateAppServerCredential(context.Background(), "shop",
		CreateEnvironmentServerCredentialRequest{Services: []string{"files", "support"}, AllowSupportErase: new(true)},
		AuthProjectRequestOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if credential.EnvironmentID != "e1" || len(credential.Scopes) != 1 || len(credential.Services) != 1 {
		t.Fatalf("credential = %+v", credential)
	}
	assertSentJSON(t, doer, `{"services":["files","support"],"allowSupportErase":true}`)
}

func assertSentJSON(t *testing.T, doer *captureDoer, want string) {
	t.Helper()
	if len(doer.requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(doer.requests))
	}
	if got := string(doer.requests[0].Body); !sameJSON(got, want) {
		t.Fatalf("body = %s, want %s", got, want)
	}
}
