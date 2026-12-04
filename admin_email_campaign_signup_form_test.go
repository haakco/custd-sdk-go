package custd

import (
	"context"
	"net/http"
	"testing"
)

func TestCampaignSignupFormGetAndDisable(t *testing.T) {
	const baseURL = "https://custd.example"
	const signupURL = "https://custd.example/signup?t=public-token"
	doer := newCaptureDoer(http.StatusOK, `{"enabled":true,"url":"`+signupURL+`"}`)
	campaignEmail := newAdminTestClient(t, doer, baseURL+"/").Admin.CampaignEmail

	form, err := campaignEmail.GetSignupForm(context.Background(), "acme")
	if err != nil {
		t.Fatalf("GetSignupForm: %v", err)
	}
	if !form.Enabled || form.URL != signupURL {
		t.Fatalf("enabled form = %+v", form)
	}

	doer.body = `{"enabled":false}`
	form, err = campaignEmail.SetSignupForm(context.Background(), "acme", CampaignSignupFormRequest{Enabled: false})
	if err != nil {
		t.Fatalf("SetSignupForm: %v", err)
	}
	if form.Enabled || form.URL != "" {
		t.Fatalf("disabled form = %+v", form)
	}

	wantRequests := []struct {
		method string
		body   string
	}{
		{http.MethodGet, ""},
		{http.MethodPut, `{"enabled":false}`},
	}
	if len(doer.requests) != len(wantRequests) {
		t.Fatalf("sent %d requests, want %d", len(doer.requests), len(wantRequests))
	}
	for i, want := range wantRequests {
		got := doer.requests[i]
		if got.Method != want.method || got.URL != baseURL+"/api/v1/campaign-email/signup-forms/acme" || string(got.Body) != want.body {
			t.Errorf("request %d: got %s %s with body %q, want %s signup-forms/acme with body %q",
				i, got.Method, got.URL, got.Body, want.method, want.body)
		}
		if got.Header("Authorization") != "Bearer admin-token" {
			t.Errorf("request %d: missing expected tenant administrator bearer", i)
		}
	}
}
