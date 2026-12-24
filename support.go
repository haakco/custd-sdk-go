package custd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const supportAPIBasePath = "/api/v1/support"

// Support API problem codes returned by support-api.
const (
	SupportCodeNotEnabled           = "support_not_enabled"
	SupportCodeNotFound             = "not_found"
	SupportCodeTicketClosed         = "ticket_closed"
	SupportCodeTicketChanged        = "ticket_changed"
	SupportCodeTooManyOpenTickets   = "too_many_open_tickets"
	SupportCodeTooManyMessages      = "too_many_messages"
	SupportCodeKeyReused            = "key_reused"
	SupportCodeFileTypeRefused      = "file_type_refused"
	SupportCodeFileTooLarge         = "file_too_large"
	SupportCodeReplyAlreadySent     = "reply_already_sent"
	SupportCodeFilesTooLarge        = "files_too_large"
	SupportCodeTagNameTaken         = "tag_name_taken"
	SupportCodeTooManyTags          = "too_many_tags"
	SupportCodeSavedReplyTitleTaken = "saved_reply_title_taken"
	SupportCodeTooManySavedReplies  = "too_many_saved_replies"
	SupportCodeTicketNotWaiting     = "ticket_not_waiting"
	SupportCodeTicketMerged         = "ticket_merged"
	SupportCodeDifferentCustomer    = "different_customer"
	SupportCodeHoldsMergedTickets   = "holds_merged_tickets"
	SupportCodeUnavailable          = "unavailable"
)

// SupportError is a typed error returned by the Support Desk SDK.
// Unavailable() reports whether the support service could not be reached or answered 5xx/unavailable.
type SupportError struct {
	StatusCode          int
	Code                string
	Detail              string
	TraceID             string
	RetryAfterSeconds   int
	Problem             *Problem
	CurrentLastSequence int
	NewerMessages       []SupportStaffMessage
	Cause               error
}

// Error renders a concise diagnosable summary of the support error.
func (e *SupportError) Error() string {
	msg := e.Detail
	if msg == "" && e.Problem != nil {
		msg = e.Problem.Error()
	}
	if msg == "" {
		if e.StatusCode == 0 {
			msg = "support service unavailable"
		} else {
			msg = fmt.Sprintf("support request failed with status %d", e.StatusCode)
		}
	}
	if e.Code != "" && !strings.Contains(msg, e.Code) {
		return fmt.Sprintf("custd support: %s (code=%s, status=%d)", msg, e.Code, e.StatusCode)
	}
	return "custd support: " + msg
}

// Unwrap returns the underlying transport or request error when present.
func (e *SupportError) Unwrap() error {
	return e.Cause
}

// Unavailable reports whether support-api was unreachable or returned a 5xx / unavailable problem.
func (e *SupportError) Unavailable() bool {
	return e.StatusCode == 0 || e.StatusCode >= http.StatusInternalServerError || e.Code == SupportCodeUnavailable
}

// IsSupportUnavailable reports whether err represents a temporarily unavailable support service.
func IsSupportUnavailable(err error) bool {
	var sErr *SupportError
	if errors.As(err, &sErr) {
		return sErr.Unavailable()
	}
	var reqErr *RequestError
	if errors.As(err, &reqErr) {
		return reqErr.StatusCode == 0 || reqErr.StatusCode >= http.StatusInternalServerError
	}
	return false
}

// SupportProblemCode extracts the Support API problem code from err, or empty when absent.
func SupportProblemCode(err error) string {
	var sErr *SupportError
	if errors.As(err, &sErr) {
		return sErr.Code
	}
	var reqErr *RequestError
	if errors.As(err, &reqErr) && reqErr.Problem != nil {
		return reqErr.Problem.Code
	}
	return ""
}

// SupportClient accesses Custd Support Desk staff/admin endpoints and constructs environment-scoped clients.
type SupportClient struct {
	client *CustdClient
}

// Environment returns a client-server Support client scoped to one project environment UUID.
func (s *SupportClient) Environment(environmentUUID string) *SupportEnvironmentClient {
	return &SupportEnvironmentClient{
		client:          s.client,
		environmentUUID: strings.TrimSpace(environmentUUID),
	}
}

// SupportEnvironmentClient calls the client-server Support Desk endpoints for one project environment.
type SupportEnvironmentClient struct {
	client          *CustdClient
	environmentUUID string
}

