package custd

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"sync"
	"time"
)

func requireEnvID(environmentID, operation string) (string, error) {
	envID := strings.TrimSpace(environmentID)
	if envID == "" {
		return "", validationErrorf("custd: environment ID is required for %s", operation)
	}
	return envID, nil
}

// AppTeamsClient manages organisation members, invitations, roles, and principal memberships.
type AppTeamsClient struct {
	client        *CustdClient
	environmentID string
}

// ListMembers lists organisation members and pending invitations.
func (c *AppTeamsClient) ListMembers(ctx context.Context, organisationID string) (*OrgMemberListResponse, error) {
	envID, err := requireEnvID(c.environmentID, "teams list members")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.ListEnvironmentOrgMembers(ctx, envID, organisationID, AuthProjectRequestOptions{})
}

// CreateInvitation creates a single-use organisation invitation.
func (c *AppTeamsClient) CreateInvitation(
	ctx context.Context, organisationID string, req OrgInvitationCreateRequest,
) (*OrgInvitationCreated, error) {
	envID, err := requireEnvID(c.environmentID, "teams create invitation")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.CreateEnvironmentOrgInvitation(ctx, envID, organisationID, req, AuthProjectRequestOptions{})
}

// RevokeInvitation revokes a pending organisation invitation. actorSubject is the signed-in person
// withdrawing it: Custd refuses a server that names nobody.
func (c *AppTeamsClient) RevokeInvitation(ctx context.Context, organisationID, invitationID, actorSubject string) error {
	envID, err := requireEnvID(c.environmentID, "teams revoke invitation")
	if err != nil {
		return err
	}
	return c.client.Admin.AuthProjects.RevokeEnvironmentOrgInvitation(ctx, envID, organisationID, invitationID, actorSubject, AuthProjectRequestOptions{})
}

// UpdateMemberRoles updates a member's roles with escalation guardrails.
func (c *AppTeamsClient) UpdateMemberRoles(
	ctx context.Context, organisationID, membershipID string, req OrgMemberRolesUpdateRequest,
) (*OrgMemberRolesResponse, error) {
	envID, err := requireEnvID(c.environmentID, "teams update member roles")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.UpdateEnvironmentOrgMemberRoles(ctx, envID, organisationID, membershipID, req, AuthProjectRequestOptions{})
}

// RemoveMember removes a member from an organisation (protecting the last owner). actorSubject is the
// signed-in person removing them: Custd refuses a server that names nobody.
func (c *AppTeamsClient) RemoveMember(ctx context.Context, organisationID, membershipID, actorSubject string) error {
	envID, err := requireEnvID(c.environmentID, "teams remove member")
	if err != nil {
		return err
	}
	return c.client.Admin.AuthProjects.RemoveEnvironmentOrgMember(ctx, envID, organisationID, membershipID, actorSubject, AuthProjectRequestOptions{})
}

// ListPrincipalOrganisations lists organisations a principal belongs to in this environment.
func (c *AppTeamsClient) ListPrincipalOrganisations(ctx context.Context, subject string) (*PrincipalOrganisationsResponse, error) {
	envID, err := requireEnvID(c.environmentID, "teams list principal organisations")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.ListEnvironmentPrincipalOrganisations(ctx, envID, subject, AuthProjectRequestOptions{})
}

// AppAPIKeysClient manages customer API keys for organisations.
type AppAPIKeysClient struct {
	client        *CustdClient
	environmentID string
}

// Create creates a customer API key and returns its one-time raw key.
func (c *AppAPIKeysClient) Create(
	ctx context.Context, organisationID string, req CreateKeyRequest,
) (*CreatedKeyResponse, error) {
	envID, err := requireEnvID(c.environmentID, "api keys create")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.CreateEnvironmentOrgAPIKey(ctx, envID, organisationID, req, AuthProjectRequestOptions{})
}

// List lists customer API key metadata for an organisation.
func (c *AppAPIKeysClient) List(ctx context.Context, organisationID string) (*KeyListResponse, error) {
	envID, err := requireEnvID(c.environmentID, "api keys list")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.ListEnvironmentOrgAPIKeys(ctx, envID, organisationID, AuthProjectRequestOptions{})
}

