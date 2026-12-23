package custd

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReplaceServerCredentialsRoutes(t *testing.T) {
	var requests []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.RequestURI())
		switch r.URL.Path {
		case "/api/v1/admin/apps/meridian/server-credentials/cli-app-1/replace":
			_, _ = io.WriteString(w, `{"clientId":"cli-app-1","clientSecret":"sec-new","app":"meridian","scope":"apps.audit.write"}`)
		case "/api/v1/admin/environments/env-1/server-credentials/cli-env-1/replace":
			_, _ = io.WriteString(w, `{"clientId":"cli-env-1","clientSecret":"sec-env","environmentId":"env-1","scope":"support.write","scopes":["support.write"],"services":["support"]}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.RequestURI())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewClient(&ClientConfig{BaseURL: srv.URL, APIKey: "tok"})
	ctx := context.Background()

	appCred, err := client.Admin.AuthProjects.ReplaceAppServerCredential(ctx, "meridian", "cli-app-1", AuthProjectRequestOptions{IdempotencyKey: "k-app"})
	if err != nil || appCred.ClientID != "cli-app-1" || appCred.ClientSecret != "sec-new" || appCred.App != "meridian" || appCred.Scope != "apps.audit.write" {
		t.Fatalf("ReplaceAppServerCredential = (%+v, %v)", appCred, err)
	}
	envCred, err := client.Admin.AuthProjects.ReplaceEnvironmentServerCredential(ctx, "env-1", "cli-env-1", AuthProjectRequestOptions{IdempotencyKey: "k-env"})
	if err != nil || envCred.ClientID != "cli-env-1" || envCred.ClientSecret != "sec-env" || envCred.EnvironmentID != "env-1" || len(envCred.Services) != 1 || envCred.Services[0] != "support" {
		t.Fatalf("ReplaceEnvironmentServerCredential = (%+v, %v)", envCred, err)
	}
	if len(requests) != 2 ||
		requests[0] != "POST /api/v1/admin/apps/meridian/server-credentials/cli-app-1/replace" ||
		requests[1] != "POST /api/v1/admin/environments/env-1/server-credentials/cli-env-1/replace" {
		t.Fatalf("unexpected requests: %v", requests)
	}
}

func TestMobileErrorKeyLifecycleRoutes(t *testing.T) {
	const keyJSON = `{"keyUuid":"mk-1","siteUuid":"site-1","name":"iOS","keyPrefix":"mk_pref","enabled":true,"createdAt":"2026-12-21T00:00:00Z","updatedAt":"2026-12-21T00:00:00Z"}`
	const prevJSON = `{"keyUuid":"mk-0","siteUuid":"site-1","name":"iOS","keyPrefix":"mk_old","enabled":true,"expiresAt":"2026-12-22T00:00:00Z","createdAt":"2026-12-20T00:00:00Z","updatedAt":"2026-12-21T00:00:00Z"}`
	var recorded []struct {
		method string
		uri    string
		body   string
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		recorded = append(recorded, struct {
			method string
			uri    string
			body   string
		}{r.Method, r.URL.RequestURI(), string(raw)})
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sites/site-1/mobile-error-keys":
			_, _ = io.WriteString(w, `{"mobileErrorIntakeEnabled":true,"keys":[`+keyJSON+`]}`)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/sites/site-1/mobile-error-keys":
			_, _ = io.WriteString(w, `{"key":`+keyJSON+`,"mobileKey":"mob_pk_secret"}`)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/sites/site-1/mobile-error-keys/mk-1/rotate":
			_, _ = io.WriteString(w, `{"key":`+keyJSON+`,"mobileKey":"mob_pk_next","previousKey":`+prevJSON+`}`)
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/sites/site-1/mobile-error-keys/mk-1/enabled":
			_, _ = io.WriteString(w, `{"keyUuid":"mk-1","siteUuid":"site-1","name":"iOS","keyPrefix":"mk_pref","enabled":false,"createdAt":"2026-12-21T00:00:00Z","updatedAt":"2026-12-21T00:00:00Z"}`)
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/sites/site-1/mobile-error-keys/mk-1":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/sites/site-1/mobile-error-intake":
			_, _ = io.WriteString(w, `{"mobileErrorIntakeEnabled":false}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.RequestURI())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewClient(&ClientConfig{BaseURL: srv.URL, APIKey: "tok"})
	ctx := context.Background()

	list, err := client.Admin.Sites.ListMobileErrorKeys(ctx, "acme", "site-1")
	if err != nil || !list.MobileErrorIntakeEnabled || len(list.Keys) != 1 || list.Keys[0].KeyUUID != "mk-1" || list.Keys[0].SiteUUID != "site-1" {
		t.Fatalf("ListMobileErrorKeys = (%+v, %v)", list, err)
	}
	created, err := client.Admin.Sites.CreateMobileErrorKey(ctx, "acme", "site-1", CreateMobileErrorKeyRequest{Name: "iOS"})
	if err != nil || created.MobileKey != "mob_pk_secret" || created.Key.KeyUUID != "mk-1" {
		t.Fatalf("CreateMobileErrorKey = (%+v, %v)", created, err)
	}
	zero := 0
	rotatedDefault, err := client.Admin.Sites.RotateMobileErrorKey(ctx, "acme", "site-1", "mk-1", RotateMobileErrorKeyRequest{})
	if err != nil || rotatedDefault.MobileKey != "mob_pk_next" || rotatedDefault.PreviousKey.KeyUUID != "mk-0" || rotatedDefault.PreviousKey.ExpiresAt == nil {
		t.Fatalf("RotateMobileErrorKey(default) = (%+v, %v)", rotatedDefault, err)
	}
	if _, err := client.Admin.Sites.RotateMobileErrorKey(ctx, "acme", "site-1", "mk-1", RotateMobileErrorKeyRequest{OverlapHours: new(int64(zero))}); err != nil {
		t.Fatalf("RotateMobileErrorKey(zero): %v", err)
	}
	hours := 48
	if _, err := client.Admin.Sites.RotateMobileErrorKey(ctx, "acme", "site-1", "mk-1", RotateMobileErrorKeyRequest{OverlapHours: new(int64(hours))}); err != nil {
		t.Fatalf("RotateMobileErrorKey(48): %v", err)
	}
	toggled, err := client.Admin.Sites.SetMobileErrorKeyEnabled(ctx, "acme", "site-1", "mk-1", SetMobileErrorKeyEnabledRequest{Enabled: new(false)})
	if err != nil || toggled.Enabled || toggled.KeyUUID != "mk-1" {
		t.Fatalf("SetMobileErrorKeyEnabled = (%+v, %v)", toggled, err)
	}
	if err := client.Admin.Sites.RevokeMobileErrorKey(ctx, "acme", "site-1", "mk-1"); err != nil {
		t.Fatalf("RevokeMobileErrorKey: %v", err)
	}
	intake, err := client.Admin.Sites.SetMobileErrorIntakeEnabled(ctx, "acme", "site-1", SetMobileErrorIntakeEnabledRequest{Enabled: new(false)})
	if err != nil || intake.MobileErrorIntakeEnabled {
		t.Fatalf("SetMobileErrorIntakeEnabled = (%+v, %v)", intake, err)
	}

	assertMobileErrorKeyBodiesAndQuery(t, recorded)
}

