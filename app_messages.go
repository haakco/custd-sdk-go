package custd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const appMessagePath = "/api/v1/app/messages"
const maxAppMessageMediaBytes = 10 << 20
const maxAppMessageContextLimit = 100

// AppMessageClient operates on the signed-in tenant user's private archive.
type AppMessageClient struct {
	client *CustdClient
}

type AppMessageSource string

const (
	AppMessageSourceSMS      AppMessageSource = "sms"
	AppMessageSourceIMessage AppMessageSource = "imessage"
	AppMessageSourceWhatsApp AppMessageSource = "whatsapp"
)

type AppMessageSession struct {
	CompanySlug              string `json:"companySlug"`
	PrincipalID              string `json:"principalId"`
	ImportAllowed            bool   `json:"importAllowed"`
	WhatsAppSourceGeneration int64  `json:"whatsappSourceGeneration"`
}

type AppMessageInput struct {
	ExternalID   string   `json:"externalId"`
	ThreadID     *string  `json:"threadId"`
	Sender       *string  `json:"sender"`
	Participants []string `json:"participants"`
	Timestamp    string   `json:"timestamp"`
	Direction    string   `json:"direction"`
	Text         string   `json:"text"`
}

type AppMessageBatchRequest struct {
	Source           AppMessageSource  `json:"source"`
	Messages         []AppMessageInput `json:"messages"`
	SourceGeneration *int64            `json:"sourceGeneration,omitempty"`
}

type AppMessageImportResult struct {
	ExternalID  string `json:"externalId"`
	Status      string `json:"status"`
	MessageUUID string `json:"messageUuid,omitempty"`
	ErrorCode   string `json:"errorCode,omitempty"`
}

type AppMessageBatchResponse struct {
	Results []AppMessageImportResult `json:"results"`
}

// AppMessageAttachmentFilter keeps messages with at least one current attachment of the named kind.
type AppMessageAttachmentFilter string

const (
	AppMessageAttachmentAny        AppMessageAttachmentFilter = "any"
	AppMessageAttachmentImage      AppMessageAttachmentFilter = "image"
	AppMessageAttachmentPDF        AppMessageAttachmentFilter = "pdf"
	AppMessageAttachmentPhoto      AppMessageAttachmentFilter = "photo"
	AppMessageAttachmentScreenshot AppMessageAttachmentFilter = "screenshot"
	AppMessageAttachmentDocument   AppMessageAttachmentFilter = "document"
)

// AppMessageSearchRequest filters the archive. Query holds up to 512 characters: words, a quoted
// phrase or a whole number; a blank query browses.
type AppMessageSearchRequest struct {
	Query string `json:"query,omitempty"`
	// PersonUUID keeps only messages this person wrote, under any of their linked addresses.
	PersonUUID string `json:"personUuid,omitempty"`
	// ConversationUUID keeps only messages in this merged conversation, from the chats lookup.
	ConversationUUID string                     `json:"conversationUuid,omitempty"`
	Source           AppMessageSource           `json:"source,omitempty"`
	From             *time.Time                 `json:"from,omitempty"`
	To               *time.Time                 `json:"to,omitempty"`
	Limit            int                        `json:"limit,omitempty"`
	Cursor           string                     `json:"cursor,omitempty"`
	Attachment       AppMessageAttachmentFilter `json:"attachment,omitempty"`
}

// AppMessageThumbnailStatus tells a client what to show for an attachment's thumbnail.
type AppMessageThumbnailStatus string

const (
	AppMessageThumbnailPending       AppMessageThumbnailStatus = "pending"
	AppMessageThumbnailReady         AppMessageThumbnailStatus = "ready"
	AppMessageThumbnailFailed        AppMessageThumbnailStatus = "failed"
	AppMessageThumbnailNotApplicable AppMessageThumbnailStatus = "not_applicable"
)

// AppMessageMediaThumbnail is an attachment's thumbnail state. When ready, DownloadThumbnail reads
// it, and the size lets a client reserve its layout.
type AppMessageMediaThumbnail struct {
	Status      AppMessageThumbnailStatus `json:"status"`
	ContentType string                    `json:"contentType,omitempty"`
	Width       int                       `json:"width,omitempty"`
	Height      int                       `json:"height,omitempty"`
}

