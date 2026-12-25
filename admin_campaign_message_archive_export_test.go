package custd

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"testing"
)

func TestCampaignMessageArchiveExportStreamsJSONLines(t *testing.T) {
	const lines = "{\"deliveryUuid\":\"d-1\"}\n{\"deliveryUuid\":\"d-2\"}\n"
	doer := newCaptureDoer(http.StatusOK, lines)
	doer.headers = map[string]string{"Content-Type": "application/x-ndjson"}
	client := newAdminTestClient(t, doer, "https://custd.example/").Admin.CampaignEmail

	var out bytes.Buffer
	filter := CampaignMessageArchiveFilter{Recipient: "a@example.test", DeliveryUUID: "d-1"}
	export, err := client.ExportMessageArchives(context.Background(), "agency store", filter, &out)
	if err != nil || out.String() != lines || export.ByteSize != int64(len(lines)) || export.ContentType != "application/x-ndjson" {
		t.Fatalf("export = %+v, %q, %v", export, out.String(), err)
	}
	const want = "https://custd.example/api/v1/campaign-email/archives/agency%20store/export?deliveryUuid=d-1&recipient=a%40example.test"
	if request := doer.requests[0]; request.Method != http.MethodGet || request.URL != want {
		t.Fatalf("request = %s %s, want %s", request.Method, request.URL, want)
	}
}

func TestCampaignMessageArchiveExportWritesNothingWhenRefused(t *testing.T) {
	doer := newCaptureDoer(http.StatusForbidden, `{"title":"Forbidden","status":403,"nothingChanged":true}`)
	client := newAdminTestClient(t, doer, "https://custd.example/").Admin.CampaignEmail

	var out bytes.Buffer
	_, err := client.ExportMessageArchives(context.Background(), "acme", CampaignMessageArchiveFilter{}, &out)
	var refused *RequestError
	if !errors.As(err, &refused) || refused.Problem == nil || !refused.Problem.NothingChanged || out.Len() != 0 {
		t.Fatalf("error = %v, wrote %q", err, out.String())
	}
}
