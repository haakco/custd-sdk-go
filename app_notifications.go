package custd

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// AppNotificationsClient manages app-scoped notification templates, SMS provider settings,
// sends, cancellations, and delivery status under /v1/app-notifications/{slug}.
type AppNotificationsClient struct {
	client *CustdClient
}

// CreateAppNotificationTemplateRequest creates a new immutable template version for an app.
type CreateAppNotificationTemplateRequest struct {
	TemplateKey       string   `json:"templateKey"`
	Channel           string   `json:"channel"`
	SubjectTemplate   string   `json:"subjectTemplate,omitempty"`
	BodyTemplate      string   `json:"bodyTemplate"`
	HTMLTemplate      string   `json:"htmlTemplate,omitempty"`
	DeclaredVariables []string `json:"declaredVariables"`
}

// AppNotificationTemplate describes one immutable app notification template version.
type AppNotificationTemplate struct {
	ID                string    `json:"id"`
	AppSlug           string    `json:"appSlug"`
	ProjectID         string    `json:"projectId"`
	EnvironmentID     string    `json:"environmentId"`
	TemplateKey       string    `json:"templateKey"`
	Version           int64     `json:"version"`
	Channel           string    `json:"channel"`
	SubjectTemplate   string    `json:"subjectTemplate,omitempty"`
	BodyTemplate      string    `json:"bodyTemplate"`
	HTMLTemplate      string    `json:"htmlTemplate,omitempty"`
	DeclaredVariables []string  `json:"declaredVariables"`
	DigestSHA256      string    `json:"digestSha256"`
	CreatedAt         time.Time `json:"createdAt"`
}

// ListAppNotificationTemplatesResponse holds all templates for an app.
type ListAppNotificationTemplatesResponse struct {
	Templates []AppNotificationTemplate `json:"templates"`
}

// AppNotificationPreviewRequest previews rendering a template with sample variables.
type AppNotificationPreviewRequest struct {
	TemplateKey string         `json:"templateKey,omitempty"`
	Version     *int64         `json:"version,omitempty"`
	Variables   map[string]any `json:"variables,omitempty"`
}

// RenderedAppNotificationTemplate holds the rendered output of a template preview.
type RenderedAppNotificationTemplate struct {
	Channel string `json:"channel"`
	Subject string `json:"subject,omitempty"`
	Text    string `json:"text"`
	HTML    string `json:"html,omitempty"`
}

// UpsertAppSMSProviderRequest configures an app's SMS provider (e.g. BulkSMS).
type UpsertAppSMSProviderRequest struct {
	ProviderSlug       string `json:"providerSlug"`
	SecretID           string `json:"secretId"`
	APIBaseURL         string `json:"apiBaseUrl,omitempty"`
	SenderID           string `json:"senderId,omitempty"`
	RateLimitPerMinute *int64 `json:"rateLimitPerMinute,omitempty"`
	DailyCap           *int64 `json:"dailyCap,omitempty"`
	Enabled            *bool  `json:"enabled,omitempty"`
	RotateCallback     *bool  `json:"rotateCallback,omitempty"`
}

// AppSMSProviderView describes an app's configured SMS provider settings.
type AppSMSProviderView struct {
	ID                 string    `json:"id"`
	AppSlug            string    `json:"appSlug"`
	ProjectID          string    `json:"projectId"`
	EnvironmentID      string    `json:"environmentId"`
	ProviderSlug       string    `json:"providerSlug"`
	SecretID           string    `json:"secretId"`
	APIBaseURL         string    `json:"apiBaseUrl"`
	SenderID           string    `json:"senderId,omitempty"`
	CallbackToken      string    `json:"callbackToken,omitempty"`
	RateLimitPerMinute int64     `json:"rateLimitPerMinute"`
	DailyCap           int64     `json:"dailyCap"`
	Enabled            bool      `json:"enabled"`
	CreatedAt          time.Time `json:"createdAt"`
	UpdatedAt          time.Time `json:"updatedAt"`
}

