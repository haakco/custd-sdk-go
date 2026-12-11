package custd

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

const campaignJourneysPath = "/campaign-email/journeys/"

// CampaignJourneyEntryKind is what starts a contact on a journey.
type CampaignJourneyEntryKind string

const (
	CampaignJourneySignup  CampaignJourneyEntryKind = "signup"
	CampaignJourneyEvent   CampaignJourneyEntryKind = "event"
	CampaignJourneySegment CampaignJourneyEntryKind = "segment"
	CampaignJourneyScore   CampaignJourneyEntryKind = "score"
)

// CampaignJourneyEntry chooses which contacts start a journey.
type CampaignJourneyEntry struct {
	Kind CampaignJourneyEntryKind `json:"kind"`
	// AudienceListID is empty for the default subscription or a segment.
	AudienceListID string `json:"audienceListId,omitempty"`
	// Event is set when Kind is CampaignJourneyEvent.
	Event string `json:"event,omitempty"`
	// SegmentID is set when Kind is CampaignJourneySegment.
	SegmentID string `json:"segmentId,omitempty"`
	// MinScore is set when Kind is CampaignJourneyScore.
	MinScore *int `json:"minScore,omitempty"`
}

type CampaignJourneyStepKind string

const (
	CampaignJourneySend          CampaignJourneyStepKind = "send"
	CampaignJourneyWait          CampaignJourneyStepKind = "wait"
	CampaignJourneyCondition     CampaignJourneyStepKind = "condition"
	CampaignJourneyExit          CampaignJourneyStepKind = "exit"
	CampaignJourneyNotifySlack   CampaignJourneyStepKind = "notify_slack"
	CampaignJourneyNotifyWebhook CampaignJourneyStepKind = "notify_webhook"
	CampaignJourneySyncCRM       CampaignJourneyStepKind = "sync_crm"
)

// CampaignJourneyStep is one step of a journey. Steps run in order.
type CampaignJourneyStep struct {
	ID    string                  `json:"id"`
	Kind  CampaignJourneyStepKind `json:"kind"`
	Email *CampaignTestSelection  `json:"email,omitempty"`
	// EmailB is a second version to compare. Half the contacts get it.
	EmailB *CampaignTestSelection `json:"emailB,omitempty"`
	// WaitHours counts from when the email before it was sent.
	WaitHours int `json:"waitHours,omitempty"`
	// Event meets a condition when the contact has had it since starting the journey.
	Event     string `json:"event,omitempty"`
	SegmentID string `json:"segmentId,omitempty"`
	// MinScore meets a condition when the contact's lead score is at least this value.
	MinScore *int `json:"minScore,omitempty"`
	// Otherwise is the later step to go to when a condition is not met. Empty ends the journey.
	Otherwise string `json:"otherwise,omitempty"`
	// MessageTitle is posted to Slack by a notify_slack step.
	MessageTitle string `json:"messageTitle,omitempty"`
	// MessageBody is posted to Slack by a notify_slack step.
	MessageBody string `json:"messageBody,omitempty"`
	// WebhookEvent is the event name delivered to signed webhooks by a notify_webhook step.
	WebhookEvent string `json:"webhookEvent,omitempty"`
	// ConnectorID is the CRM connector UUID targeted by a sync_crm step.
	ConnectorID string `json:"connectorId,omitempty"`
}

type CampaignJourneyDefinition struct {
	Entry CampaignJourneyEntry `json:"entry"`
	// Goal is the event that ends the journey as a success.
	Goal  string                `json:"goal,omitempty"`
	Steps []CampaignJourneyStep `json:"steps"`
}

type CampaignJourneyDraft struct {
	Name       string                    `json:"name"`
	Definition CampaignJourneyDefinition `json:"definition"`
}

// CampaignJourneyContacts counts a journey's contacts. Completed excludes those who reached the goal.
type CampaignJourneyContacts struct {
	Active    int `json:"active"`
	Completed int `json:"completed"`
	Goal      int `json:"goal"`
	Withdrawn int `json:"withdrawn"`
	Failed    int `json:"failed"`
}

