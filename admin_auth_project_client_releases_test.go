package custd

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestUploadClientReleaseFileSendsRawBytes(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	data := []byte{0, 1, 0xff}
	if _, err := client.Admin.AuthProjects.UploadClientReleaseFile(
		context.Background(), "p1", "e1", "r1", "darwin", "arm64", "my app.dmg", data, AuthProjectRequestOptions{},
	); err != nil {
		t.Fatal(err)
	}
	request := doer.requests[0]
	if string(request.Body) != string(data) || request.Headers["Content-Type"] != "application/octet-stream" {
		t.Errorf("sent %v as %q", request.Body, request.Headers["Content-Type"])
	}
	if !strings.HasSuffix(request.URL, "/files/darwin/arm64/my%20app.dmg") {
		t.Errorf("url = %s", request.URL)
	}
}
