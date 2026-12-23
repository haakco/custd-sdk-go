package custd

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestCaptureMobileErrorSendsOnlyTheMobileKey(t *testing.T) {
	doer := newCaptureDoer(http.StatusAccepted, `{"eventId":"e1","accepted":true}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	event := ErrorCaptureEvent{
		Platform: ErrorPlatformIOS, ExceptionType: "Error", Mode: ErrorCaptureHandled, Environment: "prod",
		Message: "the intake accepts no message",
		Frames:  []ErrorCaptureFrame{{Filename: "app.js", Lineno: 1}},
	}
	receipt, err := client.CaptureMobileError(context.Background(), "site_mk_test", event)
	if err != nil || receipt.EventID != "e1" {
		t.Fatalf("receipt = %+v, err = %v", receipt, err)
	}
	headers := doer.requests[0].Headers
	if headers[MobileErrorKeyHeader] != "site_mk_test" || headers["Authorization"] != "" {
		t.Errorf("headers = %v", headers)
	}
	var sent ErrorCaptureEvent
	if err := json.Unmarshal(doer.requests[0].Body, &sent); err != nil || sent.Platform != ErrorPlatformIOS || sent.Message != "" {
		t.Errorf("sent = %+v, err = %v", sent, err)
	}
	if _, err := client.CaptureMobileError(context.Background(), "site_pk_test", event); err == nil {
		t.Error("accepted a browser write key")
	}
}
