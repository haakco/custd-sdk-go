package custd

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Priorities of a support ticket. An urgent one comes first among those waiting.
const (
	SupportPriorityNormal = "normal"
	SupportPriorityUrgent = "urgent"
)

// SupportTicketRef names another ticket of the same customer.
type SupportTicketRef struct {
	TicketUUID string `json:"ticketUuid"`
	Number     int64  `json:"number"`
	Subject    string `json:"subject"`
}

// SupportTag is a tag on a ticket.
type SupportTag struct {
	TagUUID string `json:"tagUuid"`
	Name    string `json:"name"`
}

// SupportDeskTag is one of a desk's tags, with the number of tickets that have it.
type SupportDeskTag struct {
	TagUUID     string `json:"tagUuid"`
	Name        string `json:"name"`
	TicketCount int64  `json:"ticketCount"`
}

// ListSupportTagsResponse lists a desk's tags.
type ListSupportTagsResponse struct {
	Tags []SupportDeskTag `json:"tags"`
}

// RenameSupportTagRequest gives a tag another name on every ticket that has it.
type RenameSupportTagRequest struct {
	Name string `json:"name"`
}

// ChangeSupportTicketTagsRequest adds and removes tags by name. A new name is created.
type ChangeSupportTicketTagsRequest struct {
	Add    []string `json:"add,omitempty"`
	Remove []string `json:"remove,omitempty"`
}

// SupportTicketTagsResponse lists the tags a ticket has after a change.
type SupportTicketTagsResponse struct {
	Tags []SupportTag `json:"tags"`
}

