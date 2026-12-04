package custd

import (
	"context"
	"net/http"
	"testing"
)

func TestCampaignContactsUseCompanyRoutesAndPreserveTypedValues(t *testing.T) {
	ctx := context.Background()
	const company = "agency store/001"
	const profileID = "0193dcde-33e0-710a-a507-55fc9a4c142b"
	const email = "sample@example.test"
	const path = "https://custd.example/api/v1/campaign-email/contacts/agency%20store%2F001"
	doer := newCaptureDoer(http.StatusOK, `{"fields":[{"key":"subscribed","label":"Subscribed","type":"boolean"}]}`)
	client := newAdminTestClient(t, doer, "https://custd.example/").Admin.CampaignEmail

	fields, err := client.ListContactFields(ctx, company)
	if err != nil || len(fields.Fields) != 1 || fields.Fields[0].Type != CampaignContactBoolean {
		t.Fatalf("list fields: %+v, %v", fields, err)
	}
	doer.status = http.StatusCreated
	doer.body = `{"key":"subscribed","label":"Subscribed","type":"boolean"}`
	created, err := client.CreateContactField(ctx, company, fields.Fields[0])
	if err != nil || created.Key != "subscribed" {
		t.Fatalf("create field: %+v, %v", created, err)
	}

	doer.status = http.StatusOK
	doer.body = `{"uuid":"` + profileID + `","email":"` + email + `"}`
	var disabled bool
	var score int64
	profile, err := client.UpsertContactProfile(ctx, company, CampaignContactProfileUpdate{
		Email: email,
		Values: []CampaignContactValue{
			{Key: "subscribed", Boolean: &disabled},
			{Key: "score", Integer: &score},
		},
	})
	if err != nil || profile.UUID != profileID {
		t.Fatalf("upsert profile: %+v, %v", profile, err)
	}
	doer.body = `{"uuid":"` + profileID + `","email":"` + email + `","values":[{"key":"score","integer":0}]}`
	detail, err := client.GetContactProfile(ctx, company, profileID)
	if err != nil || detail.Email != email || len(detail.Values) != 1 ||
		detail.Values[0].Integer == nil || *detail.Values[0].Integer != 0 {
		t.Fatalf("get profile: %+v, %v", detail, err)
	}

	want := []struct{ method, url, body string }{
		{http.MethodGet, path + "/fields", ""},
		{http.MethodPost, path + "/fields", `{"key":"subscribed","label":"Subscribed","type":"boolean"}`},
		{http.MethodPut, path, `{"email":"` + email + `","values":[{"key":"subscribed","boolean":false},{"key":"score","integer":0}]}`},
		{http.MethodGet, path + "/profiles/" + profileID, ""},
	}
	if len(doer.requests) != len(want) {
		t.Fatalf("received %d requests, want %d", len(doer.requests), len(want))
	}
	for i, request := range doer.requests {
		if request.Method != want[i].method || request.URL != want[i].url || string(request.Body) != want[i].body {
			t.Errorf("request %d = %s %s %s, want %+v", i, request.Method, request.URL, request.Body, want[i])
		}
	}
}
