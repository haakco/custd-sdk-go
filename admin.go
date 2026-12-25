package custd

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	// commandLabelHeader names the operation the caller is performing, for audit
	// attribution.
	commandLabelHeader = "X-Custd-Command"
	// clientLabelHeader names the calling program.
	clientLabelHeader = "X-Custd-Client"
)

const companySlugQueryParameter = "companySlug"

type AdminClient struct {
	Tenants                  *TenantAdminClient
	OAuthClients             *OAuthClientAdminClient
	OAuthClientAdmissions    *OAuthClientAdmissionAdminClient
	Sites                    *SiteAdminClient
	SiteDomains              *SiteDomainAdminClient
	Schemas                  *SchemaAdminClient
	Measurement              *MeasurementAdminClient
	Predictions              *PredictionAdminClient
	WorkflowTimings          *WorkflowTimingAdminClient
	Privacy                  *PrivacyAdminClient
	Retention                *RetentionAdminClient
	StorageAlerts            *StorageAlertAdminClient
	Audit                    *AuditAdminClient
	Offboarding              *OffboardingAdminClient
	ReportingPacks           *ReportingPacksAdminClient
	TenantStorage            *TenantStorageAdminClient
	SubjectExports           *SubjectExportAdminClient
	Erasures                 *PrivacyErasureAdminClient
	DataLabels               *DataLabelAdminClient
	TimePlans                *TimePlanAdminClient
	Usage                    *UsageAdminClient
	AuthProjects             *AuthProjectAdminClient
	DataScopes               *DataScopeAdminClient
	UncertaintyModels        *UncertaintyModelAdminClient
	CompanyRoles             *CompanyRoleAdminClient
	Superusers               *SuperuserAdminClient
	CampaignEmail            *CampaignEmailAdminClient
	EmailRelay               *EmailRelayAdminClient
	MCPApprovals             *MCPApprovalAdminClient
	SDKUsage                 *SDKUsageAdminClient
	AccountingEvidence       *AccountingEvidenceAdminClient
	NotificationDestinations *NotificationDestinationAdminClient
	EventTypes               *EventTypeAdminClient
	IngestClaims             *IngestClaimAdminClient
	RLS                      *RLSAdminClient
	ErrorIssues              *ErrorIssueAdminClient
	ManagedAudit             *ManagedAuditAdminClient
	ProtectedDomains         *ProtectedDomainAdminClient
	ProtectedDomainSync      *ProtectedDomainSyncClient
	Domains                  *CompanyDomainAdminClient
	DomainReleases           *DomainReleaseAdminClient
	Ingest                   *IngestAdminClient

	// Surfaces added for custdctl parity (M6.2). Each returns
	// ResponseMetadata so a caller can quote the server's request identifier.
	Impersonation     *ImpersonationAdminClient
	Webhooks          *NotificationWebhookAdminClient
	EnvironmentPolicy *EnvironmentPolicyAdminClient
	MachineAccess     *MachineAccessAdminClient
	TenantManifest    *TenantManifestAdminClient
	AdminUsers        *AdminUsersAdminClient
	System            *SystemAdminClient

	client *CustdClient
}

