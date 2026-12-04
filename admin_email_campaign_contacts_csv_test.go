package custd

import (
	"context"
	"net/http"
	"testing"
)

func TestCampaignContactsCSVKeepsRefusalsAndExportCursor(t *testing.T) {
	ctx := context.Background()
	const company = "agency store/001"
	const source = "email\nmember@example.test\n"
	const base = "https://custd.example/api/v1/campaign-email/contacts/agency%20store%2F001"
	doer := newCaptureDoer(http.StatusUnprocessableEntity, `{"imported":0,"refusals":[{"row":2,"field":"email","reason":"invalid_email"}]}`)
	client := newAdminTestClient(t, doer, "https://custd.example/").Admin.CampaignEmail

	imported, err := client.ImportContactsCSV(ctx, company, []byte(source))
	if err == nil || imported == nil || len(imported.Refusals) != 1 || imported.Refusals[0].Row != 2 {
		t.Fatalf("import refusal = %+v, %v", imported, err)
	}
	if request := doer.requests[0]; request.Method != http.MethodPost ||
		request.URL != base+"/import" || string(request.Body) != source || request.Header("Content-Type") != "text/csv" {
		t.Fatalf("unexpected import request: %+v", request)
	}

	doer.status = http.StatusOK
	doer.body = source
	doer.headers = map[string]string{"Content-Type": "text/csv", "X-Custd-Next-Cursor": "next"}
	page, err := client.ExportContactsCSV(ctx, company, "cursor/one")
	if err != nil || string(page.Content) != source || page.NextAfter != "next" {
		t.Fatalf("export page = %+v, %v", page, err)
	}
	if request := doer.requests[1]; request.Method != http.MethodGet || request.URL != base+"/export?after=cursor%2Fone" {
		t.Fatalf("unexpected export request: %+v", request)
	}
}
