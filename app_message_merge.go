package custd

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const maxAppMessagePeopleLimit = 50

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
	if req.Limit < 0 || req.Limit > maxAppMessagePeopleLimit {
		return nil, validationErrorf("custd: archive people limit must be 1 to %d", maxAppMessagePeopleLimit)
	}
	query := url.Values{}
	if req.Query != "" {
		query.Set("query", req.Query)
	}
	if req.Limit > 0 {
		query.Set("limit", strconv.Itoa(req.Limit))
	}
	path := "/people"
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	var out AppMessagePeopleResponse
	err := c.jsonRequest(ctx, http.MethodGet, path, nil, &out, "people")
	return &out, err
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

// LinkAliases records that each pair of addresses names the same correspondent and merges
// what they name, returning one result per pair.
func (c *AppMessageClient) LinkAliases(ctx context.Context, req *AppMessageAliasBatch) (*AppMessageAliasBatchResponse, error) {
	var out AppMessageAliasBatchResponse
	err := c.jsonRequest(ctx, http.MethodPost, "/aliases", req, &out, "results")
	return &out, err
}
