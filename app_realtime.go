package custd

import (
	"context"
	"net/http"
	"time"
)

// App realtime live updates: the app server publishes channel revision changes
// and issues short-lived listen-only grants for its browser and native clients.
// Clients subscribe on Custd's realtime socket using those grants and refetch
// from the app's own API when notified.

// AppRealtimeState describes the health of an app's realtime live updates.
type AppRealtimeState string

const (
	AppRealtimeStateIdle        AppRealtimeState = "idle"
	AppRealtimeStateLive        AppRealtimeState = "live"
	AppRealtimeStateLimited     AppRealtimeState = "limited"
	AppRealtimeStateUnavailable AppRealtimeState = "unavailable"
)

// AppRealtimePublishDefaultTimeout bounds PublishAppRealtimeChanges when the
// caller passes a context without a deadline so publishing never blocks an
// app's own write path.
const AppRealtimePublishDefaultTimeout = 2 * time.Second

// AppRealtimeChange announces that a channel moved to a newer revision.
// Revision must be positive and strictly increasing per channel.
type AppRealtimeChange struct {
	Channel  string `json:"channel"`
	Revision int64  `json:"revision"`
}

// AppRealtimePublishBatch is 1 to 100 channel changes published together.
type AppRealtimePublishBatch struct {
	Changes []AppRealtimeChange `json:"changes"`
}

// AppRealtimePublishResult counts how many changes the server accepted (202).
type AppRealtimePublishResult struct {
	Accepted int `json:"accepted"`
}

// AppRealtimeGrantRequest asks for a listen-only token covering 1 to 16
// channels for 60 to 900 seconds.
type AppRealtimeGrantRequest struct {
	Channels   []string `json:"channels"`
	TTLSeconds int      `json:"ttlSeconds"`
}

// AppRealtimeGrant is an opaque listen-only token handed to a client.
type AppRealtimeGrant struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// AppRealtimeWindowCounts summarises an event counter over the last hour and
// the last 24 hours.
type AppRealtimeWindowCounts struct {
	LastHour    int64 `json:"lastHour"`
	Last24Hours int64 `json:"last24Hours"`
}

// AppRealtimeLimits reports the active publish, grant and subscription limits
// for an app environment.
type AppRealtimeLimits struct {
	ChangesPerBatch         int `json:"changesPerBatch"`
	PublishRatePerApp       int `json:"publishRatePerApp"`
	PublishBurstPerApp      int `json:"publishBurstPerApp"`
	PublishRatePerTenant    int `json:"publishRatePerTenant"`
	GrantRatePerApp         int `json:"grantRatePerApp"`
	ChannelsPerGrant        int `json:"channelsPerGrant"`
	MinGrantTTLSeconds      int `json:"minGrantTtlSeconds"`
	MaxGrantTTLSeconds      int `json:"maxGrantTtlSeconds"`
	MaxChannelSubscriptions int `json:"maxChannelSubscriptions"`
}

// AppRealtimeStatus reports visible realtime live-update state for an app.
// LastPublishedAt is nil when the app has not published any changes yet.
type AppRealtimeStatus struct {
	State           AppRealtimeState        `json:"state"`
	LastPublishedAt *time.Time              `json:"lastPublishedAt,omitempty"`
	Accepted        AppRealtimeWindowCounts `json:"accepted"`
	RateLimited     AppRealtimeWindowCounts `json:"rateLimited"`
	Refused         AppRealtimeWindowCounts `json:"refused"`
	Connections     int                     `json:"connections"`
	Subscriptions   int                     `json:"subscriptions"`
	Limits          AppRealtimeLimits       `json:"limits"`
}

// PublishAppRealtimeChanges publishes a batch of channel revision changes for
// the app. Call it with the app's server credential holding
// apps.realtime.publish. When ctx has no deadline, a short default timeout
// (AppRealtimePublishDefaultTimeout) is applied so publishing never blocks an
// app's own write; treat an error as "clients will catch up by polling".
func (c *AuthProjectAdminClient) PublishAppRealtimeChanges(
	ctx context.Context, environmentID string, batch AppRealtimePublishBatch,
) (*AppRealtimePublishResult, error) {
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, AppRealtimePublishDefaultTimeout)
		defer cancel()
	}
	return callFor[AppRealtimePublishResult](ctx, c.admin.client, apiCall{
		surface: plainSurface, method: http.MethodPost, path: "/api/v1/realtime/environments/{environmentId}/changes",
		values: []string{environmentID}, body: batch,
	})
}

// CreateAppRealtimeGrant mints a short-lived listen-only grant for up to 16
// channels. Call it with the app's server credential holding
// apps.realtime.publish and hand the grant to the client.
func (c *AuthProjectAdminClient) CreateAppRealtimeGrant(
	ctx context.Context, environmentID string, request AppRealtimeGrantRequest,
) (*AppRealtimeGrant, error) {
	return callFor[AppRealtimeGrant](ctx, c.admin.client, apiCall{
		surface: plainSurface, method: http.MethodPost, path: "/api/v1/realtime/environments/{environmentId}/grants",
		values: []string{environmentID}, body: request,
	})
}

// GetAppRealtimeStatus reads visible realtime live-update state for the app.
// It may be called with an app server credential holding apps.realtime.publish
// or by a signed-in member allowed to read the app.
func (c *AuthProjectAdminClient) GetAppRealtimeStatus(
	ctx context.Context, environmentID string, options ...AuthProjectRequestOptions,
) (*AppRealtimeStatus, error) {
	return callFor[AppRealtimeStatus](ctx, c.admin.client, apiCall{
		surface: adminSurface, method: http.MethodGet, path: "/api/v1/realtime/environments/{environmentId}/status",
		actingCompany: true,
		values:        []string{environmentID}, headers: optional(options).headers(),
	})
}