// NewSupportEnvironmentClient creates a standalone client-server Support Desk client keyed to one
// project environment UUID and bearer token.
func NewSupportEnvironmentClient(baseURL, bearerToken, environmentUUID string) *SupportEnvironmentClient {
	c := NewClient(&ClientConfig{
		BaseURL: baseURL,
		APIKey:  bearerToken,
	})
	return c.Support.Environment(environmentUUID)
}

// Close releases background resources held by the underlying client when created via NewSupportEnvironmentClient.
func (c *SupportEnvironmentClient) Close(ctx context.Context) error {
	if c == nil || c.client == nil {
		return nil
	}
	return c.client.Close(ctx)
}

// SupportAccount identifies a client's customer account on support requests.
type SupportAccount struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

// SupportActorUser identifies an acting customer user supplied by the client's server.
type SupportActorUser struct {
	ID            string `json:"id"`
	Name          string `json:"name,omitempty"`
	Email         string `json:"email,omitempty"`
	EmailVerified bool   `json:"emailVerified,omitempty"`
}

// OpenSupportTicketRequest opens a support ticket from a client's server.
type OpenSupportTicketRequest struct {
	Account         SupportAccount      `json:"account"`
	User            SupportActorUser    `json:"user"`
	Subject         string              `json:"subject"`
	Text            string              `json:"text"`
	MailboxUUID     string              `json:"mailboxUuid,omitempty"`
	Links           []SupportTicketLink `json:"links,omitempty"`
	AttachmentUUIDs []string            `json:"attachmentUuids,omitempty"`
}

// ListSupportTicketsOptions filters client-server ticket listing for one account.
type ListSupportTicketsOptions struct {
	AccountID string
	UserID    string
	Status    string
	Limit     int
	Cursor    string
}

// SupportPublicTicketDetail returns one public ticket, its participants, and public links.
type SupportPublicTicketDetail struct {
	Ticket       SupportPublicTicketSummary `json:"ticket"`
	Participants []SupportRequester         `json:"participants"`
	Links        []SupportTicketLink        `json:"links"`
}

// ListSupportMessagesResponse lists public messages on a ticket ordered oldest first.
type ListSupportMessagesResponse struct {
	Items []SupportPublicMessage `json:"items"`
}

// AddSupportMessageRequest appends a requester message to an account-owned ticket.
type AddSupportMessageRequest struct {
	AccountID       string           `json:"accountId"`
	User            SupportActorUser `json:"user"`
	Text            string           `json:"text"`
	AttachmentUUIDs []string         `json:"attachmentUuids,omitempty"`
}

// ResolveSupportTicketRequest resolves an account-owned ticket as a named customer user.
type ResolveSupportTicketRequest struct {
	AccountID string           `json:"accountId"`
	User      SupportActorUser `json:"user"`
}

// MarkSupportTicketReadRequest updates a customer user's last-read sequence on a ticket.
type MarkSupportTicketReadRequest struct {
	AccountID        string `json:"accountId"`
	UserID           string `json:"userId"`
	LastReadSequence int    `json:"lastReadSequence"`
}

// SupportAttachment describes one uploaded support attachment.
type SupportAttachment struct {
	AttachmentUUID string    `json:"attachmentUuid"`
	TicketUUID     string    `json:"ticketUuid,omitempty"`
	MessageUUID    string    `json:"messageUuid,omitempty"`
	Filename       string    `json:"filename"`
	ContentType    string    `json:"contentType"`
	SizeBytes      int64     `json:"sizeBytes"`
	CreatedAt      time.Time `json:"createdAt"`
}

// CreateSupportDownloadLinkInput requests a short-lived signed attachment download URL.
type CreateSupportDownloadLinkInput struct {
	AccountID   string `json:"accountId,omitempty"`
	Disposition string `json:"disposition,omitempty"`
	TTLSeconds  int    `json:"ttlSeconds,omitempty"`
}

// SupportDownloadLink returns a short-lived expiring attachment download URL.
type SupportDownloadLink struct {
	URL            string    `json:"url"`
	ExpiresAt      time.Time `json:"expiresAt"`
	AttachmentUUID string    `json:"attachmentUuid"`
	Filename       string    `json:"filename"`
	ContentType    string    `json:"contentType"`
	SizeBytes      int64     `json:"sizeBytes"`
	Disposition    string    `json:"disposition"`
}