// CampaignJourneyEmail is the result of one email version, "a" or "b". Add LinkQuery to the email's
// links so Site Insights counts the visits.
type CampaignJourneyEmail struct {
	StepID    string `json:"stepId"`
	Version   string `json:"version"`
	Sent      int    `json:"sent"`
	Goals     int    `json:"goals"`
	LinkQuery string `json:"linkQuery"`
}

type CampaignJourney struct {
	UUID    string `json:"uuid"`
	Name    string `json:"name"`
	Version int    `json:"version"`
	// Running is false before the first start and while paused.
	Running    bool                      `json:"running"`
	StartedAt  *time.Time                `json:"startedAt,omitempty"`
	Definition CampaignJourneyDefinition `json:"definition"`
	Contacts   CampaignJourneyContacts   `json:"contacts"`
	Emails     []CampaignJourneyEmail    `json:"emails"`
}

type CampaignJourneyList struct {
	Journeys []CampaignJourney `json:"journeys"`
}

// CampaignJourneyRunRequest starts or resumes a journey when Running is true and pauses it when false.
type CampaignJourneyRunRequest struct {
	Running bool `json:"running"`
}

// CampaignContactEvent is something a contact did in your application. ID is your UUID for it.
type CampaignContactEvent struct {
	ID         string    `json:"id"`
	Email      string    `json:"email"`
	Name       string    `json:"name"`
	OccurredAt time.Time `json:"occurredAt"`
}

// CampaignContactEventReceipt has Recorded false when the event ID was already reported.
type CampaignContactEventReceipt struct {
	Recorded bool `json:"recorded"`
}

// ListJourneys lists the named company's email journeys and their results.
func (c *CampaignEmailAdminClient) ListJourneys(ctx context.Context, companySlug string) (*CampaignJourneyList, error) {
	var out CampaignJourneyList
	path := campaignJourneysPath + url.PathEscape(companySlug)
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}

// CreateJourney adds an email journey. It stays stopped until RunJourney starts it.
func (c *CampaignEmailAdminClient) CreateJourney(
	ctx context.Context, companySlug string, draft CampaignJourneyDraft,
) (*CampaignJourney, error) {
	var out CampaignJourney
	path := campaignJourneysPath + url.PathEscape(companySlug)
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, path, draft, &out)
	return &out, err
}

// SaveJourney gives an email journey a new version.
func (c *CampaignEmailAdminClient) SaveJourney(
	ctx context.Context, companySlug, journeyID string, draft CampaignJourneyDraft,
) (*CampaignJourney, error) {
	var out CampaignJourney
	path := campaignJourneysPath + url.PathEscape(companySlug) + "/" + url.PathEscape(journeyID)
	err := c.admin.requestNonAdmin(ctx, http.MethodPut, path, draft, &out)
	return &out, err
}

// RunJourney starts, resumes or pauses an email journey.
func (c *CampaignEmailAdminClient) RunJourney(
	ctx context.Context, companySlug, journeyID string, run CampaignJourneyRunRequest,
) (*CampaignJourney, error) {
	var out CampaignJourney
	path := campaignJourneysPath + url.PathEscape(companySlug) + "/" + url.PathEscape(journeyID) + "/running"
	err := c.admin.requestNonAdmin(ctx, http.MethodPut, path, run, &out)
	return &out, err
}

// RecordContactEvent reports what a contact did in your application. A client using a machine
// credential with events.write can call it, and repeating an event ID is safe.
func (c *CampaignEmailAdminClient) RecordContactEvent(
	ctx context.Context, companySlug string, event CampaignContactEvent,
) (*CampaignContactEventReceipt, error) {
	var out CampaignContactEventReceipt
	path := campaignContactsPath + url.PathEscape(companySlug) + "/events"
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, path, event, &out)
	return &out, err
}
