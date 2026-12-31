package custd

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCurrentAppProfileContactsRoutesAndDTOs(t *testing.T) {
	const (
		emailLinkID = "email-link-1"
		phoneLinkID = "phone-link-1"
	)
	var mu sync.Mutex
	var calls []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls = append(calls, r.Method+" "+r.URL.Path)
		mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer app-user-token" {
			t.Errorf("unexpected authorization header: %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == currentAppContactsPath,
			r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, currentAppContactsPath):
			_, _ = w.Write([]byte(`{"emails":[{"id":"email-link-1","email":"ada@example.com","isPrimary":true,"verified":true,"createdAt":"2026-11-20T06:00:00Z","updatedAt":"2026-11-20T06:00:00Z"}],"phones":null,"defaultPhoneRegion":"ZA"}`))
		case strings.HasSuffix(r.URL.Path, "/verify"):
			kind := "email"
			if strings.Contains(r.URL.Path, "/phones/") {
				kind = "phone"
			}
			_, _ = fmt.Fprintf(w, `{"contactKind":%q,"linkId":"link-1","destination":"masked","expiresAt":"2026-11-20T06:15:00Z","lastSentAt":"2026-11-20T06:00:00Z"}`, kind)
		case strings.Contains(r.URL.Path, "/emails"):
			_, _ = w.Write([]byte(`{"id":"email-link-1","email":"ada@example.com","isPrimary":true,"verified":true,"createdAt":"2026-11-20T06:00:00Z","updatedAt":"2026-11-20T06:00:00Z"}`))
		default:
			_, _ = w.Write([]byte(`{"id":"phone-link-1","e164":"+27821234567","epp":"+27.821234567","international":"+27 82 123 4567","national":"082 123 4567","numberType":"mobile","isPrimary":true,"verified":true,"createdAt":"2026-11-20T06:00:00Z","updatedAt":"2026-11-20T06:00:00Z"}`))
		}
	}))
	defer server.Close()

	client := NewClient(&ClientConfig{BaseURL: server.URL, FlushInterval: time.Hour})
	t.Cleanup(func() { _ = client.Close(t.Context()) })
	ctx, token := t.Context(), "app-user-token"

	list, err := client.ListCurrentAppProfileContacts(ctx, token)
	if err != nil || list.DefaultPhoneRegion != "ZA" || len(list.Emails) != 1 || list.Phones == nil || len(list.Phones) != 0 {
		t.Fatalf("list contacts = %#v, %v", list, err)
	}
	if _, err := client.AddCurrentAppProfileEmail(ctx, token, AddContactEmailRequest{Email: "ada@example.com"}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.PromoteCurrentAppProfileEmail(ctx, token, emailLinkID); err != nil {
		t.Fatal(err)
	}
	ch, err := client.StartCurrentAppProfileEmailVerification(ctx, token, emailLinkID)
	if err != nil || ch.ContactKind != ContactPointKindEmail {
		t.Fatalf("start email verify = %#v, %v", ch, err)
	}
	if _, err := client.ConfirmCurrentAppProfileEmailVerification(ctx, token, emailLinkID, ConfirmContactVerificationRequest{Code: "123456"}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.RemoveCurrentAppProfileEmail(ctx, token, emailLinkID); err != nil {
		t.Fatal(err)
	}
	phone, err := client.AddCurrentAppProfilePhone(ctx, token, AddContactPhoneRequest{Phone: "082 123 4567", Region: "ZA"})
	if err != nil || phone.E164 != "+27821234567" || phone.Epp != "+27.821234567" {
		t.Fatalf("add phone = %#v, %v", phone, err)
	}
	if _, err := client.PromoteCurrentAppProfilePhone(ctx, token, phoneLinkID); err != nil {
		t.Fatal(err)
	}
	pch, err := client.StartCurrentAppProfilePhoneVerification(ctx, token, phoneLinkID)
	if err != nil || pch.ContactKind != ContactPointKindPhone {
		t.Fatalf("start phone verify = %#v, %v", pch, err)
	}
	if _, err := client.ConfirmCurrentAppProfilePhoneVerification(ctx, token, phoneLinkID, ConfirmContactVerificationRequest{Code: "654321"}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.RemoveCurrentAppProfilePhone(ctx, token, phoneLinkID); err != nil {
		t.Fatal(err)
	}

	want := []string{
		"GET /api/v1/app/profile/contacts",
		"POST /api/v1/app/profile/contacts/emails",
		"POST /api/v1/app/profile/contacts/emails/email-link-1/primary",
		"POST /api/v1/app/profile/contacts/emails/email-link-1/verify",
		"POST /api/v1/app/profile/contacts/emails/email-link-1/verify/confirm",
		"DELETE /api/v1/app/profile/contacts/emails/email-link-1",
		"POST /api/v1/app/profile/contacts/phones",
		"POST /api/v1/app/profile/contacts/phones/phone-link-1/primary",
		"POST /api/v1/app/profile/contacts/phones/phone-link-1/verify",
		"POST /api/v1/app/profile/contacts/phones/phone-link-1/verify/confirm",
		"DELETE /api/v1/app/profile/contacts/phones/phone-link-1",
	}
	mu.Lock()
	defer mu.Unlock()
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %v; want %v", calls, want)
	}

	secret := ConfirmContactVerificationRequest{Code: "999888"}
	if strings.Contains(fmt.Sprint(secret), "999888") || strings.Contains(fmt.Sprintf("%#v", secret), "999888") {
		t.Fatalf("ConfirmContactVerificationRequest leaked code in formatted output")
	}
}