// Revoke revokes a customer API key. actorSubject is the signed-in person revoking it: Custd refuses a
// server that names nobody.
func (c *AppAPIKeysClient) Revoke(ctx context.Context, organisationID, keyID, actorSubject string) error {
	envID, err := requireEnvID(c.environmentID, "api keys revoke")
	if err != nil {
		return err
	}
	return c.client.Admin.AuthProjects.RevokeEnvironmentOrgAPIKey(ctx, envID, organisationID, keyID, actorSubject, AuthProjectRequestOptions{})
}

// Verify verifies a raw customer API key.
func (c *AppAPIKeysClient) Verify(ctx context.Context, rawKey string) (*VerifyKeyResponse, error) {
	envID, err := requireEnvID(c.environmentID, "api keys verify")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.VerifyEnvironmentAPIKey(ctx, envID, VerifyKeyRequest{Key: rawKey}, AuthProjectRequestOptions{})
}

const maxCachedEntitlements = 10_000

type entitlementCacheEntry struct {
	response  EntitlementCheckResponse
	expiresAt time.Time
}

// AppEntitlementsClient manages plans, org subscriptions, and cached entitlement checks.
type AppEntitlementsClient struct {
	client        *CustdClient
	environmentID string
	now           func() time.Time
	mu            sync.Mutex
	cache         map[string]entitlementCacheEntry
}

func newAppEntitlementsClient(c *CustdClient, environmentID string) *AppEntitlementsClient {
	return &AppEntitlementsClient{
		client:        c,
		environmentID: environmentID,
		now:           time.Now,
		cache:         make(map[string]entitlementCacheEntry),
	}
}

// ListPlans lists plans configured for the environment.
func (c *AppEntitlementsClient) ListPlans(ctx context.Context) (*AppPlanListResponse, error) {
	envID, err := requireEnvID(c.environmentID, "entitlements list plans")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.ListEnvironmentPlans(ctx, envID, AuthProjectRequestOptions{})
}

// UpsertPlan creates or updates a plan in the environment.
func (c *AppEntitlementsClient) UpsertPlan(ctx context.Context, planKey string, req UpsertPlanRequest) (*AppPlan, error) {
	envID, err := requireEnvID(c.environmentID, "entitlements upsert plan")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.UpsertEnvironmentPlan(ctx, envID, planKey, req, AuthProjectRequestOptions{})
}

// DeletePlan deletes a plan in the environment.
func (c *AppEntitlementsClient) DeletePlan(ctx context.Context, planKey string) error {
	envID, err := requireEnvID(c.environmentID, "entitlements delete plan")
	if err != nil {
		return err
	}
	return c.client.Admin.AuthProjects.DeleteEnvironmentPlan(ctx, envID, planKey, AuthProjectRequestOptions{})
}

// GetOrgPlan gets an organisation's assigned plan and subscription state.
func (c *AppEntitlementsClient) GetOrgPlan(ctx context.Context, organisationID string) (*OrgPlanView, error) {
	envID, err := requireEnvID(c.environmentID, "entitlements get org plan")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.GetEnvironmentOrgPlan(ctx, envID, organisationID, AuthProjectRequestOptions{})
}

// UpsertOrgPlan assigns or updates an organisation's plan.
func (c *AppEntitlementsClient) UpsertOrgPlan(
	ctx context.Context, organisationID string, req UpsertOrgPlanRequest,
) (*OrgPlanView, error) {
	envID, err := requireEnvID(c.environmentID, "entitlements upsert org plan")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.UpsertEnvironmentOrgPlan(ctx, envID, organisationID, req, AuthProjectRequestOptions{})
}

// Check performs an uncached entitlement check against Custd.
func (c *AppEntitlementsClient) Check(
	ctx context.Context, organisationID string, req EntitlementCheckRequest,
) (*EntitlementCheckResponse, error) {
	envID, err := requireEnvID(c.environmentID, "entitlements check")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.CheckEnvironmentOrgEntitlement(ctx, envID, organisationID, req, AuthProjectRequestOptions{})
}