// SupportErasureSummary reports counts erased during account erasure.
type SupportErasureSummary struct {
	DeskUUID               string `json:"deskUuid"`
	EnvironmentUUID        string `json:"environmentUuid,omitempty"`
	AccountUUID            string `json:"accountUuid"`
	ErasedTickets          int    `json:"erasedTickets"`
	DeletedFiles           int    `json:"deletedFiles"`
	DeletedInboundMessages int    `json:"deletedInboundMessages"`
	InvalidatedExports     int    `json:"invalidatedExports"`
}

func (c *SupportEnvironmentClient) envPath(suffix string) (string, error) {
	if c.environmentUUID == "" {
		return "", validationErrorf("custd support: environmentUuid is required")
	}
	return supportAPIBasePath + "/environments/" + url.PathEscape(c.environmentUUID) + suffix, nil
}

// OpenTicket opens a new support ticket in this environment.
func (c *SupportEnvironmentClient) OpenTicket(
	ctx context.Context, req OpenSupportTicketRequest, idempotencyKey string,
) (*OpenSupportTicketResponse, error) {
	path, err := c.envPath("/tickets")
	if err != nil {
		return nil, err
	}
	return supportJSONCall[OpenSupportTicketResponse](ctx, c.client, http.MethodPost, path, req, idempotencyKey)
}

// ListTickets lists one account's tickets newest activity first.
func (c *SupportEnvironmentClient) ListTickets(
	ctx context.Context, opts ListSupportTicketsOptions,
) (*ListSupportTicketsResponse, error) {
	if strings.TrimSpace(opts.AccountID) == "" {
		return nil, validationErrorf("custd support: accountId is required")
	}
	path, err := c.envPath("/tickets")
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("accountId", strings.TrimSpace(opts.AccountID))
	if v := strings.TrimSpace(opts.UserID); v != "" {
		q.Set("userId", v)
	}
	if v := strings.TrimSpace(opts.Status); v != "" {
		q.Set("status", v)
	}
	if opts.Limit > 0 {
		q.Set("limit", strconv.Itoa(opts.Limit))
	}
	if v := strings.TrimSpace(opts.Cursor); v != "" {
		q.Set("cursor", v)
	}
	return supportJSONCall[ListSupportTicketsResponse](ctx, c.client, http.MethodGet, path+"?"+q.Encode(), nil, "")
}

// GetTicket fetches one account-owned ticket and its participants.
func (c *SupportEnvironmentClient) GetTicket(
	ctx context.Context, ticketUUID, accountID, userID string,
) (*SupportPublicTicketDetail, error) {
	if strings.TrimSpace(ticketUUID) == "" || strings.TrimSpace(accountID) == "" {
		return nil, validationErrorf("custd support: ticketUuid and accountId are required")
	}
	path, err := c.envPath("/tickets/" + url.PathEscape(strings.TrimSpace(ticketUUID)))
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("accountId", strings.TrimSpace(accountID))
	if v := strings.TrimSpace(userID); v != "" {
		q.Set("userId", v)
	}
	return supportJSONCall[SupportPublicTicketDetail](ctx, c.client, http.MethodGet, path+"?"+q.Encode(), nil, "")
}

// ListMessages fetches public messages on one account-owned ticket ordered oldest first.
func (c *SupportEnvironmentClient) ListMessages(
	ctx context.Context, ticketUUID, accountID, userID string,
) (*ListSupportMessagesResponse, error) {
	if strings.TrimSpace(ticketUUID) == "" || strings.TrimSpace(accountID) == "" {
		return nil, validationErrorf("custd support: ticketUuid and accountId are required")
	}
	path, err := c.envPath("/tickets/" + url.PathEscape(strings.TrimSpace(ticketUUID)) + "/messages")
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("accountId", strings.TrimSpace(accountID))
	if v := strings.TrimSpace(userID); v != "" {
		q.Set("userId", v)
	}
	return supportJSONCall[ListSupportMessagesResponse](ctx, c.client, http.MethodGet, path+"?"+q.Encode(), nil, "")
}

// AddMessage appends a customer message to an account-owned ticket.
func (c *SupportEnvironmentClient) AddMessage(
	ctx context.Context, ticketUUID string, req AddSupportMessageRequest, idempotencyKey string,
) (*SupportPublicMessage, error) {
	if strings.TrimSpace(ticketUUID) == "" {
		return nil, validationErrorf("custd support: ticketUuid is required")
	}
	path, err := c.envPath("/tickets/" + url.PathEscape(strings.TrimSpace(ticketUUID)) + "/messages")
	if err != nil {
		return nil, err
	}
	return supportJSONCall[SupportPublicMessage](ctx, c.client, http.MethodPost, path, req, idempotencyKey)
}