func assertMobileErrorKeyBodiesAndQuery(t *testing.T, recorded []struct {
	method string
	uri    string
	body   string
}) {
	t.Helper()
	want := []struct {
		method string
		uri    string
		body   string
	}{
		{http.MethodGet, "/api/v1/sites/site-1/mobile-error-keys?companySlug=acme", ""},
		{http.MethodPost, "/api/v1/sites/site-1/mobile-error-keys?companySlug=acme", `{"name":"iOS"}`},
		{http.MethodPost, "/api/v1/sites/site-1/mobile-error-keys/mk-1/rotate?companySlug=acme", `{}`},
		{http.MethodPost, "/api/v1/sites/site-1/mobile-error-keys/mk-1/rotate?companySlug=acme", `{"overlapHours":0}`},
		{http.MethodPost, "/api/v1/sites/site-1/mobile-error-keys/mk-1/rotate?companySlug=acme", `{"overlapHours":48}`},
		{http.MethodPut, "/api/v1/sites/site-1/mobile-error-keys/mk-1/enabled?companySlug=acme", `{"enabled":false}`},
		{http.MethodDelete, "/api/v1/sites/site-1/mobile-error-keys/mk-1?companySlug=acme", ""},
		{http.MethodPut, "/api/v1/sites/site-1/mobile-error-intake?companySlug=acme", `{"enabled":false}`},
	}
	if len(recorded) != len(want) {
		t.Fatalf("recorded %d requests, want %d: %+v", len(recorded), len(want), recorded)
	}
	for i, w := range want {
		if recorded[i].method != w.method || recorded[i].uri != w.uri || recorded[i].body != w.body {
			t.Errorf("request[%d] = %+v, want %+v", i, recorded[i], w)
		}
	}
}

