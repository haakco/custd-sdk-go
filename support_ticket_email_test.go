package custd

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSupportTicketEmailStaffCalls(t *testing.T) {
	f := loadSupportDeskFixture(t)
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		seen = append(seen, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+string(body)))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(f.Staff.TicketEmailStaffResponse)
	}))
	defer srv.Close()
	client := NewClient(&ClientConfig{BaseURL: srv.URL, APIKey: "staff-token"})
	defer func() { _ = client.Close(context.Background()) }()

	list, err := client.Support.ListTicketEmailStaff(context.Background())
	if err != nil || len(list.Items) != 1 || list.Items[0].Enabled || !list.EveryoneTurnedOff {
		t.Fatalf("ListTicketEmailStaff = (%+v, %v)", list, err)
	}
	if _, err := client.Support.SetTicketEmailStaff(context.Background(), " user-1 ", false); err != nil {
		t.Fatalf("SetTicketEmailStaff: %v", err)
	}
	if _, err := client.Support.SetTicketEmailStaff(context.Background(), " ", false); err == nil {
		t.Fatal("SetTicketEmailStaff accepted an empty user")
	}
	want := []string{
		"GET /api/v1/support/ticket-emails/staff",
		`PUT /api/v1/support/ticket-emails/staff/user-1 {"enabled":false}`,
	}
	if strings.Join(seen, "\n") != strings.Join(want, "\n") {
		t.Fatalf("requests = %q, want %q", seen, want)
	}
}