// CheckCached evaluates an entitlement with an in-memory cache honoring cacheTtlSeconds.
// On non-429 4xx responses (for example 401/403 revoked keys) or local validation errors, it never
// serves cached data and returns the error immediately. On transient availability failures
// (network errors, timeouts, HTTP 429 or 5xx), it returns a previously cached allow with
// reason "stale_cache_unavailable". Without one it returns the error: an expired denial says nothing
// about now. The cache holds at most 10,000 decisions.
func (c *AppEntitlementsClient) CheckCached(
	ctx context.Context, organisationID string, req EntitlementCheckRequest,
) (EntitlementCheckResponse, error) {
	if _, err := requireEnvID(c.environmentID, "entitlements check"); err != nil {
		return EntitlementCheckResponse{}, err
	}
	key := entitlementCacheKey(c.environmentID, organisationID, req)
	now := c.now()

	c.mu.Lock()
	cached, hasCached := c.cache[key]
	c.mu.Unlock()
	if hasCached && now.Before(cached.expiresAt) {
		return cached.response, nil
	}

	resp, err := c.Check(ctx, organisationID, req)
	if err != nil {
		if !isTransientEntitlementError(err) {
			c.mu.Lock()
			delete(c.cache, key)
			c.mu.Unlock()
			return EntitlementCheckResponse{}, err
		}
		if hasCached && cached.response.Allowed {
			res := cached.response
			res.Reason = "stale_cache_unavailable"
			return res, nil
		}
		return EntitlementCheckResponse{}, err
	}
	if resp == nil {
		return EntitlementCheckResponse{}, errors.New("custd: empty entitlement check response")
	}

	ttl := time.Duration(resp.CacheTTLSeconds) * time.Second
	if ttl > 0 {
		c.remember(key, entitlementCacheEntry{response: *resp, expiresAt: now.Add(ttl)}, now)
	}
	return *resp, nil
}

// remember makes room by dropping expired decisions, then the one that expires first.
func (c *AppEntitlementsClient) remember(key string, entry entitlementCacheEntry, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, replaces := c.cache[key]; !replaces && len(c.cache) >= maxCachedEntitlements {
		maps.DeleteFunc(c.cache, func(_ string, old entitlementCacheEntry) bool { return !now.Before(old.expiresAt) })
		if len(c.cache) >= maxCachedEntitlements {
			delete(c.cache, c.firstToExpire())
		}
	}
	c.cache[key] = entry
}

func (c *AppEntitlementsClient) firstToExpire() string {
	var first string
	var expiresAt time.Time
	for key, entry := range c.cache {
		if first == "" || entry.expiresAt.Before(expiresAt) {
			first, expiresAt = key, entry.expiresAt
		}
	}
	return first
}

// May returns whether an organisation is entitled to a feature using CheckCached.
func (c *AppEntitlementsClient) May(ctx context.Context, organisationID, feature string) (bool, error) {
	decision, err := c.CheckCached(ctx, organisationID, EntitlementCheckRequest{Feature: feature})
	if err != nil {
		return false, err
	}
	return decision.Allowed, nil
}

func isTransientEntitlementError(err error) bool {
	var valErr *ResponseValidationError
	if errors.As(err, &valErr) {
		return false
	}
	var reqErr *RequestError
	if errors.As(err, &reqErr) {
		return reqErr.Unavailable()
	}
	return true
}

// ClearCache drops cached entitlement decisions.
func (c *AppEntitlementsClient) ClearCache() {
	c.mu.Lock()
	clear(c.cache)
	c.mu.Unlock()
}

func entitlementCacheKey(envID, orgID string, req EntitlementCheckRequest) string {
	var usage int64
	if req.CurrentUsage != nil {
		usage = *req.CurrentUsage
	}
	var writeOp bool
	if req.WriteOperation != nil {
		writeOp = *req.WriteOperation
	}
	return fmt.Sprintf("%s|%s|%s|%s|%d|%t", envID, orgID, req.Feature, req.LimitKey, usage, writeOp)
}

// AppFeatureFlagsClient manages environment feature flags and org evaluation.
type AppFeatureFlagsClient struct {
	client        *CustdClient
	environmentID string
}

// List lists all feature flags in the environment.
func (c *AppFeatureFlagsClient) List(ctx context.Context) (*FeatureFlagListResponse, error) {
	envID, err := requireEnvID(c.environmentID, "feature flags list")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.ListEnvironmentFeatureFlags(ctx, envID, AuthProjectRequestOptions{})
}