func TestSupportSF14OptionalFieldsDecode(t *testing.T) {
	var queue ListSupportQueueResponse
	const payload = `{
		"items": [{
			"ticket": {"ticketUuid":"t1","deskUuid":"d1","number":1,"mailboxUuid":"m1","sourceSlug":"email","statusSlug":"open","isInternal":false,"openedAt":"2026-12-21T00:00:00Z","lastMessageAt":"2026-12-21T00:00:00Z","lastSequence":1,"hasFailedDelivery":true,"subject":"Help"},
			"deskName": "Support",
			"mailboxName": "Inbox",
			"unreadCount": 1,
			"hasFailedDelivery": true
		}],
		"totalCount": 1,
		"heldCount": 3,
		"heldSourceUuid": "src-1",
		"heldDeskUuid": "desk-1"
	}`
	if err := json.Unmarshal([]byte(payload), &queue); err != nil {
		t.Fatalf("decode queue: %v", err)
	}
	if queue.HeldCount != 3 || queue.HeldSourceUUID != "src-1" || queue.HeldDeskUUID != "desk-1" {
		t.Fatalf("unexpected queue held fields: %+v", queue)
	}
	if !queue.Items[0].HasFailedDelivery || !queue.Items[0].Ticket.HasFailedDelivery {
		t.Fatalf("unexpected failed delivery flags: %+v", queue.Items[0])
	}
	var detail SupportStaffTicketDetail
	if err := json.Unmarshal([]byte(`{"activeWriters":[{"staffUserUuid":"u1","authorName":"Ada","kindSlug":"reply","updatedAt":"2026-12-21T00:00:00Z"}]}`), &detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	if len(detail.ActiveWriters) != 1 || detail.ActiveWriters[0].AuthorName != "Ada" {
		t.Fatalf("unexpected active writers: %+v", detail.ActiveWriters)
	}
	var desk SupportDesk
	if err := json.Unmarshal([]byte(`{"deskUuid":"d1","name":"Support","enabled":true,"retentionDays":90,"autoResolveDays":7,"autoCloseDays":14,"reminderHours":null,"heldCount":2,"createdAt":"2026-12-21T00:00:00Z","updatedAt":"2026-12-21T00:00:00Z"}`), &desk); err != nil {
		t.Fatalf("decode desk: %v", err)
	}
	if desk.HeldCount != 2 {
		t.Fatalf("desk.HeldCount = %d, want 2", desk.HeldCount)
	}
	var mb SupportMailbox
	if err := json.Unmarshal([]byte(`{"mailboxUuid":"m1","deskUuid":"d1","name":"Inbox","senderName":"Support","staffNoticeMode":"all","isDefault":true,"heldCount":4,"sources":[{"sourceUuid":"s1","mailboxUuid":"m1","sourceSlug":"email","state":"active","heldCount":4,"createdAt":"2026-12-21T00:00:00Z"}],"createdAt":"2026-12-21T00:00:00Z","updatedAt":"2026-12-21T00:00:00Z"}`), &mb); err != nil {
		t.Fatalf("decode mailbox: %v", err)
	}
	if mb.HeldCount != 4 || len(mb.Sources) != 1 || mb.Sources[0].HeldCount != 4 {
		t.Fatalf("unexpected mailbox held counts: %+v", mb)
	}
}