// String redacts CallbackToken so SMS webhook secrets cannot leak in formatted output.
func (v AppSMSProviderView) String() string {
	return fmt.Sprintf("{ID:%s AppSlug:%s ProviderSlug:%s Enabled:%t CallbackToken:[REDACTED]}",
		v.ID, v.AppSlug, v.ProviderSlug, v.Enabled)
}

// LogValue redacts CallbackToken so SMS webhook secrets cannot leak in structured logs.
func (v AppSMSProviderView) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("id", v.ID),
		slog.String("appSlug", v.AppSlug),
		slog.String("providerSlug", v.ProviderSlug),
		slog.Bool("enabled", v.Enabled),
		slog.String("callbackToken", "[REDACTED]"),
	)
}

// SendAppNotificationRequest sends or schedules a transactional email or SMS notification.
type SendAppNotificationRequest struct {
	TemplateKey    string         `json:"templateKey"`
	Version        *int64         `json:"version,omitempty"`
	RecipientEmail string         `json:"recipientEmail,omitempty"`
	RecipientPhone string         `json:"recipientPhone,omitempty"`
	Variables      map[string]any `json:"variables,omitempty"`
	SourceKey      string         `json:"sourceKey"`
	ScheduledAt    *time.Time     `json:"scheduledAt,omitempty"`
}

// AppNotificationSendResult describes an accepted or scheduled app notification.
type AppNotificationSendResult struct {
	MessageUUID     string     `json:"messageUuid"`
	DeliveryUUID    string     `json:"deliveryUuid"`
	SourceKey       string     `json:"sourceKey"`
	Channel         string     `json:"channel"`
	TemplateKey     string     `json:"templateKey"`
	TemplateVersion int64      `json:"templateVersion"`
	State           string     `json:"state"`
	ScheduledAt     *time.Time `json:"scheduledAt,omitempty"`
}

// CancelAppNotificationRequest cancels a scheduled notification by its sourceKey.
type CancelAppNotificationRequest struct {
	SourceKey string `json:"sourceKey"`
}

// AppNotificationCancelResult confirms cancellation of a scheduled app notification.
type AppNotificationCancelResult struct {
	MessageUUID  string    `json:"messageUuid"`
	DeliveryUUID string    `json:"deliveryUuid"`
	SourceKey    string    `json:"sourceKey"`
	State        string    `json:"state"`
	CancelledAt  time.Time `json:"cancelledAt"`
}

// AppNotificationDeliveryStatus describes delivery state and timestamps for one sourceKey.
type AppNotificationDeliveryStatus struct {
	MessageUUID            string                        `json:"messageUuid"`
	DeliveryUUID           string                        `json:"deliveryUuid"`
	SourceKey              string                        `json:"sourceKey"`
	AppSlug                string                        `json:"appSlug"`
	Channel                string                        `json:"channel"`
	State                  string                        `json:"state"`
	AttemptCount           int64                         `json:"attemptCount"`
	LastErrorClass         string                        `json:"lastErrorClass,omitempty"`
	FailureReason          string                        `json:"failureReason,omitempty"`
	NextAction             string                        `json:"nextAction,omitempty"`
	ProviderMessageID      string                        `json:"providerMessageId,omitempty"`
	ProviderDeliveryStatus string                        `json:"providerDeliveryStatus,omitempty"`
	LastProviderStatus     int                           `json:"lastProviderStatus,omitempty"`
	Attempts               []NotificationDeliveryAttempt `json:"attempts,omitempty"`
	ScheduledAt            *time.Time                    `json:"scheduledAt,omitempty"`
	SentAt                 *time.Time                    `json:"sentAt,omitempty"`
	ProviderReceiptAt      *time.Time                    `json:"providerReceiptAt,omitempty"`
	BouncedAt              *time.Time                    `json:"bouncedAt,omitempty"`
	CancelledAt            *time.Time                    `json:"cancelledAt,omitempty"`
	TerminalAt             *time.Time                    `json:"terminalAt,omitempty"`
	CreatedAt              time.Time                     `json:"createdAt"`
	UpdatedAt              time.Time                     `json:"updatedAt"`
}