// Upsert creates or updates a feature flag.
func (c *AppFeatureFlagsClient) Upsert(
	ctx context.Context, flagKey string, req UpsertFeatureFlagRequest,
) (*FeatureFlag, error) {
	envID, err := requireEnvID(c.environmentID, "feature flags upsert")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.UpsertEnvironmentFeatureFlag(ctx, envID, flagKey, req, AuthProjectRequestOptions{})
}

// Delete deletes a feature flag.
func (c *AppFeatureFlagsClient) Delete(ctx context.Context, flagKey string) error {
	envID, err := requireEnvID(c.environmentID, "feature flags delete")
	if err != nil {
		return err
	}
	return c.client.Admin.AuthProjects.DeleteEnvironmentFeatureFlag(ctx, envID, flagKey, AuthProjectRequestOptions{})
}

// ListForOrg evaluates all feature flags for an organisation.
func (c *AppFeatureFlagsClient) ListForOrg(ctx context.Context, organisationID string) (*OrgFeatureFlagsResponse, error) {
	envID, err := requireEnvID(c.environmentID, "feature flags list for org")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.ListEnvironmentOrgFeatureFlags(ctx, envID, organisationID, AuthProjectRequestOptions{})
}

// IsEnabled checks whether a feature flag evaluates to enabled for an organisation.
func (c *AppFeatureFlagsClient) IsEnabled(
	ctx context.Context, organisationID, flagKey string, defaultValue bool,
) (bool, error) {
	resp, err := c.ListForOrg(ctx, organisationID)
	if err != nil {
		return defaultValue, err
	}
	for _, f := range resp.Flags {
		if f.FlagKey == flagKey {
			return f.Enabled, nil
		}
	}
	return defaultValue, nil
}

// AppInboxClient exposes unified notification dispatch, in-app inbox, and preferences.
type AppInboxClient struct {
	client        *CustdClient
	environmentID string
}

// Notify dispatches a notification via Custd's unified notification centre.
func (c *AppInboxClient) Notify(ctx context.Context, req NotifyRequest) (*NotifyResult, error) {
	envID, err := requireEnvID(c.environmentID, "inbox notify")
	if err != nil {
		return nil, err
	}
	return c.client.AppNotifications.NotifyRecipient(ctx, envID, req)
}

// List lists in-app notifications for a recipient.
func (c *AppInboxClient) List(
	ctx context.Context, recipientSubject, organisationID string, unreadOnly bool, limit int64,
) (*InboxResponse, error) {
	envID, err := requireEnvID(c.environmentID, "inbox list")
	if err != nil {
		return nil, err
	}
	return c.client.AppNotifications.ListRecipientInbox(ctx, envID, recipientSubject, organisationID, unreadOnly, limit)
}

// MarkRead marks a single in-app notification read.
func (c *AppInboxClient) MarkRead(ctx context.Context, recipientSubject, notificationID string) (*MarkReadResult, error) {
	envID, err := requireEnvID(c.environmentID, "inbox mark read")
	if err != nil {
		return nil, err
	}
	return c.client.AppNotifications.MarkInboxNotificationRead(ctx, envID, recipientSubject, notificationID)
}

// MarkAllRead marks all matching inbox notifications read.
func (c *AppInboxClient) MarkAllRead(
	ctx context.Context, recipientSubject, organisationID string, req MarkAllReadRequest,
) (*MarkAllReadResult, error) {
	envID, err := requireEnvID(c.environmentID, "inbox mark all read")
	if err != nil {
		return nil, err
	}
	return c.client.AppNotifications.MarkAllInboxNotificationsRead(ctx, envID, recipientSubject, organisationID, req)
}

// GetPreferences reads a recipient's notification preferences.
func (c *AppInboxClient) GetPreferences(ctx context.Context, recipientSubject string) (*NotificationPreferences, error) {
	envID, err := requireEnvID(c.environmentID, "inbox get preferences")
	if err != nil {
		return nil, err
	}
	return c.client.AppNotifications.GetNotificationPreferences(ctx, envID, recipientSubject)
}

// UpdatePreferences updates a recipient's notification preferences.
func (c *AppInboxClient) UpdatePreferences(
	ctx context.Context, recipientSubject string, req UpdatePreferencesRequest,
) (*NotificationPreferences, error) {
	envID, err := requireEnvID(c.environmentID, "inbox update preferences")
	if err != nil {
		return nil, err
	}
	return c.client.AppNotifications.UpdateNotificationPreferences(ctx, envID, recipientSubject, req)
}

