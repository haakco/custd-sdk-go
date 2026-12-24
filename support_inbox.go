package custd

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// SupportTicketViewer is another member of staff who has the ticket open.
type SupportTicketViewer struct {
	StaffUserUUID string    `json:"staffUserUuid"`
	Name          string    `json:"name,omitempty"`
	SeenAt        time.Time `json:"seenAt"`
}

// SupportReplyRules is what the ticket's channel allows in a public reply.
type SupportReplyRules struct {
	// ChannelSlug is how a public reply reaches the customer: "email" or "product".
	ChannelSlug  string `json:"channelSlug"`
	MaxTextChars int    `json:"maxTextChars"`
	MaxFiles     int    `json:"maxFiles"`
	MaxFileBytes int    `json:"maxFileBytes"`
	// MaxTotalFileBytes limits all the files on one reply together.
	MaxTotalFileBytes int `json:"maxTotalFileBytes"`
	// StayAfterSend is true for chat, where the customer may answer at once.
	StayAfterSend bool `json:"stayAfterSend"`
}

// SupportStaffMember is one person a ticket can be assigned to.
type SupportStaffMember struct {
	UserUUID string `json:"userUuid"`
	Name     string `json:"name"`
	IsYou    bool   `json:"isYou"`
}

// ListSupportStaffResponse lists everyone in the company who can reply to tickets.
type ListSupportStaffResponse struct {
	Items []SupportStaffMember `json:"items"`
}

// SupportQueueSummary counts the company's open tickets for the caller.
type SupportQueueSummary struct {
	Waiting    int `json:"waiting"`
	Mine       int `json:"mine"`
	Unassigned int `json:"unassigned"`
	// Snoozed counts tickets out of sight until a time. They are in no other count.
	Snoozed int `json:"snoozed"`
	// Unread counts tickets waiting on support that are the caller's or nobody's and hold something unread.
	Unread int `json:"unread"`
}

// SupportQueueLiveGrant lets a page hear that the company's tickets changed. It carries no ticket content.
type SupportQueueLiveGrant struct {
	Channel   string    `json:"channel"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// ScheduleSupportStaffReplyRequest sends a public reply after a short time in which it can be taken back.
type ScheduleSupportStaffReplyRequest struct {
	ReplySupportStaffTicketRequest
	// Resolve finishes the ticket once the reply is sent.
	Resolve bool `json:"resolve,omitempty"`
}

// SupportScheduledReply is a reply that is waiting to be sent.
type SupportScheduledReply struct {
	ScheduledReplyUUID string    `json:"scheduledReplyUuid"`
	TicketUUID         string    `json:"ticketUuid"`
	SendAt             time.Time `json:"sendAt"`
	Text               string    `json:"text"`
	AttachmentUUIDs    []string  `json:"attachmentUuids"`
	Resolve            bool      `json:"resolve"`
}

// ListStaff lists everyone in the company a ticket can be assigned to.
func (s *SupportClient) ListStaff(ctx context.Context) (*ListSupportStaffResponse, error) {
	return supportJSONCall[ListSupportStaffResponse](ctx, s.client, http.MethodGet, supportAPIBasePath+"/staff", nil, "")
}

// GetQueueSummary counts the company's open tickets for the caller.
func (s *SupportClient) GetQueueSummary(ctx context.Context) (*SupportQueueSummary, error) {
	return supportJSONCall[SupportQueueSummary](
		ctx, s.client, http.MethodGet, supportAPIBasePath+"/queue/summary", nil, "")
}

// CreateQueueLiveGrant issues a short-lived grant to watch the company's tickets for changes.
func (s *SupportClient) CreateQueueLiveGrant(ctx context.Context) (*SupportQueueLiveGrant, error) {
	return supportJSONCall[SupportQueueLiveGrant](
		ctx, s.client, http.MethodPost, supportAPIBasePath+"/queue/live-grant", nil, "")
}

// ReopenStaffTicket opens a resolved ticket again, such as one resolved by mistake.
func (s *SupportClient) ReopenStaffTicket(
	ctx context.Context, deskUUID, ticketUUID string,
) (*SupportStaffTicket, error) {
	path, err := staffTicketPath(deskUUID, ticketUUID)
	if err != nil {
		return nil, err
	}
	return supportJSONCall[SupportStaffTicket](ctx, s.client, http.MethodPost, path+"/reopen", nil, "")
}

// ScheduleStaffReply sends a public reply after a few seconds. Until then CancelScheduledReply takes it back.
func (s *SupportClient) ScheduleStaffReply(
	ctx context.Context, deskUUID, ticketUUID string, req ScheduleSupportStaffReplyRequest, idempotencyKey string,
) (*SupportScheduledReply, error) {
	path, err := staffTicketPath(deskUUID, ticketUUID)
	if err != nil {
		return nil, err
	}
	return supportJSONCall[SupportScheduledReply](
		ctx, s.client, http.MethodPost, path+"/scheduled-replies", req, idempotencyKey)
}

// CancelScheduledReply takes back a reply that has not been sent and returns its words.
func (s *SupportClient) CancelScheduledReply(
	ctx context.Context, deskUUID, ticketUUID, scheduledReplyUUID string,
) (*SupportScheduledReply, error) {
	path, err := staffTicketPath(deskUUID, ticketUUID)
	if err != nil {
		return nil, err
	}
	scheduledReplyUUID = strings.TrimSpace(scheduledReplyUUID)
	if scheduledReplyUUID == "" {
		return nil, validationErrorf("custd support: scheduledReplyUuid is required")
	}
	return supportJSONCall[SupportScheduledReply](
		ctx, s.client, http.MethodDelete, path+"/scheduled-replies/"+url.PathEscape(scheduledReplyUUID), nil, "")
}

func staffTicketPath(deskUUID, ticketUUID string) (string, error) {
	base, err := deskBasePath(deskUUID)
	if err != nil {
		return "", err
	}
	ticketUUID = strings.TrimSpace(ticketUUID)
	if ticketUUID == "" {
		return "", validationErrorf("custd support: ticketUuid is required")
	}
	return base + "/staff/tickets/" + url.PathEscape(ticketUUID), nil
}