// SupportSavedReply is a text the team sends often.
type SupportSavedReply struct {
	SavedReplyUUID string    `json:"savedReplyUuid"`
	Title          string    `json:"title"`
	Text           string    `json:"text"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// ListSupportSavedRepliesResponse lists a desk's saved replies.
type ListSupportSavedRepliesResponse struct {
	SavedReplies []SupportSavedReply `json:"savedReplies"`
}

// SupportSavedReplyRequest is the whole of a saved reply. Fill in {name} yourself before sending its text.
type SupportSavedReplyRequest struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// SetSupportTicketPriorityRequest marks a ticket urgent or normal.
type SetSupportTicketPriorityRequest struct {
	Priority string `json:"priority"`
}

// SnoozeSupportTicketRequest takes a waiting ticket out of sight until a time in the next year.
type SnoozeSupportTicketRequest struct {
	Until time.Time `json:"until"`
}

// MergeSupportTicketRequest names the ticket to keep, which must belong to the same customer.
type MergeSupportTicketRequest struct {
	IntoTicketUUID string `json:"intoTicketUuid"`
}

// ListTags lists a desk's tags.
func (s *SupportClient) ListTags(ctx context.Context, deskUUID string) (*ListSupportTagsResponse, error) {
	path, err := deskBasePath(deskUUID)
	if err != nil {
		return nil, err
	}
	return supportJSONCall[ListSupportTagsResponse](ctx, s.client, http.MethodGet, path+"/tags", nil, "")
}

// RenameTag renames a tag on every ticket that has it.
func (s *SupportClient) RenameTag(
	ctx context.Context, deskUUID, tagUUID string, req RenameSupportTagRequest,
) (*SupportDeskTag, error) {
	path, err := deskItemPath(deskUUID, "tags", tagUUID, "tagUuid")
	if err != nil {
		return nil, err
	}
	return supportJSONCall[SupportDeskTag](ctx, s.client, http.MethodPatch, path, req, "")
}

// DeleteTag takes a tag off every ticket and removes it.
func (s *SupportClient) DeleteTag(ctx context.Context, deskUUID, tagUUID string) error {
	path, err := deskItemPath(deskUUID, "tags", tagUUID, "tagUuid")
	if err != nil {
		return err
	}
	return supportNoContentCall(ctx, s.client, http.MethodDelete, path, nil)
}

// ChangeTicketTags adds and removes tags on a ticket by name.
func (s *SupportClient) ChangeTicketTags(
	ctx context.Context, deskUUID, ticketUUID string, req ChangeSupportTicketTagsRequest,
) (*SupportTicketTagsResponse, error) {
	path, err := staffTicketPath(deskUUID, ticketUUID)
	if err != nil {
		return nil, err
	}
	return supportJSONCall[SupportTicketTagsResponse](ctx, s.client, http.MethodPost, path+"/tags", req, "")
}

// ListSavedReplies lists a desk's saved replies.
func (s *SupportClient) ListSavedReplies(
	ctx context.Context, deskUUID string,
) (*ListSupportSavedRepliesResponse, error) {
	path, err := deskBasePath(deskUUID)
	if err != nil {
		return nil, err
	}
	return supportJSONCall[ListSupportSavedRepliesResponse](
		ctx, s.client, http.MethodGet, path+"/saved-replies", nil, "")
}

// CreateSavedReply saves a text the team sends often.
func (s *SupportClient) CreateSavedReply(
	ctx context.Context, deskUUID string, req SupportSavedReplyRequest,
) (*SupportSavedReply, error) {
	path, err := deskBasePath(deskUUID)
	if err != nil {
		return nil, err
	}
	return supportJSONCall[SupportSavedReply](ctx, s.client, http.MethodPost, path+"/saved-replies", req, "")
}

// UpdateSavedReply replaces the title and text of a saved reply.
func (s *SupportClient) UpdateSavedReply(
	ctx context.Context, deskUUID, savedReplyUUID string, req SupportSavedReplyRequest,
) (*SupportSavedReply, error) {
	path, err := deskItemPath(deskUUID, "saved-replies", savedReplyUUID, "savedReplyUuid")
	if err != nil {
		return nil, err
	}
	return supportJSONCall[SupportSavedReply](ctx, s.client, http.MethodPatch, path, req, "")
}

// DeleteSavedReply removes a saved reply. Messages sent with it stay.
func (s *SupportClient) DeleteSavedReply(ctx context.Context, deskUUID, savedReplyUUID string) error {
	path, err := deskItemPath(deskUUID, "saved-replies", savedReplyUUID, "savedReplyUuid")
	if err != nil {
		return err
	}
	return supportNoContentCall(ctx, s.client, http.MethodDelete, path, nil)
}

// SetTicketPriority marks a ticket urgent or normal. The customer is not told.
func (s *SupportClient) SetTicketPriority(
	ctx context.Context, deskUUID, ticketUUID string, req SetSupportTicketPriorityRequest,
) (*SupportStaffTicket, error) {
	return s.changeTicket(ctx, http.MethodPut, deskUUID, ticketUUID, "/priority", req)
}

// SnoozeTicket takes a waiting ticket out of sight until a time, or until the customer writes.
func (s *SupportClient) SnoozeTicket(
	ctx context.Context, deskUUID, ticketUUID string, req SnoozeSupportTicketRequest,
) (*SupportStaffTicket, error) {
	return s.changeTicket(ctx, http.MethodPut, deskUUID, ticketUUID, "/snooze", req)
}

// WakeTicket brings a snoozed ticket back now.
func (s *SupportClient) WakeTicket(ctx context.Context, deskUUID, ticketUUID string) (*SupportStaffTicket, error) {
	return s.changeTicket(ctx, http.MethodDelete, deskUUID, ticketUUID, "/snooze", nil)
}

// MergeTicket resolves this ticket and sends everything that arrives for it later to the ticket that is kept.
func (s *SupportClient) MergeTicket(
	ctx context.Context, deskUUID, ticketUUID string, req MergeSupportTicketRequest,
) (*SupportStaffTicket, error) {
	return s.changeTicket(ctx, http.MethodPost, deskUUID, ticketUUID, "/merge", req)
}

// UnmergeTicket undoes a merge. Messages that already reached the kept ticket stay there.
func (s *SupportClient) UnmergeTicket(ctx context.Context, deskUUID, ticketUUID string) (*SupportStaffTicket, error) {
	return s.changeTicket(ctx, http.MethodPost, deskUUID, ticketUUID, "/unmerge", nil)
}

func (s *SupportClient) changeTicket(
	ctx context.Context, method, deskUUID, ticketUUID, action string, req any,
) (*SupportStaffTicket, error) {
	path, err := staffTicketPath(deskUUID, ticketUUID)
	if err != nil {
		return nil, err
	}
	return supportJSONCall[SupportStaffTicket](ctx, s.client, method, path+action, req, "")
}

func deskItemPath(deskUUID, collection, itemUUID, label string) (string, error) {
	base, err := deskBasePath(deskUUID)
	if err != nil {
		return "", err
	}
	itemUUID = strings.TrimSpace(itemUUID)
	if itemUUID == "" {
		return "", validationErrorf("custd support: %s is required", label)
	}
	return base + "/" + collection + "/" + url.PathEscape(itemUUID), nil
}