// ResolveTicket resolves an account-owned ticket as a named customer user.
func (c *SupportEnvironmentClient) ResolveTicket(
	ctx context.Context, ticketUUID string, req ResolveSupportTicketRequest,
) (*SupportPublicTicketSummary, error) {
	if strings.TrimSpace(ticketUUID) == "" {
		return nil, validationErrorf("custd support: ticketUuid is required")
	}
	path, err := c.envPath("/tickets/" + url.PathEscape(strings.TrimSpace(ticketUUID)) + "/resolve")
	if err != nil {
		return nil, err
	}
	return supportJSONCall[SupportPublicTicketSummary](ctx, c.client, http.MethodPost, path, req, "")
}

// MarkRead sets the customer user's last-read sequence on a ticket.
func (c *SupportEnvironmentClient) MarkRead(
	ctx context.Context, ticketUUID string, req MarkSupportTicketReadRequest,
) error {
	if strings.TrimSpace(ticketUUID) == "" {
		return validationErrorf("custd support: ticketUuid is required")
	}
	path, err := c.envPath("/tickets/" + url.PathEscape(strings.TrimSpace(ticketUUID)) + "/read")
	if err != nil {
		return err
	}
	return supportNoContentCall(ctx, c.client, http.MethodPut, path, req)
}

// SupportAttachmentDownload holds binary attachment bytes and response headers from a signed download token.
type SupportAttachmentDownload struct {
	Data               []byte
	ContentType        string
	ContentDisposition string
}

// DownloadAttachment fetches an attachment using a short-lived signed download token.
func (s *SupportClient) DownloadAttachment(
	ctx context.Context, token string,
) (*SupportAttachmentDownload, error) {
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return nil, validationErrorf("custd support: download token is required")
	}
	path := supportAPIBasePath + "/downloads/" + url.PathEscape(trimmed)
	resp, err := s.client.exchange(ctx, &bufferedRequest{
		Method:  http.MethodGet,
		URL:     strings.TrimRight(s.client.config.BaseURL, "/") + path,
		Headers: s.client.headers(false),
	})
	if err != nil {
		return nil, supportUnavailable("support request failed", err)
	}
	recordMetadata(ctx, resp.Header.Get(requestIDHeader))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, buildSupportError(resp)
	}
	return &SupportAttachmentDownload{
		Data:               resp.Body,
		ContentType:        resp.Header.Get("Content-Type"),
		ContentDisposition: resp.Header.Get("Content-Disposition"),
	}, nil
}