type AppMessageMediaMetadata struct {
	MediaUUID      string `json:"mediaUuid"`
	ContentType    string `json:"contentType"`
	ByteCount      int64  `json:"byteCount"`
	OCRStatus      string `json:"ocrStatus"`
	OCRText        string `json:"ocrText,omitempty"`
	ImageKind      string `json:"imageKind,omitempty"`
	OCRDecision    string `json:"ocrDecision,omitempty"`
	TextLikelihood string `json:"textLikelihood,omitempty"`
	// Thumbnail is always present; its status says whether a thumbnail can be read.
	Thumbnail AppMessageMediaThumbnail `json:"thumbnail"`
}

// AppMessageAttachmentPageMatch names one attachment page that matched an archive search.
type AppMessageAttachmentPageMatch struct {
	MediaUUID  string `json:"mediaUuid"`
	PageNumber int64  `json:"pageNumber"`
}

type AppMessage struct {
	MessageUUID  string                    `json:"messageUuid"`
	Source       AppMessageSource          `json:"source"`
	ExternalID   string                    `json:"externalId"`
	ThreadID     string                    `json:"threadId"`
	Sender       string                    `json:"sender"`
	Participants []string                  `json:"participants"`
	Timestamp    time.Time                 `json:"timestamp"`
	Direction    string                    `json:"direction"`
	Text         string                    `json:"text"`
	Media        []AppMessageMediaMetadata `json:"media,omitempty"`
	// AttachmentPageMatches lists the attachment pages that matched a search query.
	AttachmentPageMatches []AppMessageAttachmentPageMatch `json:"attachmentPageMatches,omitempty"`
	// Author and Conversation are absent until the archive places the message.
	Author       *AppMessageAuthor       `json:"author,omitempty"`
	Conversation *AppMessageConversation `json:"conversation,omitempty"`
}

// AppMessageAuthor is who wrote a placed message. DisplayName is "You" for the owner, then the
// linked person's name, the best recorded name or an address.
type AppMessageAuthor struct {
	ActorUUID   string `json:"actorUuid"`
	PersonUUID  string `json:"personUuid,omitempty"`
	DisplayName string `json:"displayName"`
	Self        bool   `json:"self"`
}

// AppMessageConversation is the merged chat a placed message belongs to, whichever address it
// was seen under.
type AppMessageConversation struct {
	ConversationUUID string `json:"conversationUuid"`
	DisplayName      string `json:"displayName"`
}

type AppMessageSearchResponse struct {
	Messages   []AppMessage `json:"messages"`
	NextCursor string       `json:"nextCursor,omitempty"`
}

type AppMessageReadResponse struct {
	Message AppMessage `json:"message"`
}

// AppMessageContextRequest asks for the conversation around one message. Without a cursor it
// returns the message and up to Limit (1-100, default 20) messages on each side; Before or After
// loads the next page on that side only, and they cannot be combined.
type AppMessageContextRequest struct {
	MessageUUID string
	Limit       int
	Before      string
	After       string
}

type AppMessageContextResponse struct {
	AnchorMessageUUID string `json:"anchorMessageUuid"`
	// Messages are oldest first.
	Messages []AppMessage `json:"messages"`
	// BeforeCursor loads older messages when passed as Before.
	BeforeCursor string `json:"beforeCursor,omitempty"`
	// AfterCursor loads newer messages when passed as After.
	AfterCursor string `json:"afterCursor,omitempty"`
}

type AppMessageDeleteSourceResponse struct {
	Source           AppMessageSource `json:"source"`
	DeletedCount     int64            `json:"deletedCount"`
	SourceGeneration int64            `json:"sourceGeneration,omitempty"`
}

type AppMessageMediaUpload struct {
	MessageUUID      string
	Image            []byte
	SourceGeneration *int64
}

type AppMessageMediaRef struct {
	MessageUUID string
	MediaUUID   string
}

