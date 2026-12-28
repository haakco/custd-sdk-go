package custd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type supportDeskFixture struct {
	IDs struct {
		EnvironmentUUID      string `json:"environmentUuid"`
		OtherEnvironmentUUID string `json:"otherEnvironmentUuid"`
		DeskUUID             string `json:"deskUuid"`
		MailboxUUID          string `json:"mailboxUuid"`
		TicketUUID           string `json:"ticketUuid"`
		MessageUUID          string `json:"messageUuid"`
		AttachmentUUID       string `json:"attachmentUuid"`
		DeliveryUUID         string `json:"deliveryUuid"`
		ExportUUID           string `json:"exportUuid"`
		StaffUserUUID        string `json:"staffUserUuid"`
		AccountID            string `json:"accountId"`
		RequesterID          string `json:"requesterId"`
		ClientID             string `json:"clientId"`
	} `json:"ids"`
	OpenTicketRequest           OpenSupportTicketRequest       `json:"openTicketRequest"`
	OpenTicketResponse          json.RawMessage                `json:"openTicketResponse"`
	ListTicketsResponse         json.RawMessage                `json:"listTicketsResponse"`
	TicketDetailResponse        json.RawMessage                `json:"ticketDetailResponse"`
	ListMessagesResponse        json.RawMessage                `json:"listMessagesResponse"`
	AddMessageRequest           AddSupportMessageRequest       `json:"addMessageRequest"`
	AddMessageResponse          json.RawMessage                `json:"addMessageResponse"`
	ResolveTicketRequest        ResolveSupportTicketRequest    `json:"resolveTicketRequest"`
	ResolveTicketResponse       json.RawMessage                `json:"resolveTicketResponse"`
	MarkReadRequest             MarkSupportTicketReadRequest   `json:"markReadRequest"`
	UploadAttachmentResponse    json.RawMessage                `json:"uploadAttachmentResponse"`
	CreateAttachmentLinkRequest CreateSupportDownloadLinkInput `json:"createAttachmentLinkRequest"`
	DownloadLinkResponse        json.RawMessage                `json:"downloadLinkResponse"`
	EraseAccountResponse        json.RawMessage                `json:"eraseAccountResponse"`
	AnonymiseRequesterResponse  json.RawMessage                `json:"anonymiseRequesterResponse"`
	Staff                       struct {
		ListDesksResponse         json.RawMessage                `json:"listDesksResponse"`
		CreateDeskRequest         CreateSupportDeskRequest       `json:"createDeskRequest"`
		CreateDeskResponse        json.RawMessage                `json:"createDeskResponse"`
		ListQueueResponse         json.RawMessage                `json:"listQueueResponse"`
		DeskSettingsResponse      json.RawMessage                `json:"deskSettingsResponse"`
		UpdateDeskSettingsRequest UpdateSupportDeskSettingsInput `json:"updateDeskSettingsRequest"`
		DeskStatusResponse        json.RawMessage                `json:"deskStatusResponse"`
		StaffMembersResponse      json.RawMessage                `json:"staffMembersResponse"`
		QueueSummaryResponse      json.RawMessage                `json:"queueSummaryResponse"`
		QueueLiveGrantResponse    json.RawMessage                `json:"queueLiveGrantResponse"`
		ScheduledReplyResponse    json.RawMessage                `json:"scheduledReplyResponse"`
		SortingCalls              []supportCall                  `json:"sortingCalls"`
		TicketEmailStaffResponse  json.RawMessage                `json:"ticketEmailStaffResponse"`
		ListMailboxesResponse     json.RawMessage                `json:"listMailboxesResponse"`
		CreateMailboxRequest      CreateSupportMailboxRequest    `json:"createMailboxRequest"`
		UpdateMailboxRequest      UpdateSupportMailboxRequest    `json:"updateMailboxRequest"`
		Mailbox                   json.RawMessage                `json:"mailbox"`
		OpenStaffTicketRequest    OpenSupportStaffTicketRequest  `json:"openStaffTicketRequest"`
		StaffTicketDetailResponse json.RawMessage                `json:"staffTicketDetailResponse"`
		ReplyStaffTicketRequest   ReplySupportStaffTicketRequest `json:"replyStaffTicketRequest"`
		AddStaffNoteRequest       AddSupportStaffNoteRequest     `json:"addStaffNoteRequest"`
		StaffReplyMessage         json.RawMessage                `json:"staffReplyMessage"`
		StaffNoteMessage          json.RawMessage                `json:"staffNoteMessage"`
		AssignTicketRequest       AssignSupportTicketRequest     `json:"assignTicketRequest"`
		StaffTicket               json.RawMessage                `json:"staffTicket"`
		SaveDraftRequest          SaveSupportDraftRequest        `json:"saveDraftRequest"`
		StaffDraft                json.RawMessage                `json:"staffDraft"`
		RetryDeliveryResponse     json.RawMessage                `json:"retryDeliveryResponse"`
		ExportResponse            json.RawMessage                `json:"exportResponse"`
	} `json:"staff"`
	EnvironmentServerCredentials struct {
		ListResponse   json.RawMessage                          `json:"listResponse"`
		CreateRequest  CreateEnvironmentServerCredentialRequest `json:"createRequest"`
		CreateResponse json.RawMessage                          `json:"createResponse"`
		UpdateRequest  UpdateEnvironmentServerCredentialRequest `json:"updateRequest"`
		UpdateResponse json.RawMessage                          `json:"updateResponse"`
	} `json:"environmentServerCredentials"`
	Errors map[string]struct {
		Status              int             `json:"status"`
		RetryAfterSeconds   int             `json:"retryAfterSeconds"`
		Body                json.RawMessage `json:"body"`
		ExpectedCode        string          `json:"expectedCode"`
		ExpectedUnavailable bool            `json:"expectedUnavailable"`
	} `json:"errors"`
	SignInTokens struct {
		ValidMatching struct {
			Token                   string           `json:"token"`
			ExpectedEnvironmentUUID string           `json:"expectedEnvironmentUuid"`
			ExpectedAccount         SupportAccount   `json:"expectedAccount"`
			ExpectedUser            SupportActorUser `json:"expectedUser"`
		} `json:"validMatching"`
		ValidAlternateClaims struct {
			Token                   string           `json:"token"`
			ExpectedEnvironmentUUID string           `json:"expectedEnvironmentUuid"`
			ExpectedAccount         SupportAccount   `json:"expectedAccount"`
			ExpectedUser            SupportActorUser `json:"expectedUser"`
		} `json:"validAlternateClaims"`
		MismatchedEnvironment struct {
			Token                   string `json:"token"`
			ExpectedEnvironmentUUID string `json:"expectedEnvironmentUuid"`
		} `json:"mismatchedEnvironment"`
		MissingEnvironment struct {
			Token                   string `json:"token"`
			ExpectedEnvironmentUUID string `json:"expectedEnvironmentUuid"`
		} `json:"missingEnvironment"`
		MissingAccount struct {
			Token                   string `json:"token"`
			ExpectedEnvironmentUUID string `json:"expectedEnvironmentUuid"`
		} `json:"missingAccount"`
	} `json:"signInTokens"`
}

