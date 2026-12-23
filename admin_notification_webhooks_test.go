package custd

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
)

func TestNotificationWebhookCreateAddsASlackSubscription(t *testing.T) {
	doer := newCaptureDoer(http.StatusCreated, `{"uuid":"hook-1","name":"ops","kind":"slack",`+
		`"endpoint":"hooks.slack.com/services/T0/…","enabled":true,"signingSecret":""}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	created, _, err := client.Admin.Webhooks.Create(context.Background(), NotificationWebhookCreateRequest{
		CompanySlug: "acme", Name: "ops", Kind: NotificationWebhookKindSlack, Endpoint: "https://hooks.slack.com/services/T0/B0/x", Enabled: true,
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	want := map[string]any{
		"companySlug": "acme", "name": "ops", "kind": "slack", "endpoint": "https://hooks.slack.com/services/T0/B0/x", "enabled": true,
	}
	var got map[string]any
	if err := json.Unmarshal(doer.requests[0].Body, &got); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("body = %v\nwant  %v", got, want)
	}
	if created.UUID != "hook-1" || created.Kind != NotificationWebhookKindSlack {
		t.Fatalf("created = %+v", created)
	}
}