// AppMessageMedia is a downloaded attachment. ContentType is the server's: image/jpeg or
// image/png, or application/pdf for an original PDF. Image holds the bytes of either kind.
type AppMessageMedia struct {
	ContentType string
	Image       []byte
}

func (c *AppMessageClient) Session(ctx context.Context) (*AppMessageSession, error) {
	var out AppMessageSession
	err := c.jsonRequest(ctx, http.MethodGet, "/session", nil, &out, "companySlug", "principalId", "importAllowed")
	return &out, err
}

// Import sends one bounded batch and returns the outcome of each submitted message.
func (c *AppMessageClient) Import(ctx context.Context, req *AppMessageBatchRequest) (*AppMessageBatchResponse, error) {
	var out AppMessageBatchResponse
	err := c.jsonRequest(ctx, http.MethodPost, "/batch", req, &out, "results")
	return &out, err
}

func (c *AppMessageClient) Search(ctx context.Context, req *AppMessageSearchRequest) (*AppMessageSearchResponse, error) {
	var out AppMessageSearchResponse
	err := c.jsonRequest(ctx, http.MethodPost, "/search", req, &out, "messages")
	return &out, err
}

func (c *AppMessageClient) Get(ctx context.Context, messageUUID string) (*AppMessageReadResponse, error) {
	var out AppMessageReadResponse
	err := c.jsonRequest(ctx, http.MethodGet, "/"+url.PathEscape(messageUUID), nil, &out, "message")
	return &out, err
}

// Context reads the conversation around one archived message, oldest first.
func (c *AppMessageClient) Context(ctx context.Context, req *AppMessageContextRequest) (*AppMessageContextResponse, error) {
	if req == nil {
		return nil, validationErrorf("custd: archive context request is required")
	}
	if req.Before != "" && req.After != "" {
		return nil, validationErrorf("custd: archive context takes before or after, not both")
	}
	if req.Limit < 0 || req.Limit > maxAppMessageContextLimit {
		return nil, validationErrorf("custd: archive context limit must be 1 to %d", maxAppMessageContextLimit)
	}
	query := url.Values{}
	if req.Limit > 0 {
		query.Set("limit", strconv.Itoa(req.Limit))
	}
	if req.Before != "" {
		query.Set("before", req.Before)
	}
	if req.After != "" {
		query.Set("after", req.After)
	}
	path := "/" + url.PathEscape(req.MessageUUID) + "/context"
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	var out AppMessageContextResponse
	err := c.jsonRequest(ctx, http.MethodGet, path, nil, &out, "anchorMessageUuid", "messages")
	return &out, err
}

// DeleteSource deletes all archived data for one source owned by the signed-in user.
func (c *AppMessageClient) DeleteSource(ctx context.Context, source AppMessageSource) (*AppMessageDeleteSourceResponse, error) {
	var out AppMessageDeleteSourceResponse
	err := c.jsonRequest(ctx, http.MethodDelete, "/sources/"+url.PathEscape(string(source)), nil, &out, "source", "deletedCount")
	return &out, err
}

func (c *AppMessageClient) UploadMedia(ctx context.Context, upload *AppMessageMediaUpload) (*AppMessageMediaMetadata, error) {
	if upload == nil || len(upload.Image) == 0 || len(upload.Image) > maxAppMessageMediaBytes {
		return nil, fmt.Errorf("custd: archive image must contain 1 to %d bytes", maxAppMessageMediaBytes)
	}
	request := c.request(http.MethodPut, "/"+url.PathEscape(upload.MessageUUID)+"/media", upload.Image)
	request.Headers["Content-Type"] = "application/octet-stream"
	if upload.SourceGeneration != nil {
		if *upload.SourceGeneration < 1 {
			return nil, validationErrorf("custd: archive source generation must be positive")
		}
		request.Headers[appMessageSourceGenerationHeader] = strconv.FormatInt(*upload.SourceGeneration, 10)
	}
	_, body, err := c.client.exchangeChecked(ctx, "archive image upload", request)
	if err != nil {
		return nil, err
	}
	var out AppMessageMediaMetadata
	err = decodeAppMessageResponse(body, &out, "mediaUuid", "contentType", "byteCount", "ocrStatus", "thumbnail")
	return &out, err
}

