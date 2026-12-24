package custd

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSupportInboxCalls(t *testing.T) {
	f := loadSupportDeskFixture(t)
	const ticketPath = "/api/v1/support/desks/desk-1/staff/tickets/ticket-1"
	answers := map[string]json.RawMessage{
		"/api/v1/support/staff":                       f.Staff.StaffMembersResponse,
		"/api/v1/support/queue/summary":               f.Staff.QueueSummaryResponse,
		"/api/v1/support/queue/live-grant":            f.Staff.QueueLiveGrantResponse,
		ticketPath + "/reopen":                        json.RawMessage(`{"ticketUuid":"ticket-1"}`),
		ticketPath + "/scheduled-replies":             f.Staff.ScheduledReplyResponse,
		ticketPath + "/scheduled-replies/scheduled-1": f.Staff.ScheduledReplyResponse,
	}
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		seen = append(seen, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+r.Header.Get("Idempotency-Key")+" "+string(body)))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(answers[r.URL.Path])
	}))
	defer srv.Close()
	client := NewClient(&ClientConfig{BaseURL: srv.URL, APIKey: "staff-token"})
	defer func() { _ = client.Close(context.Background()) }()
	ctx := context.Background()

	staff, err := client.Support.ListStaff(ctx)
	if err != nil || len(staff.Items) != 1 || !staff.Items[0].IsYou {
		t.Fatalf("ListStaff = (%+v, %v)", staff, err)
	}
	summary, err := client.Support.GetQueueSummary(ctx)
	if err != nil || *summary != (SupportQueueSummary{Waiting: 14, Mine: 2, Unassigned: 9, Snoozed: 4, Unread: 3}) {
		t.Fatalf("GetQueueSummary = (%+v, %v)", summary, err)
	}
	grant, err := client.Support.CreateQueueLiveGrant(ctx)
	if err != nil || grant.Token != "grant-1" || grant.ExpiresAt.IsZero() {
		t.Fatalf("CreateQueueLiveGrant = (%+v, %v)", grant, err)
	}
	if _, err := client.Support.ReopenStaffTicket(ctx, "desk-1", "ticket-1"); err != nil {
		t.Fatalf("ReopenStaffTicket: %v", err)
	}
	reply := ScheduleSupportStaffReplyRequest{
		ReplySupportStaffTicketRequest: ReplySupportStaffTicketRequest{Text: "All fixed."}, Resolve: true,
	}
	scheduled, err := client.Support.ScheduleStaffReply(ctx, "desk-1", "ticket-1", reply, "idem-1")
	if err != nil || !scheduled.Resolve || scheduled.SendAt.IsZero() {
		t.Fatalf("ScheduleStaffReply = (%+v, %v)", scheduled, err)
	}
	returned, err := client.Support.CancelScheduledReply(ctx, "desk-1", "ticket-1", scheduled.ScheduledReplyUUID)
	if err != nil || returned.Text != "All fixed." {
		t.Fatalf("CancelScheduledReply = (%+v, %v)", returned, err)
	}
	if _, err := client.Support.CancelScheduledReply(ctx, "desk-1", "ticket-1", " "); err == nil {
		t.Fatal("CancelScheduledReply accepted an empty reply")
	}
	want := []string{
		"GET /api/v1/support/staff",
		"GET /api/v1/support/queue/summary",
		"POST /api/v1/support/queue/live-grant",
		"POST " + ticketPath + "/reopen",
		"POST " + ticketPath + `/scheduled-replies idem-1 {"text":"All fixed.","resolve":true}`,
		"DELETE " + ticketPath + "/scheduled-replies/scheduled-1",
	}
	if strings.Join(seen, "\n") != strings.Join(want, "\n") {
		t.Fatalf("requests = %q, want %q", seen, want)
	}
}

func TestSupportTicketViewersAndReplyRulesDecode(t *testing.T) {
	f := loadSupportDeskFixture(t)
	var detail SupportStaffTicketDetail
	if err := json.Unmarshal(f.Staff.StaffTicketDetailResponse, &detail); err != nil {
		t.Fatal(err)
	}
	if len(detail.Viewers) != 1 || detail.Viewers[0].Name != "Sam Lee" ||
		detail.ReplyRules == nil || detail.ReplyRules.ChannelSlug != "email" ||
		detail.ReplyRules.MaxTotalFileBytes != 18874368 {
		t.Fatalf("detail = %+v", detail)
	}
	if len(detail.Ticket.Tags) != 1 || detail.Ticket.Priority != SupportPriorityUrgent ||
		len(detail.MergedFrom) != 1 || detail.MergedFrom[0].Number != 1041 {
		t.Fatalf("sorting fields = %+v, merged from %+v", detail.Ticket, detail.MergedFrom)
	}
}
