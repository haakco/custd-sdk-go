package custd

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

// The server refuses these requests, or stores a null, when the field is unset, so the SDK
// refuses them before sending.
func TestAdminRequestsRefuseAnUnsetRequiredFieldBeforeSending(t *testing.T) {
	cases := map[string]func(*AdminClient) error{
		"environment policy without autoCreateEnvironments": func(admin *AdminClient) error {
			_, _, err := admin.EnvironmentPolicy.Update(context.Background(), "acme", EnvironmentPolicyUpdateRequest{})
			return err
		},
		"organisation without mfaRequired": func(admin *AdminClient) error {
			_, err := admin.AuthProjects.UpdateAuthProjectOrganisation(context.Background(), "p-1", "e-1", "o-1",
				AuthProjectOrganisationUpdateRequest{}, AuthProjectRequestOptions{})
			return err
		},
		"prediction version without definition": func(admin *AdminClient) error {
			_, err := admin.Predictions.PublishVersion(context.Background(), "acme", "d-1",
				PredictionVersionPublishRequest{CreatedBy: "ops"})
			return err
		},
		"signal source without configuration": func(admin *AdminClient) error {
			_, err := admin.Predictions.CreateSignalSource(context.Background(), "acme",
				PredictionSignalSourceCreateRequest{SourceKey: "status"})
			return err
		},
	}
	for name, call := range cases {
		t.Run(name, func(t *testing.T) {
			doer := newCaptureDoer(http.StatusOK, `{}`)
			client := newAdminTestClient(t, doer, "http://localhost:8080")
			if err := call(client.Admin); err == nil {
				t.Fatal("the request was accepted")
			}
			if len(doer.requests) != 0 {
				t.Fatalf("sent %d request(s)", len(doer.requests))
			}
		})
	}
}

// A required field left at its zero value is sent, so the server names it in its refusal.
func TestAdminRequestsAlwaysSendTheirRequiredFields(t *testing.T) {
	cases := map[string]struct {
		request any
		fields  []string
	}{
		"producer reservation": {ProducerReservationCreateRequest{}, []string{"producerSlug", "ttlSeconds"}},
		"site":                 {AdminSiteCreate{}, []string{"companySlug", "name", "environment", "ingestTarget"}},
		"user":                 {AdminUserCreateRequest{}, []string{"companySlug", "email", "roles"}},
		"user roles":           {AdminUserUpdateRequest{}, []string{"roles"}},
		"membership":           {AdminUserMembershipCreateRequest{}, []string{"companySlug", "roles"}},
		"notification webhook": {NotificationWebhookCreateRequest{}, []string{"companySlug", "name", "endpoint"}},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			sent := requestFields(t, testCase.request)
			for _, field := range testCase.fields {
				if _, ok := sent[field]; !ok {
					t.Errorf("%q is not sent", field)
				}
			}
		})
	}
}

// The server reads an absent field as unchanged and an empty one as clear.
func TestDecisionUpdateCanClearItsText(t *testing.T) {
	empty := ""
	sent := requestFields(t, MeasurementDecisionModelUpdateRequest{Description: &empty, Objective: &empty})
	if len(sent) != 2 || string(sent["description"]) != `""` || string(sent["objective"]) != `""` {
		t.Fatalf("sent %v", sent)
	}
	if unchanged := requestFields(t, MeasurementDecisionModelUpdateRequest{}); len(unchanged) != 0 {
		t.Fatalf("an unset update sent %v", unchanged)
	}
}

func requestFields(t *testing.T, request any) map[string]json.RawMessage {
	t.Helper()
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(body, &fields); err != nil {
		t.Fatal(err)
	}
	return fields
}
