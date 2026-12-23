package custd

import (
	"context"
	"net/http"
	"testing"
)

func TestAccountHelpTicketSendsIdempotencyKeyOnlyWhenGiven(t *testing.T) {
	doer := newCaptureDoer(http.StatusCreated, `{}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	for _, key := range []string{"ticket-1", ""} {
		if _, err := client.Admin.OpenAccountHelpTicket(context.Background(), OpenAccountHelpTicketRequest{Subject: "s", Text: "t"}, key); err != nil {
			t.Fatal(err)
		}
	}
	if got := doer.requests[0].Headers["Idempotency-Key"]; got != "ticket-1" {
		t.Errorf("idempotency key = %q", got)
	}
	if _, sent := doer.requests[1].Headers["Idempotency-Key"]; sent {
		t.Error("sent an empty idempotency key")
	}
}
