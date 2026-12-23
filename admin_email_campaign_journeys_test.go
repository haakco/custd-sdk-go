package custd

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
)

const campaignJourneyDraftJSON = `{"name":"New customers","definition":{"entry":{"kind":"signup"},"goal":"purchase.made","steps":[{"id":"hello","kind":"send","email":{"revision":"rev-a","values":{}},"emailB":{"revision":"rev-b","values":{"name":"Sam"}}},{"id":"pause","kind":"wait","waitHours":24},{"id":"check","kind":"condition","event":"trial.started","otherwise":"done"},{"id":"done","kind":"exit"}]}}`

const campaignJourneyJSON = `{"uuid":"journey/1","name":"New customers","version":2,"running":false,"definition":{"entry":{"kind":"signup"},"goal":"purchase.made","steps":[{"id":"hello","kind":"send","email":{"revision":"rev-a","values":{}},"emailB":{"revision":"rev-b","values":{"name":"Sam"}}},{"id":"pause","kind":"wait","waitHours":24},{"id":"check","kind":"condition","event":"trial.started","otherwise":"done"},{"id":"done","kind":"exit"}]},"contacts":{"active":4,"completed":3,"goal":2,"withdrawn":1,"failed":0},"emails":[{"stepId":"hello","version":"b","sent":5,"goals":2,"linkQuery":"utm_campaign=hello"}]}`

func TestCampaignJourneysUseCompanyRoutesAndKeepSteps(t *testing.T) {
	ctx := context.Background()
	const company = "agency store/001"
	const root = "https://custd.example/api/v1/campaign-email/journeys/agency%20store%2F001"
	doer := newCaptureDoer(http.StatusOK, `{"journeys":[`+campaignJourneyJSON+`]}`)
	client := newAdminTestClient(t, doer, "https://custd.example/").Admin.CampaignEmail

	var draft CampaignJourneyDraft
	var want CampaignJourney
	if err := json.Unmarshal([]byte(campaignJourneyDraftJSON), &draft); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(campaignJourneyJSON), &want); err != nil {
		t.Fatal(err)
	}
	list, err := client.ListJourneys(ctx, company)
	if err != nil || len(list.Journeys) != 1 || !reflect.DeepEqual(list.Journeys[0], want) {
		t.Fatalf("list journeys: %+v, %v", list, err)
	}
	doer.status, doer.body = http.StatusCreated, campaignJourneyJSON
	created, err := client.CreateJourney(ctx, company, draft)
	if err != nil || created.Definition.Steps[0].EmailB.Revision != "rev-b" {
		t.Fatalf("create journey: %+v, %v", created, err)
	}
	doer.status = http.StatusOK
	saved, err := client.SaveJourney(ctx, company, created.UUID, draft)
	if err != nil || saved.Version != 2 || saved.Emails[0].Sent != 5 {
		t.Fatalf("save journey: %+v, %v", saved, err)
	}
	paused, err := client.RunJourney(ctx, company, created.UUID, CampaignJourneyRunRequest{Running: false})
	if err != nil || paused.Running || paused.Contacts.Goal != 2 {
		t.Fatalf("pause journey: %+v, %v", paused, err)
	}

	wantRequests := []struct{ method, url, body string }{
		{http.MethodGet, root, ""},
		{http.MethodPost, root, campaignJourneyDraftJSON},
		{http.MethodPut, root + "/journey%2F1", campaignJourneyDraftJSON},
		{http.MethodPut, root + "/journey%2F1/running", `{"running":false}`},
	}
	if len(doer.requests) != len(wantRequests) {
		t.Fatalf("sent %d requests, want %d", len(doer.requests), len(wantRequests))
	}
	for i, want := range wantRequests {
		got := doer.requests[i]
		if got.Method != want.method || got.URL != want.url || !sameJSON(string(got.Body), want.body) {
			t.Errorf("request %d: got %s %s %s, want %+v", i, got.Method, got.URL, got.Body, want)
		}
	}
}

func TestRecordContactEventSendsItsIDAndReportsARepeat(t *testing.T) {
	const eventJSON = `{"id":"0193dcde-33e0-710a-a507-55fc9a4c142b","email":"sample@example.test","name":"trial.started","occurredAt":"2026-12-08T10:00:00Z"}`
	var event CampaignContactEvent
	if err := json.Unmarshal([]byte(eventJSON), &event); err != nil {
		t.Fatal(err)
	}
	doer := newCaptureDoer(http.StatusOK, `{"recorded":false}`)
	client := newAdminTestClient(t, doer, "https://custd.example/").Admin.CampaignEmail

	receipt, err := client.RecordContactEvent(context.Background(), "acme", event)
	if err != nil || receipt.Recorded {
		t.Fatalf("record event: %+v, %v", receipt, err)
	}
	got := doer.requests[0]
	if got.Method != http.MethodPost || string(got.Body) != eventJSON ||
		got.URL != "https://custd.example/api/v1/campaign-email/contacts/acme/events" {
		t.Errorf("request = %s %s %s", got.Method, got.URL, got.Body)
	}
}