func buildSupportMultipartUpload(accountID, filename string, data []byte) ([]byte, string, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if trimmedAccount := strings.TrimSpace(accountID); trimmedAccount != "" {
		if err := writer.WriteField("accountId", trimmedAccount); err != nil {
			return nil, "", fmt.Errorf("custd support: encode accountId field: %w", err)
		}
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return nil, "", fmt.Errorf("custd support: encode file field: %w", err)
	}
	if _, err := part.Write(data); err != nil {
		return nil, "", fmt.Errorf("custd support: write file bytes: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, "", fmt.Errorf("custd support: close multipart body: %w", err)
	}
	return buf.Bytes(), writer.FormDataContentType(), nil
}

// UploadAttachment uploads one attachment file for an account using multipart/form-data.
func (c *SupportEnvironmentClient) UploadAttachment(
	ctx context.Context, accountID, filename string, data []byte,
) (*SupportAttachment, error) {
	if strings.TrimSpace(accountID) == "" || strings.TrimSpace(filename) == "" {
		return nil, validationErrorf("custd support: accountId and filename are required")
	}
	path, err := c.envPath("/attachments")
	if err != nil {
		return nil, err
	}
	body, contentType, err := buildSupportMultipartUpload(accountID, filename, data)
	if err != nil {
		return nil, err
	}
	headers := c.client.headers(false)
	headers["Content-Type"] = contentType
	respBody, err := supportRawExchange(ctx, c.client, http.MethodPost, path, body, headers)
	if err != nil {
		return nil, err
	}
	var out SupportAttachment
	if err := unmarshalResponse(respBody, &out); err != nil {
		return nil, fmt.Errorf("custd support: decode attachment response: %w", err)
	}
	return &out, nil
}

// CreateAttachmentLink creates a short-lived signed download URL for an uploaded attachment.
func (c *SupportEnvironmentClient) CreateAttachmentLink(
	ctx context.Context, attachmentUUID string, req CreateSupportDownloadLinkInput,
) (*SupportDownloadLink, error) {
	if strings.TrimSpace(attachmentUUID) == "" {
		return nil, validationErrorf("custd support: attachmentUuid is required")
	}
	path, err := c.envPath("/attachments/" + url.PathEscape(strings.TrimSpace(attachmentUUID)) + "/link")
	if err != nil {
		return nil, err
	}
	return supportJSONCall[SupportDownloadLink](ctx, c.client, http.MethodPost, path, req, "")
}

// ExportAccount downloads a zip archive of one account's tickets without internal notes.
func (c *SupportEnvironmentClient) ExportAccount(ctx context.Context, accountID string) ([]byte, error) {
	if strings.TrimSpace(accountID) == "" {
		return nil, validationErrorf("custd support: accountId is required")
	}
	path, err := c.envPath("/accounts/" + url.PathEscape(strings.TrimSpace(accountID)) + "/export")
	if err != nil {
		return nil, err
	}
	var archive bytes.Buffer
	if _, err := streamSupportDownload(ctx, c.client, path, &archive); err != nil {
		return nil, err
	}
	return archive.Bytes(), nil
}

// EraseAccount erases an account's tickets, files, and stored inbound mail (requires support.erase).
func (c *SupportEnvironmentClient) EraseAccount(
	ctx context.Context, accountID string,
) (*SupportErasureSummary, error) {
	if strings.TrimSpace(accountID) == "" {
		return nil, validationErrorf("custd support: accountId is required")
	}
	path, err := c.envPath("/accounts/" + url.PathEscape(strings.TrimSpace(accountID)))
	if err != nil {
		return nil, err
	}
	return supportJSONCall[SupportErasureSummary](ctx, c.client, http.MethodDelete, path, nil, "")
}

// AnonymiseRequester anonymises one customer user across the environment's tickets (requires support.erase).
func (c *SupportEnvironmentClient) AnonymiseRequester(
	ctx context.Context, requesterID string,
) (*SupportRequester, error) {
	if strings.TrimSpace(requesterID) == "" {
		return nil, validationErrorf("custd support: requesterId is required")
	}
	path, err := c.envPath("/requesters/" + url.PathEscape(strings.TrimSpace(requesterID)) + "/anonymise")
	if err != nil {
		return nil, err
	}
	return supportJSONCall[SupportRequester](ctx, c.client, http.MethodPost, path, nil, "")
}

type supportTicketChangedExtra struct {
	CurrentLastSequence int                   `json:"currentLastSequence"`
	NewerMessages       []SupportStaffMessage `json:"newerMessages"`
}

func supportJSONCall[T any](
	ctx context.Context, client *CustdClient, method, path string, payload any, idempotencyKey string,
) (*T, error) {
	body, err := encodeRequestBody(payload, "support")
	if err != nil {
		return nil, err
	}
	headers := client.headers(false)
	if trimmed := strings.TrimSpace(idempotencyKey); trimmed != "" {
		headers["Idempotency-Key"] = trimmed
	}
	respBody, err := supportRawExchange(ctx, client, method, path, body, headers)
	if err != nil {
		return nil, err
	}
	var out T
	if err := unmarshalResponse(respBody, &out); err != nil {
		return nil, fmt.Errorf("custd support: decode response: %w", err)
	}
	return &out, nil
}

func supportNoContentCall(
	ctx context.Context, client *CustdClient, method, path string, payload any,
) error {
	body, err := encodeRequestBody(payload, "support")
	if err != nil {
		return err
	}
	_, err = supportRawExchange(ctx, client, method, path, body, client.headers(false))
	return err
}

// streamSupportDownload copies a support file into w as it arrives, without the client's whole-request
// timeout, and turns a refusal into the same SupportError a buffered call returns.
func streamSupportDownload(
	ctx context.Context, client *CustdClient, path string, w io.Writer,
) (*SupportExportDownload, error) {
	headers := client.headers(false)
	headers["Accept"] = "application/zip"
	resp, err := client.sendStream(ctx, &bufferedRequest{
		Method: http.MethodGet, URL: strings.TrimRight(client.config.BaseURL, "/") + path, Headers: headers,
	})
	if err != nil {
		return nil, supportUnavailable("support request failed", err)
	}
	metadata := ResponseMetadata{RequestID: resp.Header.Get(requestIDHeader)}
	recordMetadata(ctx, metadata.RequestID)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		body, readErr := readResponseBody(resp.Body)
		if readErr != nil {
			return nil, supportUnavailable("read support refusal", readErr)
		}
		return nil, buildSupportError(&bufferedResponse{StatusCode: resp.StatusCode, Body: body, Header: resp.Header})
	}
	written, copyErr := io.Copy(w, resp.Body)
	if err := errors.Join(copyErr, resp.Body.Close()); err != nil {
		return nil, supportUnavailable("support download failed", err)
	}
	return &SupportExportDownload{
		ContentType: resp.Header.Get("Content-Type"), ByteSize: written, Metadata: metadata,
	}, nil
}

