package custd

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const maxAppMessageLookupLimit = 50

// AppMessageCoverageReport answers, for one archive owner, what the archive holds, what is missing
// and what is still recovering. Status and Reasons are the headline; Chats is the per-chat detail.
type AppMessageCoverageReport struct {
	// Status is complete, partial, stale or unavailable.
	Status string `json:"status"`
	// Reasons say why the status is not complete; empty when complete.
	Reasons     []string                     `json:"reasons"`
	GeneratedAt time.Time                    `json:"generatedAt"`
	Summary     AppMessageCoverageSummary    `json:"summary"`
	Sources     []AppMessageSourceCoverage   `json:"sources"`
	Attachments AppMessageAttachmentCoverage `json:"attachments"`
	Conflicts   []AppMessageConflictCoverage `json:"conflicts"`
	Connector   AppMessageConnectorStatus    `json:"connector"`
	Chats       []AppMessageChatCoverage     `json:"chats"`
}

type AppMessageCoverageSummary struct {
	Chats                 int64      `json:"chats"`
	ChatsBehindBestSource int64      `json:"chatsBehindBestSource"`
	Messages              int64      `json:"messages"`
	UnplacedMessages      int64      `json:"unplacedMessages"`
	OldestMessageAt       *time.Time `json:"oldestMessageAt,omitempty"`
	NewestMessageAt       *time.Time `json:"newestMessageAt,omitempty"`
	OpenConflicts         int64      `json:"openConflicts"`
}

// AppMessageSourceCoverage counts what one observation source saw: native, wacli, export or
// apple_reader. Messages counts distinct canonical messages.
type AppMessageSourceCoverage struct {
	Source       string `json:"source"`
	Messages     int64  `json:"messages"`
	Observations int64  `json:"observations"`
}

type AppMessageAttachmentCoverage struct {
	Stored     int64                          `json:"stored"`
	Uploading  int64                          `json:"uploading"`
	Extraction AppMessageAttachmentExtraction `json:"extraction"`
	Thumbnails AppMessageThumbnailCoverage    `json:"thumbnails"`
}

type AppMessageAttachmentExtraction struct {
	Pending int64 `json:"pending"`
	Ready   int64 `json:"ready"`
	Partial int64 `json:"partial"`
	Failed  int64 `json:"failed"`
	Skipped int64 `json:"skipped"`
}

type AppMessageThumbnailCoverage struct {
	NotRequested int64 `json:"notRequested"`
	Pending      int64 `json:"pending"`
	Ready        int64 `json:"ready"`
	Failed       int64 `json:"failed"`
}

type AppMessageConflictCoverage struct {
	Kind string `json:"kind"`
	Open int64  `json:"open"`
}

type AppMessageChatCoverage struct {
	ChatUUID          string                `json:"chatUuid"`
	Source            AppMessageSource      `json:"source"`
	Kind              string                `json:"kind"`
	Name              string                `json:"name,omitempty"`
	Messages          int64                 `json:"messages"`
	OldestMessageAt   time.Time             `json:"oldestMessageAt"`
	NewestMessageAt   time.Time             `json:"newestMessageAt"`
	AttachmentsStored int64                 `json:"attachmentsStored"`
	OpenConflicts     int64                 `json:"openConflicts"`
	Sources           AppMessageChatSources `json:"sources"`
}

type AppMessageChatSources struct {
	PrimarySource    string                     `json:"primarySource"`
	BestSource       string                     `json:"bestSource"`
	BehindBestSource int64                      `json:"behindBestSource"`
	Observed         []AppMessageSourceCoverage `json:"observed"`
}

// AppMessagePeopleRequest lists the owner's people for the person filter. Query keeps the people
// whose name contains it, ignoring case; a blank query lists everyone. Limit is 1-50, default 20.
type AppMessagePeopleRequest struct {
	Query string
	Limit int
}

type AppMessagePerson struct {
	PersonUUID  string `json:"personUuid"`
	DisplayName string `json:"displayName"`
}

type AppMessagePeopleResponse struct {
	// People lists names starting with the query first, then by name.
	People []AppMessagePerson `json:"people"`
}

// AppMessageChatsRequest lists the owner's conversations for the conversation filter. Query keeps
// the conversations whose name contains it, ignoring case; a blank query lists all. Limit is 1-50,
// default 20.
type AppMessageChatsRequest struct {
	Query string
	Limit int
}

// AppMessageChatKind says whether a conversation is with one person or a group.
type AppMessageChatKind string