func loadSupportDeskFixture(t *testing.T) supportDeskFixture {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "contract-fixtures", "support-desk.json"))
	if err != nil {
		t.Fatalf("read support-desk fixture: %v", err)
	}
	var f supportDeskFixture
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatalf("unmarshal support-desk fixture: %v", err)
	}
	return f
}

func TestSupportEnvironmentClient(t *testing.T) {
	f := loadSupportDeskFixture(t)
	ctx := context.Background()
	zipPayload := []byte("PK\x03\x04support-export")
	envBase := "/api/v1/support/environments/" + f.IDs.EnvironmentUUID

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer support-token" {
			t.Errorf("Authorization = %q, want Bearer support-token", got)
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == envBase+"/tickets":
			if got := r.Header.Get("Idempotency-Key"); got != "idem-open-1" {
				t.Errorf("Idempotency-Key = %q, want idem-open-1", got)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write(f.OpenTicketResponse)
		case r.Method == http.MethodGet && r.URL.Path == envBase+"/tickets":
			q := r.URL.Query()
			if q.Get("accountId") != f.IDs.AccountID || q.Get("userId") != f.IDs.RequesterID || q.Get("status") != "waiting_on_support" || q.Get("limit") != "25" || q.Get("cursor") != "c1" {
				t.Errorf("unexpected list query: %s", r.URL.RawQuery)
			}
			_, _ = w.Write(f.ListTicketsResponse)
		case r.Method == http.MethodGet && r.URL.Path == envBase+"/tickets/"+f.IDs.TicketUUID:
			if r.URL.Query().Get("accountId") != f.IDs.AccountID {
				t.Errorf("missing accountId on get ticket")
			}
			_, _ = w.Write(f.TicketDetailResponse)
		case r.Method == http.MethodGet && r.URL.Path == envBase+"/tickets/"+f.IDs.TicketUUID+"/messages":
			if r.URL.Query().Get("accountId") != f.IDs.AccountID {
				t.Errorf("missing accountId on list messages")
			}
			_, _ = w.Write(f.ListMessagesResponse)
		case r.Method == http.MethodPost && r.URL.Path == envBase+"/tickets/"+f.IDs.TicketUUID+"/messages":
			if got := r.Header.Get("Idempotency-Key"); got != "idem-msg-1" {
				t.Errorf("Idempotency-Key = %q, want idem-msg-1", got)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write(f.AddMessageResponse)
		case r.Method == http.MethodPost && r.URL.Path == envBase+"/tickets/"+f.IDs.TicketUUID+"/resolve":
			_, _ = w.Write(f.ResolveTicketResponse)
		case r.Method == http.MethodPut && r.URL.Path == envBase+"/tickets/"+f.IDs.TicketUUID+"/read":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == envBase+"/attachments":
			mr, err := r.MultipartReader()
			if err != nil {
				t.Fatalf("expected multipart request: %v", err)
			}
			var gotAccount, gotFilename string
			var gotData []byte
			for {
				part, err := mr.NextPart()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatalf("read multipart part: %v", err)
				}
				b, _ := io.ReadAll(part)
				switch part.FormName() {
				case "accountId":
					gotAccount = string(b)
				case "file":
					gotFilename = part.FileName()
					gotData = b
				}
			}
			if gotAccount != f.IDs.AccountID || gotFilename != "screenshot.png" || !bytes.Equal(gotData, []byte("png-bytes")) {
				t.Errorf("unexpected multipart upload: account=%q file=%q data=%q", gotAccount, gotFilename, string(gotData))
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write(f.UploadAttachmentResponse)
		case r.Method == http.MethodPost && r.URL.Path == envBase+"/attachments/"+f.IDs.AttachmentUUID+"/link":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write(f.DownloadLinkResponse)
		case r.Method == http.MethodGet && r.URL.Path == envBase+"/accounts/"+f.IDs.AccountID+"/export":
			w.Header().Set("Content-Type", "application/zip")
			_, _ = w.Write(zipPayload)
		case r.Method == http.MethodDelete && r.URL.Path == envBase+"/accounts/"+f.IDs.AccountID:
			_, _ = w.Write(f.EraseAccountResponse)
		case r.Method == http.MethodPost && r.URL.Path == envBase+"/requesters/"+f.IDs.RequesterID+"/anonymise":
			_, _ = w.Write(f.AnonymiseRequesterResponse)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	envClient := NewSupportEnvironmentClient(srv.URL, "support-token", f.IDs.EnvironmentUUID)
	defer func() { _ = envClient.Close(ctx) }()

	opened, err := envClient.OpenTicket(ctx, f.OpenTicketRequest, "idem-open-1")
	if err != nil || opened.TicketUUID != f.IDs.TicketUUID || opened.Number != 1042 {
		t.Fatalf("OpenTicket = (%+v, %v)", opened, err)
	}

	listed, err := envClient.ListTickets(ctx, ListSupportTicketsOptions{
		AccountID: f.IDs.AccountID,
		UserID:    f.IDs.RequesterID,
		Status:    "waiting_on_support",
		Limit:     25,
		Cursor:    "c1",
	})
	if err != nil || len(listed.Items) != 1 || listed.TotalCount != 1 || listed.NextCursor != "eyJvIjoxfQ" {
		t.Fatalf("ListTickets = (%+v, %v)", listed, err)
	}

	detail, err := envClient.GetTicket(ctx, f.IDs.TicketUUID, f.IDs.AccountID, f.IDs.RequesterID)
	if err != nil || detail.Ticket.TicketUUID != f.IDs.TicketUUID || len(detail.Participants) != 1 || len(detail.Links) != 1 {
		t.Fatalf("GetTicket = (%+v, %v)", detail, err)
	}

	msgs, err := envClient.ListMessages(ctx, f.IDs.TicketUUID, f.IDs.AccountID, "")
	if err != nil || len(msgs.Items) != 1 || msgs.Items[0].MessageUUID != f.IDs.MessageUUID {
		t.Fatalf("ListMessages = (%+v, %v)", msgs, err)
	}

	added, err := envClient.AddMessage(ctx, f.IDs.TicketUUID, f.AddMessageRequest, "idem-msg-1")
	if err != nil || added.Sequence != 2 {
		t.Fatalf("AddMessage = (%+v, %v)", added, err)
	}

	resolved, err := envClient.ResolveTicket(ctx, f.IDs.TicketUUID, f.ResolveTicketRequest)
	if err != nil || resolved.StatusSlug != "resolved" {
		t.Fatalf("ResolveTicket = (%+v, %v)", resolved, err)
	}

	if err := envClient.MarkRead(ctx, f.IDs.TicketUUID, f.MarkReadRequest); err != nil {
		t.Fatalf("MarkRead error: %v", err)
	}

	att, err := envClient.UploadAttachment(ctx, f.IDs.AccountID, "screenshot.png", []byte("png-bytes"))
	if err != nil || att.AttachmentUUID != f.IDs.AttachmentUUID {
		t.Fatalf("UploadAttachment = (%+v, %v)", att, err)
	}

	link, err := envClient.CreateAttachmentLink(ctx, f.IDs.AttachmentUUID, f.CreateAttachmentLinkRequest)
	if err != nil || !strings.Contains(link.URL, "tok-123") {
		t.Fatalf("CreateAttachmentLink = (%+v, %v)", link, err)
	}

	exported, err := envClient.ExportAccount(ctx, f.IDs.AccountID)
	if err != nil || !bytes.Equal(exported, zipPayload) {
		t.Fatalf("ExportAccount = (%q, %v)", string(exported), err)
	}

	erased, err := envClient.EraseAccount(ctx, f.IDs.AccountID)
	if err != nil || erased.ErasedTickets != 1 || erased.DeletedFiles != 1 {
		t.Fatalf("EraseAccount = (%+v, %v)", erased, err)
	}

	anon, err := envClient.AnonymiseRequester(ctx, f.IDs.RequesterID)
	if err != nil || anon.Name != "Deleted user" {
		t.Fatalf("AnonymiseRequester = (%+v, %v)", anon, err)
	}
}

func TestSupportStaffClientAndEnvCredentials(t *testing.T) {
	f := loadSupportDeskFixture(t)
	ctx := context.Background()
	deskBase := "/api/v1/support/desks/" + f.IDs.DeskUUID
	staffBase := deskBase + "/staff"
	envCredBase := "/api/v1/admin/environments/" + f.IDs.EnvironmentUUID + "/server-credentials"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/support/desks":
			_, _ = w.Write(f.Staff.ListDesksResponse)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/support/desks":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write(f.Staff.CreateDeskResponse)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/support/queue":
			if r.URL.Query().Get("view") != "waiting" || r.URL.Query().Get("q") != "backups" {
				t.Errorf("unexpected queue query: %s", r.URL.RawQuery)
			}
			_, _ = w.Write(f.Staff.ListQueueResponse)
		case r.Method == http.MethodGet && r.URL.Path == deskBase+"/settings":
			_, _ = w.Write(f.Staff.DeskSettingsResponse)
		case r.Method == http.MethodPut && r.URL.Path == deskBase+"/settings":
			_, _ = w.Write(f.Staff.DeskSettingsResponse)
		case r.Method == http.MethodGet && r.URL.Path == deskBase+"/status":
			_, _ = w.Write(f.Staff.DeskStatusResponse)
		case r.Method == http.MethodGet && r.URL.Path == deskBase+"/mailboxes":
			_, _ = w.Write(f.Staff.ListMailboxesResponse)
		case r.Method == http.MethodPost && r.URL.Path == deskBase+"/mailboxes":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write(f.Staff.Mailbox)
		case r.Method == http.MethodPatch && r.URL.Path == deskBase+"/mailboxes/"+f.IDs.MailboxUUID:
			_, _ = w.Write(f.Staff.Mailbox)
		case r.Method == http.MethodPost && r.URL.Path == staffBase+"/tickets":
			if r.Header.Get("Idempotency-Key") != "idem-staff-open" {
				t.Errorf("missing Idempotency-Key on OpenStaffTicket")
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write(f.OpenTicketResponse)
		case r.Method == http.MethodGet && r.URL.Path == staffBase+"/tickets/"+f.IDs.TicketUUID:
			_, _ = w.Write(f.Staff.StaffTicketDetailResponse)
		case r.Method == http.MethodPost && r.URL.Path == staffBase+"/tickets/"+f.IDs.TicketUUID+"/replies":
			if r.Header.Get("Idempotency-Key") != "idem-staff-reply" {
				t.Errorf("missing Idempotency-Key on ReplyStaffTicket")
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write(f.Staff.StaffReplyMessage)
		case r.Method == http.MethodPost && r.URL.Path == staffBase+"/tickets/"+f.IDs.TicketUUID+"/notes":
			if r.Header.Get("Idempotency-Key") != "idem-staff-note" {
				t.Errorf("missing Idempotency-Key on AddStaffNote")
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write(f.Staff.StaffNoteMessage)
		case r.Method == http.MethodPut && r.URL.Path == staffBase+"/tickets/"+f.IDs.TicketUUID+"/assignee":
			_, _ = w.Write(f.Staff.StaffTicket)
		case r.Method == http.MethodPost && r.URL.Path == staffBase+"/tickets/"+f.IDs.TicketUUID+"/resolve":
			_, _ = w.Write(f.Staff.StaffTicket)
		case r.Method == http.MethodPut && r.URL.Path == staffBase+"/tickets/"+f.IDs.TicketUUID+"/draft":
			_, _ = w.Write(f.Staff.StaffDraft)
		case r.Method == http.MethodDelete && r.URL.Path == staffBase+"/tickets/"+f.IDs.TicketUUID+"/draft":
			if r.URL.Query().Get("kind") != "note" {
				t.Errorf("unexpected draft kind query: %s", r.URL.RawQuery)
			}
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == staffBase+"/deliveries/"+f.IDs.DeliveryUUID+"/retry":
			_, _ = w.Write(f.Staff.RetryDeliveryResponse)
		case r.Method == http.MethodPost && r.URL.Path == deskBase+"/exports":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write(f.Staff.ExportResponse)
		case r.Method == http.MethodGet && r.URL.Path == deskBase+"/exports/"+f.IDs.ExportUUID:
			_, _ = w.Write(f.Staff.ExportResponse)
		case r.Method == http.MethodGet && r.URL.Path == envCredBase:
			_, _ = w.Write(f.EnvironmentServerCredentials.ListResponse)
		case r.Method == http.MethodPost && r.URL.Path == envCredBase:
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write(f.EnvironmentServerCredentials.CreateResponse)
		case r.Method == http.MethodPatch && r.URL.Path == envCredBase+"/"+f.IDs.ClientID:
			_, _ = w.Write(f.EnvironmentServerCredentials.UpdateResponse)
		case r.Method == http.MethodDelete && r.URL.Path == envCredBase+"/"+f.IDs.ClientID:
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewClient(&ClientConfig{BaseURL: srv.URL, APIKey: "staff-token"})
	defer func() { _ = client.Close(ctx) }()

	desks, err := client.Support.ListDesks(ctx)
	if err != nil || len(desks.Items) != 1 {
		t.Fatalf("ListDesks = (%+v, %v)", desks, err)
	}
	createdDesk, err := client.Support.CreateDesk(ctx, f.Staff.CreateDeskRequest)
	if err != nil || createdDesk.Desk.DeskUUID != f.IDs.DeskUUID {
		t.Fatalf("CreateDesk = (%+v, %v)", createdDesk, err)
	}
	queue, err := client.Support.ListQueue(ctx, ListSupportQueueOptions{View: "waiting", Query: "backups"})
	if err != nil || len(queue.Items) != 1 || queue.Items[0].DeskName != "Support" ||
		len(queue.HeldReasons) != 1 || queue.HeldReasons[0] != (SupportHeldReason{Reason: "rate_limited", Count: 3}) {
		t.Fatalf("ListQueue = (%+v, %v)", queue, err)
	}
	settings, err := client.Support.GetDeskSettings(ctx, f.IDs.DeskUUID)
	if err != nil || len(settings.EnvironmentNoticeStaff) != 1 {
		t.Fatalf("GetDeskSettings = (%+v, %v)", settings, err)
	}
	updatedSettings, err := client.Support.UpdateDeskSettings(ctx, f.IDs.DeskUUID, f.Staff.UpdateDeskSettingsRequest)
	if err != nil || updatedSettings.Desk.DeskUUID != f.IDs.DeskUUID {
		t.Fatalf("UpdateDeskSettings = (%+v, %v)", updatedSettings, err)
	}
	status, err := client.Support.GetDeskStatus(ctx, f.IDs.DeskUUID)
	if err != nil || status.FailedDeliveryCount != 1 || status.UsageToday.EmailsSent != 25 ||
		status.FairUseCaps.MaxAttachmentBytesPerDay != 1<<30 || !status.BetaFreeTier {
		t.Fatalf("GetDeskStatus = (%+v, %v)", status, err)
	}
	mailboxes, err := client.Support.ListMailboxes(ctx, f.IDs.DeskUUID)
	if err != nil || len(mailboxes.Items) != 1 || len(mailboxes.Items[0].Sources) != 1 {
		t.Fatalf("ListMailboxes = (%+v, %v)", mailboxes, err)
	}
	if _, err := client.Support.CreateMailbox(ctx, f.IDs.DeskUUID, f.Staff.CreateMailboxRequest); err != nil {
		t.Fatalf("CreateMailbox: %v", err)
	}
	if _, err := client.Support.UpdateMailbox(ctx, f.IDs.DeskUUID, f.IDs.MailboxUUID, f.Staff.UpdateMailboxRequest); err != nil {
		t.Fatalf("UpdateMailbox: %v", err)
	}
	if _, err := client.Support.OpenStaffTicket(ctx, f.IDs.DeskUUID, f.Staff.OpenStaffTicketRequest, "idem-staff-open"); err != nil {
		t.Fatalf("OpenStaffTicket: %v", err)
	}
	detail, err := client.Support.GetStaffTicket(ctx, f.IDs.DeskUUID, f.IDs.TicketUUID)
	if err != nil || len(detail.Messages) != 2 || len(detail.Drafts) != 1 || len(detail.Deliveries) != 1 {
		t.Fatalf("GetStaffTicket = (%+v, %v)", detail, err)
	}
	reply, err := client.Support.ReplyStaffTicket(ctx, f.IDs.DeskUUID, f.IDs.TicketUUID, f.Staff.ReplyStaffTicketRequest, "idem-staff-reply")
	if err != nil || reply.KindSlug != "public" {
		t.Fatalf("ReplyStaffTicket = (%+v, %v)", reply, err)
	}
	note, err := client.Support.AddStaffNote(ctx, f.IDs.DeskUUID, f.IDs.TicketUUID, f.Staff.AddStaffNoteRequest, "idem-staff-note")
	if err != nil || note.KindSlug != "note" {
		t.Fatalf("AddStaffNote = (%+v, %v)", note, err)
	}
	if _, err := client.Support.AssignTicket(ctx, f.IDs.DeskUUID, f.IDs.TicketUUID, f.Staff.AssignTicketRequest); err != nil {
		t.Fatalf("AssignTicket: %v", err)
	}
	if _, err := client.Support.ResolveStaffTicket(ctx, f.IDs.DeskUUID, f.IDs.TicketUUID); err != nil {
		t.Fatalf("ResolveStaffTicket: %v", err)
	}
	if _, err := client.Support.SaveDraft(ctx, f.IDs.DeskUUID, f.IDs.TicketUUID, f.Staff.SaveDraftRequest); err != nil {
		t.Fatalf("SaveDraft: %v", err)
	}
	if err := client.Support.DeleteDraft(ctx, f.IDs.DeskUUID, f.IDs.TicketUUID, "note"); err != nil {
		t.Fatalf("DeleteDraft: %v", err)
	}
	if _, err := client.Support.RetryDelivery(ctx, f.IDs.DeskUUID, f.IDs.DeliveryUUID); err != nil {
		t.Fatalf("RetryDelivery: %v", err)
	}
	exp, err := client.Support.CreateExport(ctx, f.IDs.DeskUUID)
	if err != nil || exp.ExportUUID != f.IDs.ExportUUID || exp.Manifest == nil || exp.Manifest.Counts.Tickets != 1 {
		t.Fatalf("CreateExport = (%+v, %v)", exp, err)
	}
	exp2, err := client.Support.GetExport(ctx, f.IDs.DeskUUID, f.IDs.ExportUUID)
	if err != nil || exp2.Status != "ready" {
		t.Fatalf("GetExport = (%+v, %v)", exp2, err)
	}

	// Environment server credentials (P0d).
	creds, err := client.Admin.AuthProjects.ListEnvironmentServerCredentials(ctx, f.IDs.EnvironmentUUID, AuthProjectRequestOptions{})
	if err != nil || len(creds.Credentials) != 1 || creds.Credentials[0].EnvironmentID != f.IDs.EnvironmentUUID {
		t.Fatalf("ListEnvironmentServerCredentials = (%+v, %v)", creds, err)
	}
	createdCred, err := client.Admin.AuthProjects.CreateEnvironmentServerCredential(ctx, f.IDs.EnvironmentUUID, f.EnvironmentServerCredentials.CreateRequest, AuthProjectRequestOptions{})
	if err != nil || createdCred.ClientSecret != "sec-once-only" || len(createdCred.Services) != 1 {
		t.Fatalf("CreateEnvironmentServerCredential = (%+v, %v)", createdCred, err)
	}
	updatedCred, err := client.Admin.AuthProjects.UpdateEnvironmentServerCredential(ctx, f.IDs.EnvironmentUUID, f.IDs.ClientID, f.EnvironmentServerCredentials.UpdateRequest, AuthProjectRequestOptions{})
	if err != nil || len(updatedCred.Services) != 2 {
		t.Fatalf("UpdateEnvironmentServerCredential = (%+v, %v)", updatedCred, err)
	}
	if err := client.Admin.AuthProjects.DeleteEnvironmentServerCredential(ctx, f.IDs.EnvironmentUUID, f.IDs.ClientID, AuthProjectRequestOptions{}); err != nil {
		t.Fatalf("DeleteEnvironmentServerCredential: %v", err)
	}
}

func TestSupportErrorsAndSignInTokenHelper(t *testing.T) {
	f := loadSupportDeskFixture(t)
	ctx := context.Background()

	for name, tc := range f.Errors {
		t.Run("error/"+name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tc.RetryAfterSeconds > 0 {
					w.Header().Set("Retry-After", strconv.Itoa(tc.RetryAfterSeconds))
				}
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(tc.Status)
				_, _ = w.Write(tc.Body)
			}))
			defer srv.Close()

			envClient := NewSupportEnvironmentClient(srv.URL, "tok", f.IDs.EnvironmentUUID)
			defer func() { _ = envClient.Close(ctx) }()
			_, err := envClient.OpenTicket(ctx, f.OpenTicketRequest, "idem-err")
			if err == nil {
				t.Fatalf("expected error for %s", name)
			}
			var sErr *SupportError
			if !errors.As(err, &sErr) {
				t.Fatalf("expected *SupportError, got %T (%v)", err, err)
			}
			if sErr.Code != tc.ExpectedCode {
				t.Errorf("Code = %q, want %q", sErr.Code, tc.ExpectedCode)
			}
			if sErr.Unavailable() != tc.ExpectedUnavailable {
				t.Errorf("Unavailable() = %v, want %v", sErr.Unavailable(), tc.ExpectedUnavailable)
			}
			if IsSupportUnavailable(err) != tc.ExpectedUnavailable {
				t.Errorf("IsSupportUnavailable() = %v, want %v", IsSupportUnavailable(err), tc.ExpectedUnavailable)
			}
			if tc.RetryAfterSeconds > 0 && sErr.RetryAfterSeconds != tc.RetryAfterSeconds {
				t.Errorf("RetryAfterSeconds = %d, want %d", sErr.RetryAfterSeconds, tc.RetryAfterSeconds)
			}
			if tc.ExpectedCode == SupportCodeTicketChanged && (sErr.CurrentLastSequence != 3 || len(sErr.NewerMessages) != 1) {
				t.Errorf("ticket_changed payload not decoded: seq=%d msgs=%d", sErr.CurrentLastSequence, len(sErr.NewerMessages))
			}
		})
	}

	// Sign-in token helper tests (S4 proof).
	valid, err := SupportActorFromSignInToken("Bearer "+f.SignInTokens.ValidMatching.Token, f.SignInTokens.ValidMatching.ExpectedEnvironmentUUID)
	if err != nil {
		t.Fatalf("validMatching failed: %v", err)
	}
	if valid.Account != f.SignInTokens.ValidMatching.ExpectedAccount || valid.User != f.SignInTokens.ValidMatching.ExpectedUser {
		t.Fatalf("validMatching actor = %+v", valid)
	}

	alt, err := SupportActorFromSignInToken(f.SignInTokens.ValidAlternateClaims.Token, f.SignInTokens.ValidAlternateClaims.ExpectedEnvironmentUUID)
	if err != nil {
		t.Fatalf("validAlternateClaims failed: %v", err)
	}
	if alt.Account != f.SignInTokens.ValidAlternateClaims.ExpectedAccount || alt.User != f.SignInTokens.ValidAlternateClaims.ExpectedUser {
		t.Fatalf("validAlternateClaims actor = %+v", alt)
	}

	if _, err := SupportActorFromSignInToken(f.SignInTokens.MismatchedEnvironment.Token, f.SignInTokens.MismatchedEnvironment.ExpectedEnvironmentUUID); err == nil {
		t.Fatalf("expected error for mismatched environment token")
	}
	if _, err := SupportActorFromSignInToken(f.SignInTokens.MissingEnvironment.Token, f.SignInTokens.MissingEnvironment.ExpectedEnvironmentUUID); err == nil {
		t.Fatalf("expected error for missing environment claim")
	}
	if _, err := SupportActorFromSignInToken(f.SignInTokens.MissingAccount.Token, f.SignInTokens.MissingAccount.ExpectedEnvironmentUUID); err == nil {
		t.Fatalf("expected error for missing account claim")
	}
	if _, err := SupportActorFromSignInToken("not-a-jwt", f.IDs.EnvironmentUUID); err == nil {
		t.Fatalf("expected error for malformed jwt")
	}
}

func TestSupportDeskAdditionalRoutesAndPublicAttachments(t *testing.T) {
	const deskUUID = "desk-1"
	const envUUID = "env-1"
	const mailboxUUID = "mb-1"
	const sourceUUID = "src-1"
	const ticketUUID = "tkt-1"
	const linkUUID = "lnk-1"
	const attachmentUUID = "att-1"
	const requesterUUID = "req-1"
	const accountUUID = "acc-1"
	const exportUUID = "exp-1"

	deskBase := "/api/v1/support/desks/" + deskUUID
	staffBase := deskBase + "/staff"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/support/queue":
			if r.URL.Query().Get("errorUuid") != "err-42" {
				t.Errorf("errorUuid query = %q, want err-42", r.URL.Query().Get("errorUuid"))
			}
			_, _ = io.WriteString(w, `{"items":[],"totalCount":0}`)
		case r.Method == http.MethodGet && r.URL.Path == deskBase+"/environments":
			_, _ = io.WriteString(w, `{"items":[{"deskUuid":"desk-1","environmentUuid":"env-1","appName":"Meridian","createdAt":"2026-12-21T00:00:00Z","updatedAt":"2026-12-21T00:00:00Z"}]}`)
		case r.Method == http.MethodPut && r.URL.Path == deskBase+"/environments/"+envUUID:
			_, _ = io.WriteString(w, `{"deskUuid":"desk-1","environmentUuid":"env-1","appName":"Meridian","createdAt":"2026-12-21T00:00:00Z","updatedAt":"2026-12-21T00:00:00Z"}`)
		case r.Method == http.MethodDelete && r.URL.Path == deskBase+"/environments/"+envUUID:
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == deskBase+"/mailboxes/"+mailboxUUID+"/sources":
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"sourceUuid":"src-1","mailboxUuid":"mb-1","sourceSlug":"email","state":"pending","intakeAddress":"in@support.test","testVerified":false,"createdAt":"2026-12-21T00:00:00Z"}`)
		case r.Method == http.MethodDelete && r.URL.Path == deskBase+"/sources/"+sourceUUID:
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == deskBase+"/sources/"+sourceUUID+"/test":
			w.WriteHeader(http.StatusAccepted)
			_, _ = io.WriteString(w, `{"sourceUuid":"src-1","sentTo":"ops@example.test","messageId":"msg-1","sentAt":"2026-12-21T00:00:00Z"}`)
		case r.Method == http.MethodPost && r.URL.Path == deskBase+"/sources/"+sourceUUID+"/open-held":
			_, _ = io.WriteString(w, `{"openedCount":1,"tickets":[{"ticketUuid":"tkt-1","deskUuid":"desk-1","number":1,"mailboxUuid":"mb-1","sourceSlug":"email","statusSlug":"open","isInternal":false,"subject":"Held","openedAt":"2026-12-21T00:00:00Z","lastMessageAt":"2026-12-21T00:00:00Z","lastSequence":1}],"failedCount":2,"failures":[{"inboundUuid":"in-1","code":"rate_limited","message":"Too many emails"},{"inboundUuid":"in-2","message":"Try again"}]}`)
		case r.Method == http.MethodPost && r.URL.Path == staffBase+"/tickets/"+ticketUUID+"/links":
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"linkUuid":"lnk-1","kind":"error_issue","id":"err-42","appEnvironmentUuid":"env-1","consolePath":"/errors/err-42","staffOnly":true}`)
		case r.Method == http.MethodDelete && r.URL.Path == staffBase+"/tickets/"+ticketUUID+"/links/"+linkUUID:
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPut && r.URL.Path == staffBase+"/tickets/"+ticketUUID+"/mailbox":
			_, _ = io.WriteString(w, `{"ticketUuid":"tkt-1","deskUuid":"desk-1","number":1,"mailboxUuid":"mb-2","sourceSlug":"email","statusSlug":"open","isInternal":false,"subject":"Moved","openedAt":"2026-12-21T00:00:00Z","lastMessageAt":"2026-12-21T00:00:00Z","lastSequence":1}`)
		case r.Method == http.MethodPut && r.URL.Path == staffBase+"/tickets/"+ticketUUID+"/account":
			_, _ = io.WriteString(w, `{"ticketUuid":"tkt-1","deskUuid":"desk-1","number":1,"mailboxUuid":"mb-2","sourceSlug":"email","statusSlug":"open","isInternal":false,"accountId":"acct-ext","accountName":"Acme","environmentUuid":"env-1","subject":"Linked","openedAt":"2026-12-21T00:00:00Z","lastMessageAt":"2026-12-21T00:00:00Z","lastSequence":1}`)
		case r.Method == http.MethodPost && r.URL.Path == staffBase+"/attachments":
			mr, err := r.MultipartReader()
			if err != nil {
				t.Fatalf("expected multipart body: %v", err)
			}
			part, err := mr.NextPart()
			if err != nil || part.FormName() != "file" || part.FileName() != "note.txt" {
				t.Fatalf("unexpected multipart part: %v", err)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"attachmentUuid":"att-1","filename":"note.txt","contentType":"text/plain","sizeBytes":5,"createdAt":"2026-12-21T00:00:00Z"}`)
		case r.Method == http.MethodPost && r.URL.Path == staffBase+"/attachments/"+attachmentUUID+"/link":
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"url":"https://support.test/api/v1/support/downloads/tok-99","expiresAt":"2026-12-21T01:00:00Z","attachmentUuid":"att-1","filename":"note.txt","contentType":"text/plain","sizeBytes":5,"disposition":"attachment"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/support/downloads/tok-99":
			w.Header().Set("Content-Type", "text/plain")
			w.Header().Set("Content-Disposition", `attachment; filename="note.txt"`)
			_, _ = io.WriteString(w, "hello")
		case r.Method == http.MethodGet && r.URL.Path == staffBase+"/requesters":
			if r.URL.Query().Get("email") != "ada@example.test" {
				t.Errorf("email query = %q, want ada@example.test", r.URL.Query().Get("email"))
			}
			_, _ = io.WriteString(w, `{"items":[{"requester":{"requesterUuid":"req-1","name":"Ada","email":"ada@example.test","createdAt":"2026-12-21T00:00:00Z"},"ticketCount":3}]}`)
		case r.Method == http.MethodPost && r.URL.Path == staffBase+"/requesters/"+requesterUUID+"/anonymise":
			_, _ = io.WriteString(w, `{"requesterUuid":"req-1","name":"Deleted user","createdAt":"2026-12-21T00:00:00Z"}`)
		case r.Method == http.MethodDelete && r.URL.Path == staffBase+"/accounts/"+accountUUID:
			_, _ = io.WriteString(w, `{"deskUuid":"desk-1","accountUuid":"acc-1","erasedTickets":2,"deletedFiles":1,"deletedInboundMessages":0,"invalidatedExports":0}`)
		case r.Method == http.MethodGet && r.URL.Path == deskBase+"/exports/"+exportUUID:
			if r.URL.Query().Get("download") != "true" {
				t.Errorf("download query = %q, want true", r.URL.Query().Get("download"))
			}
			w.Header().Set("Content-Type", "application/zip")
			_, _ = io.WriteString(w, "PKzip")
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/support/environments/"+envUUID+"/tickets/"+ticketUUID+"/messages":
			_, _ = io.WriteString(w, `{"items":[{"messageUuid":"msg-1","ticketUuid":"tkt-1","sequence":1,"authorKind":"requester","authorName":"Ada","sourceSlug":"app","text":"See attached","attachments":[{"attachmentUuid":"att-1","filename":"note.txt","contentType":"text/plain","sizeBytes":5,"createdAt":"2026-12-21T00:00:00Z"}],"createdAt":"2026-12-21T00:00:00Z"}]}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.RequestURI())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewClient(&ClientConfig{BaseURL: srv.URL, APIKey: "staff-token"})
	ctx := context.Background()

	if _, err := client.Support.ListQueue(ctx, ListSupportQueueOptions{ErrorUUID: "err-42"}); err != nil {
		t.Fatalf("ListQueue(errorUuid): %v", err)
	}
	envs, err := client.Support.ListDeskEnvironments(ctx, deskUUID)
	if err != nil || len(envs.Items) != 1 || envs.Items[0].AppName != "Meridian" {
		t.Fatalf("ListDeskEnvironments = (%+v, %v)", envs, err)
	}
	if _, err := client.Support.ConnectDeskEnvironment(ctx, deskUUID, envUUID, ConnectSupportDeskEnvironmentRequest{AppName: "Meridian"}); err != nil {
		t.Fatalf("ConnectDeskEnvironment: %v", err)
	}
	if err := client.Support.DisconnectDeskEnvironment(ctx, deskUUID, envUUID); err != nil {
		t.Fatalf("DisconnectDeskEnvironment: %v", err)
	}
	src, err := client.Support.AddMailboxSource(ctx, deskUUID, mailboxUUID, AddSupportMailboxSourceRequest{SourceSlug: "email"})
	if err != nil || src.SourceUUID != sourceUUID || src.IntakeAddress != "in@support.test" {
		t.Fatalf("AddMailboxSource = (%+v, %v)", src, err)
	}
	if _, err := client.Support.TestMailboxSource(ctx, deskUUID, sourceUUID, SendSupportSourceTestRequest{ForwardEmail: "ops@example.test"}); err != nil {
		t.Fatalf("TestMailboxSource: %v", err)
	}
	held, err := client.Support.OpenHeldMailboxMail(ctx, deskUUID, sourceUUID)
	if err != nil || held.OpenedCount != 1 || len(held.Tickets) != 1 {
		t.Fatalf("OpenHeldMailboxMail = (%+v, %v)", held, err)
	}
	wantFailures := []SupportHeldMailFailure{
		{InboundUUID: "in-1", Code: "rate_limited", Message: "Too many emails"},
		{InboundUUID: "in-2", Message: "Try again"},
	}
	if held.FailedCount != 2 || !slices.Equal(held.Failures, wantFailures) {
		t.Fatalf("held mail failures = %d %+v", held.FailedCount, held.Failures)
	}
	if err := client.Support.DeleteMailboxSource(ctx, deskUUID, sourceUUID); err != nil {
		t.Fatalf("DeleteMailboxSource: %v", err)
	}
	lnk, err := client.Support.AddTicketLink(ctx, deskUUID, ticketUUID, CreateSupportTicketLinkRequest{Kind: "error_issue", TargetUUID: "err-42"})
	if err != nil || lnk.LinkUUID != linkUUID || lnk.ConsolePath != "/errors/err-42" || lnk.AppEnvironmentUUID != envUUID {
		t.Fatalf("AddTicketLink = (%+v, %v)", lnk, err)
	}
	if err := client.Support.DeleteTicketLink(ctx, deskUUID, ticketUUID, linkUUID); err != nil {
		t.Fatalf("DeleteTicketLink: %v", err)
	}
	moved, err := client.Support.MoveTicketMailbox(ctx, deskUUID, ticketUUID, MoveSupportTicketMailboxRequest{MailboxUUID: "mb-2"})
	if err != nil || moved.MailboxUUID != "mb-2" {
		t.Fatalf("MoveTicketMailbox = (%+v, %v)", moved, err)
	}
	linked, err := client.Support.LinkTicketAccount(ctx, deskUUID, ticketUUID, LinkSupportTicketAccountRequest{EnvironmentUUID: envUUID, AccountID: "acct-ext", AccountName: "Acme"})
	if err != nil || linked.AccountID != "acct-ext" || linked.AccountName != "Acme" {
		t.Fatalf("LinkTicketAccount = (%+v, %v)", linked, err)
	}
	att, err := client.Support.UploadStaffAttachment(ctx, deskUUID, "note.txt", []byte("hello"))
	if err != nil || att.AttachmentUUID != attachmentUUID {
		t.Fatalf("UploadStaffAttachment = (%+v, %v)", att, err)
	}
	dlLink, err := client.Support.CreateStaffAttachmentLink(ctx, deskUUID, attachmentUUID, CreateSupportDownloadLinkInput{Disposition: "attachment"})
	if err != nil || dlLink.AttachmentUUID != attachmentUUID {
		t.Fatalf("CreateStaffAttachmentLink = (%+v, %v)", dlLink, err)
	}
	dl, err := client.Support.DownloadAttachment(ctx, "tok-99")
	if err != nil || dl.ContentType != "text/plain" || string(dl.Data) != "hello" {
		t.Fatalf("DownloadAttachment = (%+v, %v)", dl, err)
	}
	reqs, err := client.Support.SearchRequesters(ctx, deskUUID, "ada@example.test")
	if err != nil || len(reqs.Items) != 1 || reqs.Items[0].TicketCount != 3 {
		t.Fatalf("SearchRequesters = (%+v, %v)", reqs, err)
	}
	anon, err := client.Support.AnonymiseStaffRequester(ctx, deskUUID, requesterUUID)
	if err != nil || anon.Name != "Deleted user" {
		t.Fatalf("AnonymiseStaffRequester = (%+v, %v)", anon, err)
	}
	erased, err := client.Support.EraseStaffAccount(ctx, deskUUID, accountUUID)
	if err != nil || erased.ErasedTickets != 2 {
		t.Fatalf("EraseStaffAccount = (%+v, %v)", erased, err)
	}
	var archive bytes.Buffer
	download, err := client.Support.DownloadExport(ctx, deskUUID, exportUUID, &archive)
	if err != nil || archive.String() != "PKzip" || download.ByteSize != 5 || download.ContentType != "application/zip" {
		t.Fatalf("DownloadExport = (%+v, %q, %v)", download, archive.String(), err)
	}
	msgs, err := client.Support.Environment(envUUID).ListMessages(ctx, ticketUUID, "acct-ext", "")
	if err != nil || len(msgs.Items) != 1 || len(msgs.Items[0].Attachments) != 1 || msgs.Items[0].Attachments[0].AttachmentUUID != attachmentUUID {
		t.Fatalf("ListMessages attachments = (%+v, %v)", msgs, err)
	}
}