func supportUnavailable(action string, cause error) *SupportError {
	return &SupportError{
		Code: SupportCodeUnavailable, Detail: fmt.Sprintf("%s: %v", action, cause), Cause: cause,
	}
}

func supportRawExchange(
	ctx context.Context, client *CustdClient, method, path string, body []byte, headers map[string]string,
) ([]byte, error) {
	resp, err := client.exchange(ctx, &bufferedRequest{
		Method:  method,
		URL:     strings.TrimRight(client.config.BaseURL, "/") + path,
		Headers: headers,
		Body:    body,
	})
	if err != nil {
		return nil, supportUnavailable("support request failed", err)
	}
	recordMetadata(ctx, resp.Header.Get(requestIDHeader))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp.Body, nil
	}
	return nil, buildSupportError(resp)
}

func buildSupportError(resp *bufferedResponse) *SupportError {
	problem := parseProblem(resp.Body)
	sErr := &SupportError{
		StatusCode: resp.StatusCode,
		Problem:    problem,
	}
	if retryRaw := strings.TrimSpace(resp.Header.Get("Retry-After")); retryRaw != "" {
		if secs, err := strconv.Atoi(retryRaw); err == nil && secs > 0 {
			sErr.RetryAfterSeconds = secs
		}
	}
	if problem != nil {
		sErr.Code = problem.Code
		sErr.Detail = problem.Detail
		if sErr.Detail == "" {
			sErr.Detail = problem.Title
		}
		sErr.TraceID = problem.TraceID
		sErr.Cause = newProblemError(resp.StatusCode, resp.StatusCode >= http.StatusInternalServerError, problem)
	} else {
		if resp.StatusCode >= http.StatusInternalServerError {
			sErr.Code = SupportCodeUnavailable
			sErr.Cause = newRetryableError(resp.StatusCode)
		} else {
			sErr.Cause = newNonRetryableError(resp.StatusCode)
		}
	}
	if sErr.Code == SupportCodeTicketChanged && len(resp.Body) > 0 {
		var extra supportTicketChangedExtra
		if err := json.Unmarshal(resp.Body, &extra); err == nil {
			sErr.CurrentLastSequence = extra.CurrentLastSequence
			sErr.NewerMessages = extra.NewerMessages
		}
	}
	return sErr
}

// SupportTicketLink represents an external https link attached to a ticket.
type SupportTicketLink struct {
	LinkUUID           string    `json:"linkUuid,omitempty"`
	Kind               string    `json:"kind"`
	ID                 string    `json:"id"`
	Label              string    `json:"label,omitempty"`
	URL                string    `json:"url,omitempty"`
	AppEnvironmentUUID string    `json:"appEnvironmentUuid,omitempty"`
	ConsolePath        string    `json:"consolePath,omitempty"`
	StaffOnly          bool      `json:"staffOnly,omitempty"`
	CreatedAt          time.Time `json:"createdAt,omitempty"`
}

// SupportPublicMessage is one public ticket message returned to client servers.
type SupportPublicMessage struct {
	MessageUUID      string              `json:"messageUuid"`
	TicketUUID       string              `json:"ticketUuid"`
	Sequence         int                 `json:"sequence"`
	AuthorKind       string              `json:"authorKind"`
	AuthorExternalID string              `json:"authorExternalId,omitempty"`
	AuthorName       string              `json:"authorName"`
	SourceSlug       string              `json:"sourceSlug"`
	Text             string              `json:"text"`
	Attachments      []SupportAttachment `json:"attachments,omitempty"`
	CreatedAt        time.Time           `json:"createdAt"`
}