// AppWebhooksClient manages customer outbound webhooks and deliveries.
type AppWebhooksClient struct {
	client        *CustdClient
	environmentID string
}

// Create creates a customer webhook endpoint and returns its one-time signing secret.
func (c *AppWebhooksClient) Create(
	ctx context.Context, organisationID string, req CreateWebhookRequest,
) (*CreateWebhookResponse, error) {
	envID, err := requireEnvID(c.environmentID, "webhooks create")
	if err != nil {
		return nil, err
	}
	return c.client.AppNotifications.CreateCustomerWebhook(ctx, envID, organisationID, req)
}

// List lists customer webhooks for an organisation.
func (c *AppWebhooksClient) List(ctx context.Context, organisationID string) (*ListWebhooksResponse, error) {
	envID, err := requireEnvID(c.environmentID, "webhooks list")
	if err != nil {
		return nil, err
	}
	return c.client.AppNotifications.ListCustomerWebhooks(ctx, envID, organisationID)
}

// Update updates a customer webhook endpoint (and optionally rotates its signing secret).
func (c *AppWebhooksClient) Update(
	ctx context.Context, organisationID, webhookID string, req UpdateWebhookRequest,
) (*UpdateWebhookResponse, error) {
	envID, err := requireEnvID(c.environmentID, "webhooks update")
	if err != nil {
		return nil, err
	}
	return c.client.AppNotifications.UpdateCustomerWebhook(ctx, envID, organisationID, webhookID, req)
}

// Delete deletes a customer webhook endpoint.
func (c *AppWebhooksClient) Delete(ctx context.Context, organisationID, webhookID string) error {
	envID, err := requireEnvID(c.environmentID, "webhooks delete")
	if err != nil {
		return err
	}
	return c.client.AppNotifications.DeleteCustomerWebhook(ctx, envID, organisationID, webhookID)
}

// Emit emits an event to all matching customer webhooks for an organisation.
func (c *AppWebhooksClient) Emit(
	ctx context.Context, organisationID string, req EmitWebhookRequest,
) (*EmitWebhookResponse, error) {
	envID, err := requireEnvID(c.environmentID, "webhooks emit")
	if err != nil {
		return nil, err
	}
	return c.client.AppNotifications.EmitCustomerWebhookEvent(ctx, envID, organisationID, req)
}

// ListDeliveries lists recent delivery attempts for a customer webhook.
func (c *AppWebhooksClient) ListDeliveries(
	ctx context.Context, organisationID, webhookID string, limit int64,
) (*ListDeliveriesResponse, error) {
	envID, err := requireEnvID(c.environmentID, "webhooks list deliveries")
	if err != nil {
		return nil, err
	}
	return c.client.AppNotifications.ListCustomerWebhookDeliveries(ctx, envID, organisationID, webhookID, limit)
}

// ReplayDelivery replays a customer webhook delivery.
func (c *AppWebhooksClient) ReplayDelivery(
	ctx context.Context, organisationID, deliveryID string,
) (*WebhookDelivery, error) {
	envID, err := requireEnvID(c.environmentID, "webhooks replay delivery")
	if err != nil {
		return nil, err
	}
	return c.client.AppNotifications.ReplayCustomerWebhookDelivery(ctx, envID, organisationID, deliveryID)
}

// AppJobsClient manages durable background jobs.
type AppJobsClient struct {
	client        *CustdClient
	environmentID string
}

// Enqueue enqueues a durable background job.
func (c *AppJobsClient) Enqueue(ctx context.Context, req EnqueueJobRequest) (*DurableJob, error) {
	envID, err := requireEnvID(c.environmentID, "jobs enqueue")
	if err != nil {
		return nil, err
	}
	return c.client.AppNotifications.EnqueueDurableJob(ctx, envID, req)
}

// List lists durable background jobs.
func (c *AppJobsClient) List(
	ctx context.Context, status ListDurableJobsStatus, organisationID, jobKey string, limit int64,
) (*ListJobsResponse, error) {
	envID, err := requireEnvID(c.environmentID, "jobs list")
	if err != nil {
		return nil, err
	}
	return c.client.AppNotifications.ListDurableJobs(ctx, envID, status, organisationID, jobKey, limit)
}

