package custd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func supportExportServer(t *testing.T, handler http.HandlerFunc) *CustdClient {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return NewClient(&ClientConfig{BaseURL: server.URL, APIKey: "staff-token"})
}

func TestSupportExportDownloadOutlivesTheRequestTimeout(t *testing.T) {
	client := supportExportServer(t, func(w http.ResponseWriter, _ *http.Request) {
		flusher, _ := w.(http.Flusher)
		for range 4 {
			_, _ = io.WriteString(w, "part")
			flusher.Flush()
			time.Sleep(20 * time.Millisecond)
		}
	})
	client.httpClient = &http.Client{Timeout: 10 * time.Millisecond}
	var archive bytes.Buffer
	download, err := client.Support.DownloadExport(context.Background(), "d1", "e1", &archive)
	if err != nil || archive.String() != "partpartpartpart" || download.ByteSize != 16 {
		t.Fatalf("DownloadExport = (%+v, %q, %v)", download, archive.String(), err)
	}
	account, err := client.Support.Environment("env-1").ExportAccount(context.Background(), "acc-1")
	if err != nil || string(account) != "partpartpartpart" {
		t.Fatalf("ExportAccount = (%q, %v)", account, err)
	}
}

func TestSupportExportDownloadReportsARefusalAndACutOffFile(t *testing.T) {
	cases := map[string]struct {
		handler     http.HandlerFunc
		code        string
		unavailable bool
	}{
		"not ready": {code: "export_not_ready", handler: func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusConflict)
			_, _ = io.WriteString(w, `{"title":"Conflict","status":409,"detail":"The export is not ready.","code":"export_not_ready"}`)
		}},
		"cut off": {code: SupportCodeUnavailable, unavailable: true, handler: func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "100")
			_, _ = io.WriteString(w, "PK")
		}},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := supportExportServer(t, test.handler).Support.DownloadExport(context.Background(), "d1", "e1", io.Discard)
			var refusal *SupportError
			if !errors.As(err, &refusal) || refusal.Code != test.code || IsSupportUnavailable(err) != test.unavailable {
				t.Fatalf("error = %v, want code %s", err, test.code)
			}
		})
	}
}
