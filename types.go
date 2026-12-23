package custd

import (
	"encoding/json"
)

// PageContext describes the page from which an event originated.
type PageContext struct {
	URL      string `json:"url,omitempty"`
	Path     string `json:"path,omitempty"`
	Title    string `json:"title,omitempty"`
	Referrer string `json:"referrer,omitempty"`
}

// DeviceContext describes the device that generated the event.
type DeviceContext struct {
	Type    string `json:"type"`
	OS      string `json:"os,omitempty"`
	Browser string `json:"browser,omitempty"`
}

// EventContext holds contextual metadata for an event.
type EventContext struct {
	Page     *PageContext   `json:"page,omitempty"`
	Device   *DeviceContext `json:"device,omitempty"`
	Locale   string         `json:"locale,omitempty"`
	Timezone string         `json:"timezone,omitempty"`
	IP       string         `json:"ip,omitempty"`
}

// EventEnvelope is the event structure accepted by the ingest API.
type EventEnvelope struct {
	EventUUID     string `json:"eventUuid"`
	EventTypeSlug string `json:"eventTypeSlug"`
	SchemaVersion string `json:"schemaVersion"`
	Timestamp     string `json:"timestamp"`
	SessionID     string `json:"sessionId"`
	AnonymousID   string `json:"anonymousId"`
	UserUUID      string `json:"userUuid,omitempty"`
	// CompanySlug is optional: Custd uses the credential's own company, and refuses a
	// different one. ClientConfig.ActingCompanySlug does not apply to events.
	CompanySlug string `json:"companySlug,omitempty"`
	// Environment is the environment this event came from. One credential
	// serves every environment, so this is how a caller sends from a preview
	// build, a staging deploy, or a local machine without provisioning another
	// credential. It is serialized as the reserved `custd.environment` label and
	// is never a wire field of its own. ClientConfig.Environment supplies the
	// default for events that do not declare one.
	Environment string            `json:"-"`
	Labels      map[string]string `json:"labels,omitempty"`
	Context     EventContext      `json:"context"`
	// Payload holds the event-specific data. It uses json.RawMessage to avoid
	// unnecessary deserialization/reserialization of pass-through payloads.
	Payload json.RawMessage `json:"payload"`
}

type eventBatchRequest struct {
	Events []EventEnvelope `json:"events"`
}

type eventResult = EventIngestResult

type eventBatchResponse struct {
	Success bool          `json:"success"`
	Results []eventResult `json:"results"`
}

// ScopeTemplateSiteInsights provisions a site-bound Site Insights credential: Custd creates a
// Site for it, and the credential manages only that Site's domains. Revoking the producer removes
// the Site and its domains.
const ScopeTemplateSiteInsights = "site-insights"

// ScopeTemplateSiteInsightsRead provisions a tenant-wide, read-only credential (site_insights.read)
// that reads only the next actions and the portfolio summary of every Site, as a hub shows them.
const ScopeTemplateSiteInsightsRead = "site-insights-read"

// ScopeTemplateSiteAIRead permits reads of a tenant’s Site Insights AI settings and usage.
const ScopeTemplateSiteAIRead = "site-ai-read"

// ScopeTemplateHostingEmailDelivery mints a producer that writes only hosting-email-delivery events
// into an owned data space, each verified with the keys set by Producers.SetSigningKeys.
const ScopeTemplateHostingEmailDelivery = "hosting-email-delivery"

// ScopeTemplateHostingPanelRead mints the read-only credential a parent's panel reads one data
// space's reporting and Site Insights with.
const ScopeTemplateHostingPanelRead = "hosting-panel-read"

// ScopeTemplateHostingCampaignRender mints a credential limited to rendering campaign email revisions.
const ScopeTemplateHostingCampaignRender = "hosting-campaign-render"
