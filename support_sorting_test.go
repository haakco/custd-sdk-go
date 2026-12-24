package custd

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type supportCall struct {
	Method string          `json:"method"`
	Path   string          `json:"path"`
	Body   json.RawMessage `json:"body"`
	Answer json.RawMessage `json:"answer"`
}

// serveSupportCalls answers each call in turn and fails the test on one that differs from the contract.
func serveSupportCalls(t *testing.T, calls []supportCall) *SupportClient {
	t.Helper()
	next := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want := calls[next]
		next++
		body, _ := io.ReadAll(r.Body)
		if r.Method != want.Method || r.URL.Path != supportAPIBasePath+want.Path || !sameJSON(string(body), string(want.Body)) {
			t.Errorf("call %d = %s %s %s, want %s %s %s", next, r.Method, r.URL.Path, body, want.Method, want.Path, want.Body)
		}
		w.Header().Set("Content-Type", "application/json")
		if want.Answer == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_, _ = w.Write(want.Answer)
	}))
	client := NewClient(&ClientConfig{BaseURL: srv.URL, APIKey: "staff-token"})
	t.Cleanup(func() {
		srv.Close()
		_ = client.Close(context.Background())
		if next != len(calls) {
			t.Errorf("made %d calls, want %d", next, len(calls))
		}
	})
	return client.Support
}

func TestSupportSortingCalls(t *testing.T) {
	support := serveSupportCalls(t, loadSupportDeskFixture(t).Staff.SortingCalls)
	ctx := context.Background()
	const desk, ticket = "desk-1", "ticket-1"
	check := func(name string, ok bool, err error) {
		t.Helper()
		if err != nil || !ok {
			t.Fatalf("%s: ok = %v, err = %v", name, ok, err)
		}
	}

	tags, err := support.ListTags(ctx, desk)
	check("ListTags", err == nil && tags.Tags[0].TicketCount == 7, err)
	tag, err := support.RenameTag(ctx, desk, "tag-1", RenameSupportTagRequest{Name: "Billing"})
	check("RenameTag", err == nil && tag.Name == "Billing", err)
	check("DeleteTag", true, support.DeleteTag(ctx, desk, "tag-1"))
	changed, err := support.ChangeTicketTags(
		ctx, desk, ticket, ChangeSupportTicketTagsRequest{Add: []string{"Billing"}, Remove: []string{"Old"}})
	check("ChangeTicketTags", err == nil && changed.Tags[0].TagUUID == "tag-1", err)

	text := SupportSavedReplyRequest{Title: "Password reset", Text: "Hi {name}, use the reset link."}
	replies, err := support.ListSavedReplies(ctx, desk)
	check("ListSavedReplies", err == nil && replies.SavedReplies[0].Text == text.Text, err)
	saved, err := support.CreateSavedReply(ctx, desk, text)
	check("CreateSavedReply", err == nil && saved.SavedReplyUUID == "reply-1", err)
	saved, err = support.UpdateSavedReply(ctx, desk, "reply-1", text)
	check("UpdateSavedReply", err == nil && !saved.UpdatedAt.IsZero(), err)
	check("DeleteSavedReply", true, support.DeleteSavedReply(ctx, desk, "reply-1"))

	got, err := support.SetTicketPriority(
		ctx, desk, ticket, SetSupportTicketPriorityRequest{Priority: SupportPriorityUrgent})
	check("SetTicketPriority", err == nil && got.Priority == SupportPriorityUrgent, err)
	until := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	got, err = support.SnoozeTicket(ctx, desk, ticket, SnoozeSupportTicketRequest{Until: until})
	check("SnoozeTicket", err == nil && got.SnoozedUntil != nil, err)
	_, err = support.WakeTicket(ctx, desk, ticket)
	check("WakeTicket", true, err)
	got, err = support.MergeTicket(ctx, desk, ticket, MergeSupportTicketRequest{IntoTicketUUID: "ticket-2"})
	check("MergeTicket", err == nil && got.MergedInto != nil && got.MergedInto.Number == 1043, err)
	got, err = support.UnmergeTicket(ctx, desk, ticket)
	check("UnmergeTicket", err == nil && got.MergedInto == nil, err)

	if err := support.DeleteTag(ctx, desk, " "); err == nil {
		t.Fatal("DeleteTag accepted an empty tag")
	}
}
