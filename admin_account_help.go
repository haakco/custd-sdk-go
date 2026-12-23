package custd

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

const accountHelpTicketsPath = "/account/help/tickets"

// ListAccountHelpTicketsOptions filters and pages the signed-in company's help tickets.
type ListAccountHelpTicketsOptions struct {
	Status string
	Limit  int
	Cursor string
}

// AccountHelpTicketLink is one https link attached when opening a help ticket.
type AccountHelpTicketLink struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Label string `json:"label,omitempty"`
	URL   string `json:"url"`
}

// OpenAccountHelpTicketRequest opens a Custd help ticket for the signed-in company. The server
// takes the company and user from the session.
type OpenAccountHelpTicketRequest struct {
	Subject string                  `json:"subject"`
	Text    string                  `json:"text"`
	Links   []AccountHelpTicketLink `json:"links,omitempty"`
}

// ReplyAccountHelpTicketRequest adds a message to a help ticket.
type ReplyAccountHelpTicketRequest struct {
	Text string `json:"text"`
}

// MarkAccountHelpTicketReadRequest sets the signed-in user's last-read message sequence.
type MarkAccountHelpTicketReadRequest struct {
	LastReadSequence int64 `json:"lastReadSequence"`
}

// AccountHelpTicketDetail is one help ticket with its participants, links and public messages.
type AccountHelpTicketDetail struct {
	Ticket       SupportPublicTicketSummary `json:"ticket"`
	Participants []SupportRequester         `json:"participants"`
	Links        []SupportTicketLink        `json:"links"`
	Messages     []SupportPublicMessage     `json:"messages"`
}

// ListAccountHelpTickets lists the signed-in company's help tickets.
func (c *AdminClient) ListAccountHelpTickets(
	ctx context.Context, options ListAccountHelpTicketsOptions,
) (*ListSupportTicketsResponse, error) {
	path := siteQueryPath(accountHelpTicketsPath, url.Values{
		"status": {strings.TrimSpace(options.Status)},
		"limit":  {sitePositiveInt(options.Limit)},
		"cursor": {strings.TrimSpace(options.Cursor)},
	})
	var out ListSupportTicketsResponse
	err := c.requestNonAdmin(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}

// GetAccountHelpTicket reads one of the company's help tickets and its public messages.
func (c *AdminClient) GetAccountHelpTicket(ctx context.Context, ticketUUID string) (*AccountHelpTicketDetail, error) {
	path, err := accountHelpTicketPath(ticketUUID, "")
	if err != nil {
		return nil, err
	}
	var out AccountHelpTicketDetail
	err = c.requestNonAdmin(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}

// OpenAccountHelpTicket opens a help ticket for the signed-in company. An empty idempotencyKey
// sends none.
func (c *AdminClient) OpenAccountHelpTicket(
	ctx context.Context, req OpenAccountHelpTicketRequest, idempotencyKey string,
) (*OpenSupportTicketResponse, error) {
	var out OpenSupportTicketResponse
	err := c.requestNonAdminWithHeaders(
		ctx, http.MethodPost, accountHelpTicketsPath, req, &out, accountHelpHeaders(idempotencyKey),
	)
	return &out, err
}

// ReplyAccountHelpTicket adds a message to a help ticket. An empty idempotencyKey sends none.
func (c *AdminClient) ReplyAccountHelpTicket(
	ctx context.Context, ticketUUID string, req ReplyAccountHelpTicketRequest, idempotencyKey string,
) (*SupportPublicMessage, error) {
	path, err := accountHelpTicketPath(ticketUUID, "/messages")
	if err != nil {
		return nil, err
	}
	var out SupportPublicMessage
	err = c.requestNonAdminWithHeaders(ctx, http.MethodPost, path, req, &out, accountHelpHeaders(idempotencyKey))
	return &out, err
}

// ResolveAccountHelpTicket resolves a help ticket.
func (c *AdminClient) ResolveAccountHelpTicket(ctx context.Context, ticketUUID string) (*SupportPublicTicketSummary, error) {
	path, err := accountHelpTicketPath(ticketUUID, "/resolve")
	if err != nil {
		return nil, err
	}
	var out SupportPublicTicketSummary
	err = c.requestNonAdmin(ctx, http.MethodPost, path, nil, &out)
	return &out, err
}

// MarkAccountHelpTicketRead updates the signed-in user's read marker on a help ticket.
func (c *AdminClient) MarkAccountHelpTicketRead(
	ctx context.Context, ticketUUID string, req MarkAccountHelpTicketReadRequest,
) error {
	path, err := accountHelpTicketPath(ticketUUID, "/read")
	if err != nil {
		return err
	}
	return c.requestNonAdmin(ctx, http.MethodPut, path, req, nil)
}

func accountHelpTicketPath(ticketUUID, suffix string) (string, error) {
	trimmed := strings.TrimSpace(ticketUUID)
	if trimmed == "" {
		return "", validationErrorf("custd: ticketUuid is required")
	}
	return accountHelpTicketsPath + "/" + url.PathEscape(trimmed) + suffix, nil
}

func accountHelpHeaders(idempotencyKey string) map[string]string {
	key := strings.TrimSpace(idempotencyKey)
	if key == "" {
		return nil
	}
	return map[string]string{"Idempotency-Key": key}
}
