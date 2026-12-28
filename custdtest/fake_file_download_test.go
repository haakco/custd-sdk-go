package custdtest

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	custd "github.com/haakco/custd-sdk-go/v3"
)

func TestFakeFileDownloadDisposition(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "contract-fixtures", "file-download-disposition.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct{ Filename, Header string }
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	fake := NewFakeCustd()
	files, ctx := fake.Client().App.Files, context.Background()
	for _, test := range fixture.Cases {
		file, err := files.UploadFile(ctx, "org-1", strings.NewReader("%PDF-1.7"), custd.UploadFileOptions{Filename: test.Filename})
		if err != nil {
			t.Fatal(err)
		}
		grant, err := files.CreateDownloadGrant(ctx, "org-1", file.FileID, custd.CreateDownloadGrantRequest{Disposition: "attachment"})
		if err != nil {
			t.Fatal(err)
		}
		answer := httptest.NewRecorder()
		fake.ServeHTTP(answer, httptest.NewRequest(http.MethodGet, "/api/v1/files/downloads/"+grant.GrantToken, http.NoBody))
		if got := answer.Header().Get("Content-Disposition"); got != test.Header {
			t.Errorf("%s: Content-Disposition = %s, want %s", test.Filename, got, test.Header)
		}
	}
}
