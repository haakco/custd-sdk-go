package custd

import (
	"context"
	"net/http"
	"testing"
)

func TestCampaignAudienceListsListAndCreate(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"lists":[{"createdAt":"2026-12-02T10:00:00Z","name":"Product News","signupUrl":"https://custd.example/signup/list-1","uuid":"list-1"}]}`)
	client := newAdminTestClient(t, doer, "https://custd.example/")
	campaignEmail := client.Admin.CampaignEmail

	lists, err := campaignEmail.ListAudienceLists(context.Background(), "agency store/001")
	if err != nil {
		t.Fatalf("ListAudienceLists: %v", err)
	}
	if len(lists.Lists) != 1 || lists.Lists[0].Name != "Product News" || lists.Lists[0].SignupURL == "" {
		t.Fatalf("lists = %+v", lists)
	}

	doer.status = http.StatusCreated
	doer.body = `{"createdAt":"2026-12-02T10:00:00Z","name":"Product News","uuid":"list-1"}`
	created, err := campaignEmail.CreateAudienceList(
		context.Background(),
		"agency store/001",
		CampaignAudienceListCreateRequest{Name: "Product News"},
	)
	if err != nil {
		t.Fatalf("CreateAudienceList: %v", err)
	}
	if created.Name != "Product News" || created.UUID != "list-1" {
		t.Fatalf("created = %+v", created)
	}

	if len(doer.requests) != 2 {
		t.Fatalf("sent %d requests, want 2", len(doer.requests))
	}
	if got := doer.requests[0]; got.Method != http.MethodGet ||
		got.URL != "https://custd.example/api/v1/campaign-email/audience-lists/agency%20store%2F001" {
		t.Fatalf("list request = %s %s", doer.requests[0].Method, doer.requests[0].URL)
	}
	if got := doer.requests[1]; got.Method != http.MethodPost ||
		got.URL != "https://custd.example/api/v1/campaign-email/audience-lists/agency%20store%2F001" ||
		string(got.Body) != `{"name":"Product News"}` {
		t.Fatalf("create request = %s %s %s", got.Method, got.URL, got.Body)
	}
}