// CreateAppNotificationTemplate creates a new immutable template version for an app.
func (n *AppNotificationsClient) CreateAppNotificationTemplate(
	ctx context.Context, slug string, req CreateAppNotificationTemplateRequest,
) (*AppNotificationTemplate, error) {
	if strings.TrimSpace(slug) == "" {
		return nil, validationErrorf("custd: app notifications needs an app slug")
	}
	return appNotificationsCall[AppNotificationTemplate](
		ctx, n.client, http.MethodPost, appNotificationsBasePath(slug)+"/templates", req,
	)
}

// ListAppNotificationTemplates lists templates for an app.
func (n *AppNotificationsClient) ListAppNotificationTemplates(
	ctx context.Context, slug string,
) (*ListAppNotificationTemplatesResponse, error) {
	if strings.TrimSpace(slug) == "" {
		return nil, validationErrorf("custd: app notifications needs an app slug")
	}
	return appNotificationsCall[ListAppNotificationTemplatesResponse](
		ctx, n.client, http.MethodGet, appNotificationsBasePath(slug)+"/templates", nil,
	)
}

// GetAppNotificationTemplate fetches the latest or specified version of a template.
func (n *AppNotificationsClient) GetAppNotificationTemplate(
	ctx context.Context, slug, templateKey string, version ...int64,
) (*AppNotificationTemplate, error) {
	if strings.TrimSpace(slug) == "" || strings.TrimSpace(templateKey) == "" {
		return nil, validationErrorf("custd: app notifications get template needs slug and template key")
	}
	path := appNotificationsBasePath(slug) + "/templates/" + url.PathEscape(templateKey)
	if len(version) > 0 && version[0] > 0 {
		path += "?version=" + strconv.FormatInt(version[0], 10)
	}
	return appNotificationsCall[AppNotificationTemplate](ctx, n.client, http.MethodGet, path, nil)
}

// GetAppNotificationTemplateVersion fetches a specific immutable template version.
func (n *AppNotificationsClient) GetAppNotificationTemplateVersion(
	ctx context.Context, slug, templateKey string, version int64,
) (*AppNotificationTemplate, error) {
	if strings.TrimSpace(slug) == "" || strings.TrimSpace(templateKey) == "" {
		return nil, validationErrorf("custd: app notifications get template version needs slug and template key")
	}
	path := appNotificationsBasePath(slug) + "/templates/" + url.PathEscape(templateKey) +
		"/versions/" + strconv.FormatInt(version, 10)
	return appNotificationsCall[AppNotificationTemplate](ctx, n.client, http.MethodGet, path, nil)
}

// PreviewAppNotificationTemplate renders a template preview using req.TemplateKey.
func (n *AppNotificationsClient) PreviewAppNotificationTemplate(
	ctx context.Context, slug string, req AppNotificationPreviewRequest,
) (*RenderedAppNotificationTemplate, error) {
	if strings.TrimSpace(slug) == "" {
		return nil, validationErrorf("custd: app notifications needs an app slug")
	}
	return appNotificationsCall[RenderedAppNotificationTemplate](
		ctx, n.client, http.MethodPost, appNotificationsBasePath(slug)+"/preview", req,
	)
}

// PreviewAppNotificationTemplateByKey renders a preview for the template addressed in the path.
func (n *AppNotificationsClient) PreviewAppNotificationTemplateByKey(
	ctx context.Context, slug, templateKey string, req AppNotificationPreviewRequest,
) (*RenderedAppNotificationTemplate, error) {
	if strings.TrimSpace(slug) == "" || strings.TrimSpace(templateKey) == "" {
		return nil, validationErrorf("custd: app notifications preview needs slug and template key")
	}
	path := appNotificationsBasePath(slug) + "/templates/" + url.PathEscape(templateKey) + "/preview"
	return appNotificationsCall[RenderedAppNotificationTemplate](ctx, n.client, http.MethodPost, path, req)
}