const (
	AppMessageChatDirect AppMessageChatKind = "direct"
	AppMessageChatGroup  AppMessageChatKind = "group"
)

type AppMessageChat struct {
	ConversationUUID string             `json:"conversationUuid"`
	DisplayName      string             `json:"displayName"`
	Kind             AppMessageChatKind `json:"kind"`
}

type AppMessageChatsResponse struct {
	// Chats lists names starting with the query first, then the most recently active.
	Chats []AppMessageChat `json:"chats"`
}

// AppMessageObservationBatch records sightings of messages from one source. Each item names its
// chat and author by provider address. A WhatsApp batch from the connector names its source
// generation, as do native records.
type AppMessageObservationBatch struct {
	Source           AppMessageSource        `json:"source"`
	SourceGeneration *int64                  `json:"sourceGeneration,omitempty"`
	Observations     []AppMessageObservation `json:"observations"`
}

type AppMessageObservation struct {
	// ObservationSource is native, wacli, export or apple_reader.
	ObservationSource string `json:"observationSource"`
	RecordKey         string `json:"recordKey"`
	// PreviousRecordKey is an earlier record key of the same capture, for re-keying.
	PreviousRecordKey string `json:"previousRecordKey,omitempty"`
	ChatAddress       string `json:"chatAddress"`
	// AuthorAddress is required for incoming messages.
	AuthorAddress string `json:"authorAddress,omitempty"`
	// Direction is incoming or outgoing.
	Direction string `json:"direction"`
	// ProviderMessageID is absent for export lines.
	ProviderMessageID string `json:"providerMessageId,omitempty"`
	Timestamp         string `json:"timestamp"`
	Text              string `json:"text"`
}

type AppMessageObservationResult struct {
	RecordKey string `json:"recordKey"`
	// Outcome is created, merged, already_observed, conflict, suppressed or invalid.
	Outcome     string `json:"outcome"`
	MessageUUID string `json:"messageUuid,omitempty"`
	ErrorCode   string `json:"errorCode,omitempty"`
}

type AppMessageObservationBatchResponse struct {
	Results []AppMessageObservationResult `json:"results"`
}

// AppMessageContactBatch records names seen on one source for correspondents and group chats.
type AppMessageContactBatch struct {
	Source           AppMessageSource     `json:"source"`
	SourceGeneration *int64               `json:"sourceGeneration,omitempty"`
	Contacts         []AppMessageContact  `json:"contacts"`
	ChatNames        []AppMessageChatName `json:"chatNames"`
}

type AppMessageContact struct {
	Address string `json:"address"`
	// NameKind is address_book, saved_contact, business or push.
	NameKind   string `json:"nameKind"`
	Name       string `json:"name"`
	ObservedAt string `json:"observedAt"`
}

type AppMessageChatName struct {
	ChatAddress string `json:"chatAddress"`
	Name        string `json:"name"`
	ObservedAt  string `json:"observedAt"`
}

type AppMessageContactBatchResponse struct {
	RecordedNames int `json:"recordedNames"`
	LinkedPeople  int `json:"linkedPeople"`
}

// AppMessageAddressBookRequest imports the owner's contact cards, up to 500. Each card becomes one
// person who owns its phones and emails across every message source.
type AppMessageAddressBookRequest struct {
	Cards []AppMessageAddressBookCard `json:"cards"`
}

type AppMessageAddressBookCard struct {
	DisplayName string `json:"displayName"`
	// Phones are international format: + and digits, for example +27821234567.
	Phones []string `json:"phones,omitempty"`
	Emails []string `json:"emails,omitempty"`
}

// AppMessageAddressBookResponse counts what the import changed. A card touching a person the owner
// confirmed is counted in Conflicts and changes nothing.
type AppMessageAddressBookResponse struct {
	Created       int `json:"created"`
	Updated       int `json:"updated"`
	Merged        int `json:"merged"`
	Conflicts     int `json:"conflicts"`
	LinkedSenders int `json:"linkedSenders"`
}

// AppMessageAliasBatch records that pairs of addresses on one source account name the same
// correspondent or chat, such as a phone address and its WhatsApp linked ID. Up to 500 pairs.
type AppMessageAliasBatch struct {
	Source           AppMessageSource  `json:"source"`
	SourceGeneration *int64            `json:"sourceGeneration,omitempty"`
	Aliases          []AppMessageAlias `json:"aliases"`
}