// DownloadMedia reads one original JPEG, PNG or PDF, bounded by the archive's maximum size.
func (c *AppMessageClient) DownloadMedia(ctx context.Context, ref AppMessageMediaRef) (*AppMessageMedia, error) {
	return c.downloadFile(ctx, appMessageMediaPath(ref), "archive attachment", appMessageOriginalTypes)
}

// DownloadThumbnail reads the verified thumbnail of one archive image. Custd answers not found
// until the thumbnail rendition exists.
func (c *AppMessageClient) DownloadThumbnail(ctx context.Context, ref AppMessageMediaRef) (*AppMessageMedia, error) {
	return c.downloadFile(ctx, appMessageMediaPath(ref)+"/thumbnail", "archive thumbnail", appMessageThumbnailTypes)
}

// appMessageFileTypes names the content types one download accepts, and how to describe them.
type appMessageFileTypes struct {
	allowed []string
	label   string
}

var (
	appMessageOriginalTypes  = appMessageFileTypes{[]string{"image/jpeg", "image/png", "application/pdf"}, "JPEG, PNG or PDF"}
	appMessageThumbnailTypes = appMessageFileTypes{[]string{"image/jpeg", "image/png"}, "JPEG or PNG"}
)

func appMessageMediaPath(ref AppMessageMediaRef) string {
	return "/" + url.PathEscape(ref.MessageUUID) + "/media/" + url.PathEscape(ref.MediaUUID)
}

func (c *AppMessageClient) downloadFile(
	ctx context.Context, path, noun string, types appMessageFileTypes,
) (*AppMessageMedia, error) {
	response, err := send(ctx, c.client.httpClient, c.request(http.MethodGet, path, nil))
	if err != nil {
		return nil, fmt.Errorf("custd: %s download: %w", noun, err)
	}
	recordMetadata(ctx, response.Header.Get(requestIDHeader))
	body, readErr := io.ReadAll(io.LimitReader(response.Body, maxAppMessageMediaBytes+1))
	if err := errors.Join(readErr, response.Body.Close()); err != nil {
		return nil, fmt.Errorf("custd: read %s: %w", noun, err)
	}
	if len(body) > maxAppMessageMediaBytes {
		return nil, fmt.Errorf("custd: %s exceeds %d bytes", noun, maxAppMessageMediaBytes)
	}
	if err := c.client.checkStatus(response.StatusCode, body); err != nil {
		return nil, err
	}
	contentType := response.Header.Get("Content-Type")
	if len(body) == 0 || !slices.Contains(types.allowed, contentType) {
		return nil, validationErrorf("custd: %s response must contain %s data", noun, types.label)
	}
	return &AppMessageMedia{ContentType: contentType, Image: body}, nil
}

func (c *AppMessageClient) request(method, path string, body []byte) *bufferedRequest {
	return &bufferedRequest{
		Method: method, URL: strings.TrimRight(c.client.config.BaseURL, "/") + appMessagePath + path,
		Headers: c.client.headers(false), Body: body,
	}
}

func (c *AppMessageClient) jsonRequest(ctx context.Context, method, path string, payload, out any, fields ...string) error {
	body, err := encodeRequestBody(payload, "message archive")
	if err != nil {
		return err
	}
	_, body, err = c.client.exchangeChecked(ctx, "message archive request", c.request(method, path, body))
	if err != nil {
		return err
	}
	return decodeAppMessageResponse(body, out, fields...)
}

func decodeAppMessageResponse(body []byte, out any, fields ...string) error {
	const label = "message archive response"
	document, err := decodeJSONObject(body, label)
	if err != nil {
		return err
	}
	for _, field := range fields {
		if field == "results" || field == "messages" || field == "people" || field == "chats" {
			if err := requireJSONObjectList(document, label, field); err != nil {
				return err
			}
		} else if err := requireJSONFields(document, label, field); err != nil {
			return err
		}
	}
	if err := unmarshalResponse(body, out); err != nil {
		return validationWrap("custd: decode "+label, err)
	}
	return nil
}
