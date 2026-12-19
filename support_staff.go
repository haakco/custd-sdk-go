package custd

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// SupportDesk represents one company-owned support desk.
type SupportDesk struct {
	DeskUUID        string    `json:"deskUuid"`
	Name            string    `json:"name"`
	Enabled         bool      `json:"enabled"`
	RetentionDays   int       `json:"retentionDays"`
	AutoResolveDays int       `json:"autoResolveDays"`
	AutoCloseDays   int       `json:"autoCloseDays"`
	ReminderHours   *int      `json:"reminderHours"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// ListSupportDesksResponse lists all support desks belonging to the caller's company.
type ListSupportDesksResponse struct {
	Items []SupportDesk `json:"items"`
}

// CreateSupportDeskRequest creates a new support desk and its default mailbox.
type CreateSupportDeskRequest struct {
	Name               string `json:"name"`
	Enabled            *bool  `json:"enabled,omitempty"`
	RetentionDays      *int   `json:"retentionDays,omitempty"`
	AutoResolveDays    *int   `json:"autoResolveDays,omitempty"`
	AutoCloseDays      *int   `json:"autoCloseDays,omitempty"`
	ReminderHours      *int   `json:"reminderHours,omitempty"`
	DefaultMailboxName string `json:"defaultMailboxName,omitempty"`
	DefaultSenderName  string `json:"defaultSenderName,omitempty"`
}

// SupportMailboxSource represents an intake channel attached to a mailbox.
type SupportMailboxSource struct {
	SourceUUID         string     `json:"sourceUuid"`
	MailboxUUID        string     `json:"mailboxUuid"`
	SourceSlug         string     `json:"sourceSlug"`
	State              string     `json:"state"`
	IntakeAddress      string     `json:"intakeAddress,omitempty"`
	LastItemReceivedAt *time.Time `json:"lastItemReceivedAt,omitempty"`
	LastError          string     `json:"lastError,omitempty"`
	TestVerified       bool       `json:"testVerified,omitempty"`
	CreatedAt          time.Time  `json:"createdAt"`
	UpdatedAt          time.Time  `json:"updatedAt"`
}

// SupportMailbox represents one named queue inside a support desk.
type SupportMailbox struct {
	MailboxUUID     string                 `json:"mailboxUuid"`
	DeskUUID        string                 `json:"deskUuid"`
	Name            string                 `json:"name"`
	SenderName      string                 `json:"senderName"`
	ReplyDomain     *string                `json:"replyDomain,omitempty"`
	StaffNoticeMode string                 `json:"staffNoticeMode"`
	IsDefault       bool                   `json:"isDefault"`
	Sources         []SupportMailboxSource `json:"sources,omitempty"`
	CreatedAt       time.Time              `json:"createdAt"`
	UpdatedAt       time.Time              `json:"updatedAt"`
}

// CreateSupportDeskResponse returns a newly created desk and its default mailbox.
type CreateSupportDeskResponse struct {
	Desk           SupportDesk    `json:"desk"`
	DefaultMailbox SupportMailbox `json:"defaultMailbox"`
}

// SupportEnvironmentNoticeStaff configures per-app notice staff UUIDs for a connected environment.
type SupportEnvironmentNoticeStaff struct {
	EnvironmentUUID string   `json:"environmentUuid"`
	StaffUserUUIDs  []string `json:"staffUserUuids"`
}

// SupportDeskSettings returns a desk's configuration and per-app notice staff overrides.
type SupportDeskSettings struct {
	Desk                   SupportDesk                     `json:"desk"`
	EnvironmentNoticeStaff []SupportEnvironmentNoticeStaff `json:"environmentNoticeStaff"`
}

// UpdateSupportDeskSettingsInput updates desk settings and optional per-app notice staff lists.
type UpdateSupportDeskSettingsInput struct {
	Name                   *string                         `json:"name,omitempty"`
	Enabled                *bool                           `json:"enabled,omitempty"`
	RetentionDays          *int                            `json:"retentionDays,omitempty"`
	AutoResolveDays        *int                            `json:"autoResolveDays,omitempty"`
	AutoCloseDays          *int                            `json:"autoCloseDays,omitempty"`
	ClearReminderHours     bool                            `json:"clearReminderHours,omitempty"`
	ReminderHours          *int                            `json:"reminderHours,omitempty"`
	EnvironmentNoticeStaff []SupportEnvironmentNoticeStaff `json:"environmentNoticeStaff,omitempty"`
}

// SupportDeskStatus summarizes delivery health and recent inbound activity for a desk.
type SupportDeskStatus struct {
	OldestWaitingEmailAt *time.Time `json:"oldestWaitingEmailAt,omitempty"`
	FailedDeliveryCount  int        `json:"failedDeliveryCount"`
	LastInboundReplyAt   *time.Time `json:"lastInboundReplyAt,omitempty"`
}

// ListSupportMailboxesResponse lists all live mailboxes on a desk.
type ListSupportMailboxesResponse struct {
	Items []SupportMailbox `json:"items"`
}

// CreateSupportMailboxRequest creates a new mailbox inside a desk.
type CreateSupportMailboxRequest struct {
	Name            string  `json:"name"`
	SenderName      string  `json:"senderName,omitempty"`
	ReplyDomain     *string `json:"replyDomain,omitempty"`
	StaffNoticeMode string  `json:"staffNoticeMode,omitempty"`
}

// UpdateSupportMailboxRequest patches mutable settings on an existing mailbox.
type UpdateSupportMailboxRequest struct {
	Name             *string `json:"name,omitempty"`
	SenderName       *string `json:"senderName,omitempty"`
	ClearReplyDomain bool    `json:"clearReplyDomain,omitempty"`
	ReplyDomain      *string `json:"replyDomain,omitempty"`
	StaffNoticeMode  *string `json:"staffNoticeMode,omitempty"`
}

// ListSupportQueueOptions filters the company-wide staff Inbox queue.
type ListSupportQueueOptions struct {
	View            string
	Status          string
	DeskUUID        string
	EnvironmentUUID string
	MailboxUUID     string
	Source          string
	Query           string
	Limit           int
	Cursor          string
}

// SupportStaffTicket is the full staff representation of a ticket.
type SupportStaffTicket struct {
	TicketUUID        string     `json:"ticketUuid"`
	DeskUUID          string     `json:"deskUuid"`
	Number            int64      `json:"number"`
	MailboxUUID       string     `json:"mailboxUuid"`
	SourceSlug        string     `json:"sourceSlug"`
	EnvironmentUUID   string     `json:"environmentUuid,omitempty"`
	AppName           string     `json:"appName,omitempty"`
	StatusSlug        string     `json:"statusSlug"`
	IsInternal        bool       `json:"isInternal"`
	SenderUnverified  bool       `json:"senderUnverified,omitempty"`
	AccountUUID       string     `json:"accountUuid,omitempty"`
	AccountID         string     `json:"accountId,omitempty"`
	AccountName       string     `json:"accountName,omitempty"`
	RequesterUUID     string     `json:"requesterUuid,omitempty"`
	RequesterName     string     `json:"requesterName,omitempty"`
	RequesterEmail    string     `json:"requesterEmail,omitempty"`
	AssigneeUserUUID  string     `json:"assigneeUserUuid,omitempty"`
	AssigneeName      string     `json:"assigneeName,omitempty"`
	OpenedAt          time.Time  `json:"openedAt"`
	FirstStaffReplyAt *time.Time `json:"firstStaffReplyAt,omitempty"`
	LastMessageAt     time.Time  `json:"lastMessageAt"`
	ResolvedAt        *time.Time `json:"resolvedAt,omitempty"`
	ClosedAt          *time.Time `json:"closedAt,omitempty"`
	WaitingSince      *time.Time `json:"waitingSince,omitempty"`
	RemindedAt        *time.Time `json:"remindedAt,omitempty"`
	LastSequence      int        `json:"lastSequence"`
	Subject           string     `json:"subject"`
}

// SupportStaffQueueItem is one row in the company-wide staff Inbox queue.
type SupportStaffQueueItem struct {
	Ticket      SupportStaffTicket `json:"ticket"`
	DeskName    string             `json:"deskName"`
	MailboxName string             `json:"mailboxName"`
	UnreadCount int                `json:"unreadCount"`
}

// ListSupportQueueResponse is a cursor-paginated company-wide staff Inbox list.
type ListSupportQueueResponse struct {
	Items      []SupportStaffQueueItem `json:"items"`
	TotalCount int                     `json:"totalCount"`
	NextCursor string                  `json:"nextCursor,omitempty"`
}

// OpenSupportStaffTicketRequest opens a customer ticket on behalf of staff or an internal ticket.
type OpenSupportStaffTicketRequest struct {
	IsInternal      bool                `json:"isInternal,omitempty"`
	EnvironmentUUID string              `json:"environmentUuid,omitempty"`
	MailboxUUID     string              `json:"mailboxUuid,omitempty"`
	Account         *SupportAccount     `json:"account,omitempty"`
	User            *SupportActorUser   `json:"user,omitempty"`
	Subject         string              `json:"subject"`
	Text            string              `json:"text"`
	Links           []SupportTicketLink `json:"links,omitempty"`
	AttachmentUUIDs []string            `json:"attachmentUuids,omitempty"`
}

// SupportStaffMessage represents one public reply or private internal note returned to staff.
type SupportStaffMessage struct {
	MessageUUID      string    `json:"messageUuid"`
	TicketUUID       string    `json:"ticketUuid"`
	Sequence         int       `json:"sequence"`
	KindSlug         string    `json:"kindSlug"`
	AuthorKind       string    `json:"authorKind"`
	AuthorName       string    `json:"authorName"`
	SourceSlug       string    `json:"sourceSlug"`
	Text             string    `json:"text"`
	AssistantDrafted bool      `json:"assistantDrafted,omitempty"`
	CreatedAt        time.Time `json:"createdAt"`
}

// SupportStaffTicketEvent represents one immutable history ledger event on a ticket.
type SupportStaffTicketEvent struct {
	EventUUID string         `json:"eventUuid"`
	EventType string         `json:"eventType"`
	ActorKind string         `json:"actorKind"`
	ActorID   string         `json:"actorId"`
	ActorName string         `json:"actorName"`
	Details   map[string]any `json:"details,omitempty"`
	CreatedAt time.Time      `json:"createdAt"`
}

// SupportStaffDraft represents a saved reply or internal note draft for the calling staff member.
type SupportStaffDraft struct {
	DraftUUID string    `json:"draftUuid"`
	KindSlug  string    `json:"kindSlug"`
	Text      string    `json:"text"`
	WrittenBy string    `json:"writtenBy"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// SupportActiveWriter indicates another staff member actively drafting on the same ticket.
type SupportActiveWriter struct {
	StaffUserUUID string    `json:"staffUserUuid"`
	KindSlug      string    `json:"kindSlug"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// SupportDelivery represents one outbound email delivery status row for a ticket message.
type SupportDelivery struct {
	DeliveryUUID   string     `json:"deliveryUuid"`
	TicketUUID     string     `json:"ticketUuid"`
	MessageUUID    string     `json:"messageUuid"`
	RecipientEmail string     `json:"recipientEmail"`
	StateSlug      string     `json:"stateSlug"`
	Reason         string     `json:"reason,omitempty"`
	SentAt         *time.Time `json:"sentAt,omitempty"`
	FailedAt       *time.Time `json:"failedAt,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
}

// SupportStaffTicketDetail returns the full staff view of a ticket.
type SupportStaffTicketDetail struct {
	Ticket        SupportStaffTicket        `json:"ticket"`
	Participants  []SupportRequester        `json:"participants"`
	Messages      []SupportStaffMessage     `json:"messages"`
	Events        []SupportStaffTicketEvent `json:"events"`
	Links         []SupportTicketLink       `json:"links"`
	Drafts        []SupportStaffDraft       `json:"drafts"`
	ActiveWriters []SupportActiveWriter     `json:"activeWriters"`
	Deliveries    []SupportDelivery         `json:"deliveries"`
	Attachments   []SupportAttachment       `json:"attachments"`
	UnreadCount   int                       `json:"unreadCount"`
}

// ReplySupportStaffTicketRequest posts a public staff or autonomous-assistant reply to a ticket.
type ReplySupportStaffTicketRequest struct {
	Text                 string   `json:"text"`
	AttachmentUUIDs      []string `json:"attachmentUuids,omitempty"`
	AssistantDrafted     bool     `json:"assistantDrafted,omitempty"`
	ExpectedLastSequence *int     `json:"expectedLastSequence,omitempty"`
}

// AddSupportStaffNoteRequest posts a private staff-only internal note on a ticket.
type AddSupportStaffNoteRequest struct {
	Text            string   `json:"text"`
	AttachmentUUIDs []string `json:"attachmentUuids,omitempty"`
}

// AssignSupportTicketRequest assigns a ticket to a staff user or clears assignment when nil.
type AssignSupportTicketRequest struct {
	AssigneeUserUUID *string `json:"assigneeUserUuid"`
	AssigneeName     string  `json:"assigneeName,omitempty"`
}

// SaveSupportDraftRequest saves or updates the caller's draft reply or internal note on a ticket.
type SaveSupportDraftRequest struct {
	KindSlug  string `json:"kindSlug"`
	Text      string `json:"text"`
	WrittenBy string `json:"writtenBy,omitempty"`
}

// SupportExportCounts records item counts written into a support export archive.
type SupportExportCounts struct {
	Tickets    int `json:"tickets"`
	Messages   int `json:"messages"`
	Events     int `json:"events"`
	Requesters int `json:"requesters"`
	Accounts   int `json:"accounts"`
	Files      int `json:"files"`
}

// SupportExportManifest describes the contents and checksums of a support export zip archive.
type SupportExportManifest struct {
	FormatVersion string              `json:"formatVersion"`
	ExportedAt    time.Time           `json:"exportedAt"`
	Scope         string              `json:"scope"`
	DeskUUID      string              `json:"deskUuid"`
	AccountUUID   string              `json:"accountUuid,omitempty"`
	Counts        SupportExportCounts `json:"counts"`
	Checksums     map[string]string   `json:"checksums"`
}

// SupportExport describes a full-desk export archive and its build status.
type SupportExport struct {
	ExportUUID string                 `json:"exportUuid"`
	DeskUUID   string                 `json:"deskUuid"`
	Status     string                 `json:"status"`
	Manifest   *SupportExportManifest `json:"manifest,omitempty"`
	Error      string                 `json:"error,omitempty"`
	CreatedAt  time.Time              `json:"createdAt"`
	ExpiresAt  time.Time              `json:"expiresAt"`
}

func deskBasePath(deskUUID string) (string, error) {
	trimmed := strings.TrimSpace(deskUUID)
	if trimmed == "" {
		return "", validationErrorf("custd support: deskUuid is required")
	}
	return supportAPIBasePath + "/desks/" + url.PathEscape(trimmed), nil
}

// ListDesks lists all support desks belonging to the caller's company.
func (s *SupportClient) ListDesks(ctx context.Context) (*ListSupportDesksResponse, error) {
	return supportJSONCall[ListSupportDesksResponse](ctx, s.client, http.MethodGet, supportAPIBasePath+"/desks", nil, "")
}

// CreateDesk creates a new support desk and its default mailbox.
func (s *SupportClient) CreateDesk(
	ctx context.Context, req CreateSupportDeskRequest,
) (*CreateSupportDeskResponse, error) {
	return supportJSONCall[CreateSupportDeskResponse](ctx, s.client, http.MethodPost, supportAPIBasePath+"/desks", req, "")
}

// ListQueue lists tickets across all desks in the caller's company.
func (s *SupportClient) ListQueue(
	ctx context.Context, opts ListSupportQueueOptions,
) (*ListSupportQueueResponse, error) {
	q := url.Values{}
	if v := strings.TrimSpace(opts.View); v != "" {
		q.Set("view", v)
	}
	if v := strings.TrimSpace(opts.Status); v != "" {
		q.Set("status", v)
	}
	if v := strings.TrimSpace(opts.DeskUUID); v != "" {
		q.Set("deskUuid", v)
	}
	if v := strings.TrimSpace(opts.EnvironmentUUID); v != "" {
		q.Set("environmentUuid", v)
	}
	if v := strings.TrimSpace(opts.MailboxUUID); v != "" {
		q.Set("mailboxUuid", v)
	}
	if v := strings.TrimSpace(opts.Source); v != "" {
		q.Set("source", v)
	}
	if v := strings.TrimSpace(opts.Query); v != "" {
		q.Set("q", v)
	}
	if opts.Limit > 0 {
		q.Set("limit", strconv.Itoa(opts.Limit))
	}
	if v := strings.TrimSpace(opts.Cursor); v != "" {
		q.Set("cursor", v)
	}
	path := supportAPIBasePath + "/queue"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	return supportJSONCall[ListSupportQueueResponse](ctx, s.client, http.MethodGet, path, nil, "")
}

// GetDeskSettings returns a desk's configuration and per-app notice staff overrides.
func (s *SupportClient) GetDeskSettings(ctx context.Context, deskUUID string) (*SupportDeskSettings, error) {
	base, err := deskBasePath(deskUUID)
	if err != nil {
		return nil, err
	}
	return supportJSONCall[SupportDeskSettings](ctx, s.client, http.MethodGet, base+"/settings", nil, "")
}

// UpdateDeskSettings updates a desk's settings and optional per-app notice staff overrides.
func (s *SupportClient) UpdateDeskSettings(
	ctx context.Context, deskUUID string, req UpdateSupportDeskSettingsInput,
) (*SupportDeskSettings, error) {
	base, err := deskBasePath(deskUUID)
	if err != nil {
		return nil, err
	}
	return supportJSONCall[SupportDeskSettings](ctx, s.client, http.MethodPut, base+"/settings", req, "")
}

// GetDeskStatus returns delivery health and recent inbound reply timestamps for a desk.
func (s *SupportClient) GetDeskStatus(ctx context.Context, deskUUID string) (*SupportDeskStatus, error) {
	base, err := deskBasePath(deskUUID)
	if err != nil {
		return nil, err
	}
	return supportJSONCall[SupportDeskStatus](ctx, s.client, http.MethodGet, base+"/status", nil, "")
}

// ListMailboxes lists all live mailboxes and their intake sources on a desk.
func (s *SupportClient) ListMailboxes(ctx context.Context, deskUUID string) (*ListSupportMailboxesResponse, error) {
	base, err := deskBasePath(deskUUID)
	if err != nil {
		return nil, err
	}
	return supportJSONCall[ListSupportMailboxesResponse](ctx, s.client, http.MethodGet, base+"/mailboxes", nil, "")
}

// CreateMailbox creates a new mailbox inside a desk.
func (s *SupportClient) CreateMailbox(
	ctx context.Context, deskUUID string, req CreateSupportMailboxRequest,
) (*SupportMailbox, error) {
	base, err := deskBasePath(deskUUID)
	if err != nil {
		return nil, err
	}
	return supportJSONCall[SupportMailbox](ctx, s.client, http.MethodPost, base+"/mailboxes", req, "")
}

// UpdateMailbox updates mutable settings on an existing mailbox.
func (s *SupportClient) UpdateMailbox(
	ctx context.Context, deskUUID, mailboxUUID string, req UpdateSupportMailboxRequest,
) (*SupportMailbox, error) {
	base, err := deskBasePath(deskUUID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(mailboxUUID) == "" {
		return nil, validationErrorf("custd support: mailboxUuid is required")
	}
	path := base + "/mailboxes/" + url.PathEscape(strings.TrimSpace(mailboxUUID))
	return supportJSONCall[SupportMailbox](ctx, s.client, http.MethodPatch, path, req, "")
}

// OpenStaffTicket opens a customer ticket on behalf of staff or an internal ticket.
func (s *SupportClient) OpenStaffTicket(
	ctx context.Context, deskUUID string, req OpenSupportStaffTicketRequest, idempotencyKey string,
) (*OpenSupportTicketResponse, error) {
	base, err := deskBasePath(deskUUID)
	if err != nil {
		return nil, err
	}
	return supportJSONCall[OpenSupportTicketResponse](ctx, s.client, http.MethodPost, base+"/staff/tickets", req, idempotencyKey)
}

// GetStaffTicket fetches the full staff detail view of a ticket including notes, history, and drafts.
func (s *SupportClient) GetStaffTicket(
	ctx context.Context, deskUUID, ticketUUID string,
) (*SupportStaffTicketDetail, error) {
	base, err := deskBasePath(deskUUID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(ticketUUID) == "" {
		return nil, validationErrorf("custd support: ticketUuid is required")
	}
	path := base + "/staff/tickets/" + url.PathEscape(strings.TrimSpace(ticketUUID))
	return supportJSONCall[SupportStaffTicketDetail](ctx, s.client, http.MethodGet, path, nil, "")
}

// ReplyStaffTicket sends a public staff reply on a ticket.
func (s *SupportClient) ReplyStaffTicket(
	ctx context.Context, deskUUID, ticketUUID string, req ReplySupportStaffTicketRequest, idempotencyKey string,
) (*SupportStaffMessage, error) {
	base, err := deskBasePath(deskUUID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(ticketUUID) == "" {
		return nil, validationErrorf("custd support: ticketUuid is required")
	}
	path := base + "/staff/tickets/" + url.PathEscape(strings.TrimSpace(ticketUUID)) + "/replies"
	return supportJSONCall[SupportStaffMessage](ctx, s.client, http.MethodPost, path, req, idempotencyKey)
}

// AddStaffNote appends a private internal note to a ticket.
func (s *SupportClient) AddStaffNote(
	ctx context.Context, deskUUID, ticketUUID string, req AddSupportStaffNoteRequest, idempotencyKey string,
) (*SupportStaffMessage, error) {
	base, err := deskBasePath(deskUUID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(ticketUUID) == "" {
		return nil, validationErrorf("custd support: ticketUuid is required")
	}
	path := base + "/staff/tickets/" + url.PathEscape(strings.TrimSpace(ticketUUID)) + "/notes"
	return supportJSONCall[SupportStaffMessage](ctx, s.client, http.MethodPost, path, req, idempotencyKey)
}

// AssignTicket assigns a ticket to a staff member or clears assignment.
func (s *SupportClient) AssignTicket(
	ctx context.Context, deskUUID, ticketUUID string, req AssignSupportTicketRequest,
) (*SupportStaffTicket, error) {
	base, err := deskBasePath(deskUUID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(ticketUUID) == "" {
		return nil, validationErrorf("custd support: ticketUuid is required")
	}
	path := base + "/staff/tickets/" + url.PathEscape(strings.TrimSpace(ticketUUID)) + "/assignee"
	return supportJSONCall[SupportStaffTicket](ctx, s.client, http.MethodPut, path, req, "")
}

// ResolveStaffTicket resolves a ticket as staff.
func (s *SupportClient) ResolveStaffTicket(
	ctx context.Context, deskUUID, ticketUUID string,
) (*SupportStaffTicket, error) {
	base, err := deskBasePath(deskUUID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(ticketUUID) == "" {
		return nil, validationErrorf("custd support: ticketUuid is required")
	}
	path := base + "/staff/tickets/" + url.PathEscape(strings.TrimSpace(ticketUUID)) + "/resolve"
	return supportJSONCall[SupportStaffTicket](ctx, s.client, http.MethodPost, path, nil, "")
}

// SaveDraft saves or updates the caller's draft reply or internal note on a ticket.
func (s *SupportClient) SaveDraft(
	ctx context.Context, deskUUID, ticketUUID string, req SaveSupportDraftRequest,
) (*SupportStaffDraft, error) {
	base, err := deskBasePath(deskUUID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(ticketUUID) == "" {
		return nil, validationErrorf("custd support: ticketUuid is required")
	}
	path := base + "/staff/tickets/" + url.PathEscape(strings.TrimSpace(ticketUUID)) + "/draft"
	return supportJSONCall[SupportStaffDraft](ctx, s.client, http.MethodPut, path, req, "")
}

// DeleteDraft discards the caller's draft of the given kind ("public" or "note") on a ticket.
func (s *SupportClient) DeleteDraft(ctx context.Context, deskUUID, ticketUUID, kind string) error {
	base, err := deskBasePath(deskUUID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(ticketUUID) == "" {
		return validationErrorf("custd support: ticketUuid is required")
	}
	path := base + "/staff/tickets/" + url.PathEscape(strings.TrimSpace(ticketUUID)) + "/draft"
	if trimmed := strings.TrimSpace(kind); trimmed != "" {
		path += "?kind=" + url.QueryEscape(trimmed)
	}
	return supportNoContentCall(ctx, s.client, http.MethodDelete, path, nil)
}

// RetryDelivery retries a failed outbound email delivery on a desk.
func (s *SupportClient) RetryDelivery(
	ctx context.Context, deskUUID, deliveryUUID string,
) (*SupportDelivery, error) {
	base, err := deskBasePath(deskUUID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(deliveryUUID) == "" {
		return nil, validationErrorf("custd support: deliveryUuid is required")
	}
	path := base + "/staff/deliveries/" + url.PathEscape(strings.TrimSpace(deliveryUUID)) + "/retry"
	return supportJSONCall[SupportDelivery](ctx, s.client, http.MethodPost, path, nil, "")
}

// CreateExport creates a full-desk export archive (including notes and files).
func (s *SupportClient) CreateExport(ctx context.Context, deskUUID string) (*SupportExport, error) {
	base, err := deskBasePath(deskUUID)
	if err != nil {
		return nil, err
	}
	return supportJSONCall[SupportExport](ctx, s.client, http.MethodPost, base+"/exports", nil, "")
}

// GetExport fetches metadata and manifest status for one desk export archive.
func (s *SupportClient) GetExport(ctx context.Context, deskUUID, exportUUID string) (*SupportExport, error) {
	base, err := deskBasePath(deskUUID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(exportUUID) == "" {
		return nil, validationErrorf("custd support: exportUuid is required")
	}
	path := base + "/exports/" + url.PathEscape(strings.TrimSpace(exportUUID))
	return supportJSONCall[SupportExport](ctx, s.client, http.MethodGet, path, nil, "")
}