type AppMessageAlias struct {
	Address string `json:"address"`
	Alias   string `json:"alias"`
}

// AppMessageAliasBatchResponse has one result per pair, in request order. Status is "linked"
// or "invalid"; an invalid pair changed nothing and did not block the others.
type AppMessageAliasBatchResponse struct {
	Results []AppMessageAliasResult `json:"results"`
}

type AppMessageAliasResult struct {
	Address        string `json:"address"`
	Alias          string `json:"alias"`
	Status         string `json:"status"`
	MergedMessages int    `json:"mergedMessages"`
	ErrorCode      string `json:"errorCode,omitempty"`
}

// Coverage reads the archive's coverage report. The owner's token and the connector bearer both
// read it.
func (c *AppMessageClient) Coverage(ctx context.Context) (*AppMessageCoverageReport, error) {
	var out AppMessageCoverageReport
	err := c.jsonRequest(ctx, http.MethodGet, "/coverage", nil, &out,
		"status", "generatedAt", "summary", "attachments", "connector")
	return &out, err
}

// People lists the archive owner's people, for the search person filter.
func (c *AppMessageClient) People(ctx context.Context, req *AppMessagePeopleRequest) (*AppMessagePeopleResponse, error) {
	if req == nil {
		req = &AppMessagePeopleRequest{}
	}
	path, err := appMessageLookupPath("people", req.Query, req.Limit)
	if err != nil {
		return nil, err
	}
	var out AppMessagePeopleResponse
	err = c.jsonRequest(ctx, http.MethodGet, path, nil, &out, "people")
	return &out, err
}

// Chats lists the archive owner's conversations, for the search conversation filter.
func (c *AppMessageClient) Chats(ctx context.Context, req *AppMessageChatsRequest) (*AppMessageChatsResponse, error) {
	if req == nil {
		req = &AppMessageChatsRequest{}
	}
	path, err := appMessageLookupPath("chats", req.Query, req.Limit)
	if err != nil {
		return nil, err
	}
	var out AppMessageChatsResponse
	err = c.jsonRequest(ctx, http.MethodGet, path, nil, &out, "chats")
	return &out, err
}

// appMessageLookupPath builds a name lookup path; a zero limit takes the server default.
func appMessageLookupPath(lookup, query string, limit int) (string, error) {
	if limit < 0 || limit > maxAppMessageLookupLimit {
		return "", validationErrorf("custd: archive %s limit must be 1 to %d", lookup, maxAppMessageLookupLimit)
	}
	values := url.Values{}
	if query != "" {
		values.Set("query", query)
	}
	if limit > 0 {
		values.Set("limit", strconv.Itoa(limit))
	}
	path := "/" + lookup
	if len(values) > 0 {
		path += "?" + values.Encode()
	}
	return path, nil
}

// Observe records keyed message sightings and returns the outcome of each.
func (c *AppMessageClient) Observe(
	ctx context.Context, req *AppMessageObservationBatch,
) (*AppMessageObservationBatchResponse, error) {
	var out AppMessageObservationBatchResponse
	err := c.jsonRequest(ctx, http.MethodPost, "/observations", req, &out, "results")
	return &out, err
}

// RecordContacts records correspondent and group chat names seen on one source.
func (c *AppMessageClient) RecordContacts(
	ctx context.Context, req *AppMessageContactBatch,
) (*AppMessageContactBatchResponse, error) {
	var out AppMessageContactBatchResponse
	err := c.jsonRequest(ctx, http.MethodPost, "/contacts", req, &out, "recordedNames", "linkedPeople")
	return &out, err
}

// ImportAddressBook imports the owner's contact cards as people across every source.
func (c *AppMessageClient) ImportAddressBook(
	ctx context.Context, req *AppMessageAddressBookRequest,
) (*AppMessageAddressBookResponse, error) {
	var out AppMessageAddressBookResponse
	err := c.jsonRequest(ctx, http.MethodPost, "/people/address-book", req, &out,
		"created", "updated", "merged", "conflicts", "linkedSenders")
	return &out, err
}

// LinkAliases records that each pair of addresses names the same correspondent and merges
// what they name, returning one result per pair.
func (c *AppMessageClient) LinkAliases(ctx context.Context, req *AppMessageAliasBatch) (*AppMessageAliasBatchResponse, error) {
	var out AppMessageAliasBatchResponse
	err := c.jsonRequest(ctx, http.MethodPost, "/aliases", req, &out, "results")
	return &out, err
}