// Get reads a durable job by ID.
func (c *AppJobsClient) Get(ctx context.Context, jobID string) (*DurableJob, error) {
	envID, err := requireEnvID(c.environmentID, "jobs get")
	if err != nil {
		return nil, err
	}
	return c.client.AppNotifications.GetDurableJob(ctx, envID, jobID)
}

// Cancel cancels a queued or running durable job.
func (c *AppJobsClient) Cancel(ctx context.Context, jobID string) (*DurableJob, error) {
	envID, err := requireEnvID(c.environmentID, "jobs cancel")
	if err != nil {
		return nil, err
	}
	return c.client.AppNotifications.CancelDurableJob(ctx, envID, jobID)
}

// Retry retries a durable job.
func (c *AppJobsClient) Retry(ctx context.Context, jobID string) (*DurableJob, error) {
	envID, err := requireEnvID(c.environmentID, "jobs retry")
	if err != nil {
		return nil, err
	}
	return c.client.AppNotifications.RetryDurableJob(ctx, envID, jobID)
}

// SigningSecret returns the secret that signs X-Custd-Job-Signature. Keep it on your server.
func (c *AppJobsClient) SigningSecret(ctx context.Context) (*SigningSecretResponse, error) {
	envID, err := requireEnvID(c.environmentID, "jobs signing secret")
	if err != nil {
		return nil, err
	}
	return c.client.AppNotifications.GetDurableJobSigningSecret(ctx, envID)
}

// RotateSigningSecret replaces the secret that signs X-Custd-Job-Signature. The old secret keeps
// signing X-Custd-Job-Signature-Previous for 24 hours, and rotating again in that time is refused
// (409) unless the request sets Force or RevokePrevious.
func (c *AppJobsClient) RotateSigningSecret(ctx context.Context, request ...RotateSigningSecretRequest) (*SigningSecretResponse, error) {
	envID, err := requireEnvID(c.environmentID, "jobs rotate signing secret")
	if err != nil {
		return nil, err
	}
	return c.client.AppNotifications.RotateDurableJobSigningSecret(ctx, envID, optional(request))
}

// AppSearchClient indexes, deletes, and queries org-scoped full-text search documents.
type AppSearchClient struct {
	client        *CustdClient
	environmentID string
}

// IndexDocuments upserts documents into an organisation's search index.
func (c *AppSearchClient) IndexDocuments(
	ctx context.Context, organisationID string, req IndexSearchDocumentsRequest,
) (*IndexSearchDocumentsResponse, error) {
	envID, err := requireEnvID(c.environmentID, "search index documents")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.IndexProcessingSearchDocuments(ctx, envID, organisationID, req, AuthProjectRequestOptions{})
}

// DeleteDocument removes one document from an organisation's search index.
func (c *AppSearchClient) DeleteDocument(ctx context.Context, organisationID, docID string) error {
	envID, err := requireEnvID(c.environmentID, "search delete document")
	if err != nil {
		return err
	}
	return c.client.Admin.AuthProjects.DeleteProcessingSearchDocument(ctx, envID, organisationID, docID, AuthProjectRequestOptions{})
}

// Query executes a permission-filtered full-text search query.
func (c *AppSearchClient) Query(
	ctx context.Context, organisationID string, req SearchQueryRequest,
) (*QueryResult, error) {
	envID, err := requireEnvID(c.environmentID, "search query")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.QueryProcessingSearch(ctx, envID, organisationID, req, AuthProjectRequestOptions{})
}

// AppImportsClient manages CSV imports and formula-safe CSV exports.
type AppImportsClient struct {
	client        *CustdClient
	environmentID string
}

// Create stages a new CSV import with preview validation.
func (c *AppImportsClient) Create(
	ctx context.Context, organisationID string, req CreateCSVImportRequest,
) (*ImportDetail, error) {
	envID, err := requireEnvID(c.environmentID, "imports create")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.CreateProcessingCSVImport(ctx, envID, organisationID, req, AuthProjectRequestOptions{})
}

// Get fetches a staged or committed CSV import and preview rows.
func (c *AppImportsClient) Get(
	ctx context.Context, organisationID, importID string, limit, offset int64, onlyErrors bool,
) (*ImportDetail, error) {
	envID, err := requireEnvID(c.environmentID, "imports get")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.GetProcessingCSVImport(ctx, envID, organisationID, importID, limit, offset, onlyErrors, AuthProjectRequestOptions{})
}