// GetAppSMSProvider fetches SMS provider configuration for an app.
func (n *AppNotificationsClient) GetAppSMSProvider(
	ctx context.Context, slug string,
) (*AppSMSProviderView, error) {
	if strings.TrimSpace(slug) == "" {
		return nil, validationErrorf("custd: app notifications needs an app slug")
	}
	return appNotificationsCall[AppSMSProviderView](
		ctx, n.client, http.MethodGet, appNotificationsBasePath(slug)+"/sms-provider", nil,
	)
}

// UpsertAppSMSProvider creates or updates SMS provider configuration for an app.
func (n *AppNotificationsClient) UpsertAppSMSProvider(
	ctx context.Context, slug string, req UpsertAppSMSProviderRequest,
) (*AppSMSProviderView, error) {
	if strings.TrimSpace(slug) == "" {
		return nil, validationErrorf("custd: app notifications needs an app slug")
	}
	return appNotificationsCall[AppSMSProviderView](
		ctx, n.client, http.MethodPut, appNotificationsBasePath(slug)+"/sms-provider", req,
	)
}

// SendAppNotification sends or schedules an app notification.
func (n *AppNotificationsClient) SendAppNotification(
	ctx context.Context, slug string, req SendAppNotificationRequest,
) (*AppNotificationSendResult, error) {
	if strings.TrimSpace(slug) == "" {
		return nil, validationErrorf("custd: app notifications needs an app slug")
	}
	return appNotificationsCall[AppNotificationSendResult](
		ctx, n.client, http.MethodPost, appNotificationsBasePath(slug)+"/send", req,
	)
}

// CancelAppNotification cancels a scheduled app notification.
func (n *AppNotificationsClient) CancelAppNotification(
	ctx context.Context, slug string, req CancelAppNotificationRequest,
) (*AppNotificationCancelResult, error) {
	if strings.TrimSpace(slug) == "" {
		return nil, validationErrorf("custd: app notifications needs an app slug")
	}
	return appNotificationsCall[AppNotificationCancelResult](
		ctx, n.client, http.MethodPost, appNotificationsBasePath(slug)+"/cancel", req,
	)
}

// GetAppNotificationStatus reads delivery status for one sourceKey.
func (n *AppNotificationsClient) GetAppNotificationStatus(
	ctx context.Context, slug, sourceKey string,
) (*AppNotificationDeliveryStatus, error) {
	if strings.TrimSpace(slug) == "" || strings.TrimSpace(sourceKey) == "" {
		return nil, validationErrorf("custd: app notifications status needs slug and source key")
	}
	path := appNotificationsBasePath(slug) + "/deliveries/" + url.PathEscape(sourceKey)
	return appNotificationsCall[AppNotificationDeliveryStatus](ctx, n.client, http.MethodGet, path, nil)
}

// appNotificationsBasePath returns the root-level /v1/app-notifications/{slug} path
// without prepending /api/v1.
func appNotificationsBasePath(slug string) string {
	return "/v1/app-notifications/" + url.PathEscape(slug)
}

func appNotificationsCall[T any](
	ctx context.Context, client *CustdClient, method, path string, payload any,
) (*T, error) {
	body, err := encodeRequestBody(payload, "app notifications")
	if err != nil {
		return nil, err
	}
	_, respBody, err := client.exchangeChecked(ctx, "app notifications request", &bufferedRequest{
		Method:  method,
		URL:     strings.TrimRight(client.config.BaseURL, "/") + path,
		Headers: client.headers(false),
		Body:    body,
	})
	if err != nil {
		return nil, err
	}
	var out T
	if err := unmarshalResponse(respBody, &out); err != nil {
		return nil, fmt.Errorf("custd: decode app notifications response: %w", err)
	}
	return &out, nil
}