func newAdminClient(client *CustdClient) *AdminClient {
	admin := &AdminClient{client: client}
	admin.Tenants = &TenantAdminClient{admin: admin}
	admin.OAuthClients = &OAuthClientAdminClient{admin: admin}
	admin.OAuthClientAdmissions = &OAuthClientAdmissionAdminClient{admin: admin}
	admin.Sites = &SiteAdminClient{admin: admin}
	admin.SiteDomains = &SiteDomainAdminClient{admin: admin}
	admin.Schemas = &SchemaAdminClient{admin: admin}
	admin.Measurement = newMeasurementAdminClient(admin)
	admin.Predictions = &PredictionAdminClient{admin: admin}
	admin.WorkflowTimings = &WorkflowTimingAdminClient{admin: admin}
	admin.Privacy = &PrivacyAdminClient{admin: admin}
	admin.Retention = &RetentionAdminClient{admin: admin}
	admin.StorageAlerts = &StorageAlertAdminClient{admin: admin}
	admin.Audit = &AuditAdminClient{admin: admin}
	admin.Offboarding = &OffboardingAdminClient{admin: admin}
	admin.ReportingPacks = &ReportingPacksAdminClient{admin: admin}
	admin.TenantStorage = &TenantStorageAdminClient{admin: admin}
	admin.SubjectExports = &SubjectExportAdminClient{admin: admin}
	admin.Erasures = &PrivacyErasureAdminClient{admin: admin}
	admin.DataLabels = &DataLabelAdminClient{admin: admin}
	admin.TimePlans = &TimePlanAdminClient{admin: admin}
	admin.Usage = &UsageAdminClient{admin: admin}
	admin.AuthProjects = &AuthProjectAdminClient{admin: admin}
	admin.DataScopes = newDataScopeAdminClient(admin)
	admin.UncertaintyModels = &UncertaintyModelAdminClient{admin: admin}
	admin.CompanyRoles = &CompanyRoleAdminClient{admin: admin}
	admin.Superusers = &SuperuserAdminClient{admin: admin}
	admin.CampaignEmail = &CampaignEmailAdminClient{admin: admin}
	admin.EmailRelay = &EmailRelayAdminClient{admin: admin}
	admin.MCPApprovals = &MCPApprovalAdminClient{admin: admin}
	admin.SDKUsage = &SDKUsageAdminClient{admin: admin}
	admin.AccountingEvidence = &AccountingEvidenceAdminClient{admin: admin}
	admin.NotificationDestinations = &NotificationDestinationAdminClient{admin: admin}
	admin.EventTypes = &EventTypeAdminClient{admin: admin}
	admin.IngestClaims = &IngestClaimAdminClient{admin: admin}
	admin.RLS = &RLSAdminClient{admin: admin}
	admin.ErrorIssues = &ErrorIssueAdminClient{admin: admin}
	admin.ManagedAudit = &ManagedAuditAdminClient{admin: admin}
	admin.ProtectedDomains = &ProtectedDomainAdminClient{admin: admin}
	admin.ProtectedDomainSync = &ProtectedDomainSyncClient{admin: admin}
	admin.Domains = &CompanyDomainAdminClient{admin: admin}
	admin.DomainReleases = &DomainReleaseAdminClient{admin: admin}
	admin.Ingest = &IngestAdminClient{admin: admin}
	admin.Impersonation = &ImpersonationAdminClient{admin: admin}
	admin.Webhooks = &NotificationWebhookAdminClient{admin: admin}
	admin.EnvironmentPolicy = &EnvironmentPolicyAdminClient{admin: admin}
	admin.MachineAccess = &MachineAccessAdminClient{admin: admin}
	admin.TenantManifest = &TenantManifestAdminClient{admin: admin}
	admin.AdminUsers = &AdminUsersAdminClient{admin: admin}
	admin.System = &SystemAdminClient{admin: admin}
	return admin
}

// OAuthClientRequestOptions carries the retry identity a mutating OAuth client route
// requires. Custd makes creation and secret rotation retry-safe per Idempotency-Key, so an
// empty key is refused by the server rather than defaulted.
type OAuthClientRequestOptions struct {
	IdempotencyKey string
}

// headers states the retry identity so a repeated call is recognised rather than
// duplicating the mutation.
func (o OAuthClientRequestOptions) headers() map[string]string {
	return map[string]string{idempotencyKeyHeader: strings.TrimSpace(o.IdempotencyKey)}
}

// SchemaAuditTenantNotFoundCode is the problem code a 404 from Audit carries when no tenant has
// the named slug.
const SchemaAuditTenantNotFoundCode = "schema_audit_tenant_not_found"

// SchemaAuditTenantSlugRequiredCode is the problem code a 400 from Audit carries when the request
// names no tenant slug.
const SchemaAuditTenantSlugRequiredCode = "schema_audit_tenant_slug_required"

// ResponseMetadata carries the server-side identifiers for one call. RequestID
// is the value a client quotes in a support request; it is empty when the
// server did not answer at all.
type ResponseMetadata struct {
	RequestID string
}

// requestIDHeader is the response header carrying the server's request
// identifier.
const requestIDHeader = "X-Request-Id"

// encodeRequestBody is the JSON body for payload, empty when there is none. surface names the
// request in an encoding error.
func encodeRequestBody(payload any, surface string) ([]byte, error) {
	if payload == nil {
		return nil, nil
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("custd: marshal %s request: %w", surface, err)
	}
	return body, nil
}

func decodeAdminResponse(body []byte, out any) error {
	if out == nil || len(body) == 0 {
		return nil
	}
	if err := unmarshalResponse(body, out); err != nil {
		return fmt.Errorf("custd: decode admin response: %w", err)
	}
	return nil
}