// UpdateMapping updates column mapping and revalidates rows.
func (c *AppImportsClient) UpdateMapping(
	ctx context.Context, organisationID, importID string, req UpdateCSVMappingRequest,
) (*ImportSummary, error) {
	envID, err := requireEnvID(c.environmentID, "imports update mapping")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.UpdateProcessingCSVImportMapping(ctx, envID, organisationID, importID, req, AuthProjectRequestOptions{})
}

// PatchRows patches individual CSV rows and revalidates them.
func (c *AppImportsClient) PatchRows(
	ctx context.Context, organisationID, importID string, req PatchCSVRowsRequest,
) (*ImportSummary, error) {
	envID, err := requireEnvID(c.environmentID, "imports patch rows")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.PatchProcessingCSVImportRows(ctx, envID, organisationID, importID, req, AuthProjectRequestOptions{})
}

// Commit commits a validated CSV import.
func (c *AppImportsClient) Commit(
	ctx context.Context, organisationID, importID string, req CommitCSVImportRequest,
) (*CommitResult, error) {
	envID, err := requireEnvID(c.environmentID, "imports commit")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.CommitProcessingCSVImport(ctx, envID, organisationID, importID, req, AuthProjectRequestOptions{})
}

// Undo rolls back a previously committed CSV import batch.
func (c *AppImportsClient) Undo(ctx context.Context, organisationID, importID string) (*UndoResult, error) {
	envID, err := requireEnvID(c.environmentID, "imports undo")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.UndoProcessingCSVImport(ctx, envID, organisationID, importID, AuthProjectRequestOptions{})
}

// ExportCSV exports rows as RFC-4180 CSV with optional formula neutralization.
func (c *AppImportsClient) ExportCSV(
	ctx context.Context, organisationID string, req ProcessingCSVExportRequest,
) (*ProcessingCSVExportResult, error) {
	envID, err := requireEnvID(c.environmentID, "imports export csv")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.ExportProcessingCSV(ctx, envID, organisationID, req, AuthProjectRequestOptions{})
}

// AppPDFClient manages versioned HTML-to-PDF templates and rendering.
type AppPDFClient struct {
	client        *CustdClient
	environmentID string
}

// PublishTemplate publishes a new immutable version of a PDF template.
func (c *AppPDFClient) PublishTemplate(ctx context.Context, req PublishPDFTemplateRequest) (*TemplateRecord, error) {
	envID, err := requireEnvID(c.environmentID, "pdf publish template")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.PublishProcessingPdfTemplate(ctx, envID, req, AuthProjectRequestOptions{})
}

// ListTemplates lists published PDF templates in the environment.
func (c *AppPDFClient) ListTemplates(ctx context.Context, templateKey string) (*ListPDFTemplatesResponse, error) {
	envID, err := requireEnvID(c.environmentID, "pdf list templates")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.ListProcessingPdfTemplates(ctx, envID, templateKey, AuthProjectRequestOptions{})
}

// Render renders a PDF from a published template version.
func (c *AppPDFClient) Render(ctx context.Context, req RenderPDFRequest) (*RenderPDFResponse, error) {
	envID, err := requireEnvID(c.environmentID, "pdf render")
	if err != nil {
		return nil, err
	}
	return c.client.Admin.AuthProjects.RenderProcessingPdf(ctx, envID, req, AuthProjectRequestOptions{})
}

// Problem codes the durable job calls answer with (409).
const (
	// ProblemCodeDurableJobIdempotencyConflict: an idempotency key already used in this environment for a job with other details.
	ProblemCodeDurableJobIdempotencyConflict = "durable_job_idempotency_conflict"
	// ProblemCodeDurableJobNotRetryable: a retry of a job that does not need attention.
	ProblemCodeDurableJobNotRetryable = "durable_job_not_retryable"
	// ProblemCodeDurableJobNotCancellable: a cancel of a job that is running or completed.
	ProblemCodeDurableJobNotCancellable = "durable_job_not_cancellable"
	// ProblemCodeSigningSecretRotationInProgress: a rotation within 24 hours of the last one, without force or revokePrevious.
	ProblemCodeSigningSecretRotationInProgress = "signing_secret_rotation_in_progress"
)
