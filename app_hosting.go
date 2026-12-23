package custd

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// AppHostingClient manages a project environment's server-side app: its declaration (an app
// server built from a GitHub repository, with an optional PostgreSQL database and private bucket),
// deploys, removal, read-back, and the Custd GitHub App connection.
type AppHostingClient struct {
	client *CustdClient
}

// Problem codes app hosting answers with, beyond the generic ones.
const (
	// ProblemCodeRemovalNotConfirmed refuses a removal whose confirmation does not name the
	// project environment it removes; nothing was removed.
	ProblemCodeRemovalNotConfirmed = "removal_not_confirmed"
	// ProblemCodeEnvironmentLimitReached refuses a first declaration past the company's limit.
	ProblemCodeEnvironmentLimitReached = "environment_limit_reached"
	// ProblemCodeInvalidLimit refuses an environment limit outside 0 to 100.
	ProblemCodeInvalidLimit = "invalid_limit"
	// ProblemCodeNoDatabase refuses an export of an app that has no database.
	ProblemCodeNoDatabase = "no_database"
	// ProblemCodeDatabaseExportRefused is Hosting's refusal of an export or download, in its words.
	ProblemCodeDatabaseExportRefused = "database_export_refused"
	// ProblemCodeDatabaseExportNotFound answers a download of an export the app does not have.
	ProblemCodeDatabaseExportNotFound = "database_export_not_found"
	// ProblemCodeLogHistoryRangeTooLong refuses a log-history window longer than six hours.
	ProblemCodeLogHistoryRangeTooLong = "log_history_range_too_long"
	// ProblemCodeLogHistoryTooOld refuses a log-history window older than 30 days.
	ProblemCodeLogHistoryTooOld = "log_history_too_old"
	// ProblemCodeInvalidLogHistoryRange refuses malformed start, end or limit parameters.
	ProblemCodeInvalidLogHistoryRange = "invalid_log_history_range"
	// ProblemCodeDatabaseRestoreNotConfirmed refuses a restore without confirm: true.
	ProblemCodeDatabaseRestoreNotConfirmed = "database_restore_not_confirmed"
	// ProblemCodeDatabaseRestoreRefused is Hosting's refusal of a restore, in its words.
	ProblemCodeDatabaseRestoreRefused = "database_restore_refused"
	// ProblemCodeDatabaseRestoreNotFound answers a read of a restore the app does not have.
	ProblemCodeDatabaseRestoreNotFound = "database_restore_not_found"
	// ProblemCodeNotProvisioned refuses schedule calls before the environment has been provisioned.
	ProblemCodeNotProvisioned = "not_provisioned"
	// ProblemCodeInvalidScheduleKey refuses a malformed scheduled job key.
	ProblemCodeInvalidScheduleKey = "invalid_schedule_key"
	// ProblemCodeInvalidScheduleRun refuses a malformed scheduled job run name.
	ProblemCodeInvalidScheduleRun = "invalid_schedule_run"
	// ProblemCodeHostingConflict answers when an active conflicting run prevents queuing a run.
	ProblemCodeHostingConflict = "hosting_conflict"
	// ProblemCodeNotPerOrgDatabase refuses org-database calls when database.perOrganisation is false.
	ProblemCodeNotPerOrgDatabase = "not_per_organisation_database"
	// ProblemCodeOrgDBNotReady refuses operations before the organisation database is provisioned.
	ProblemCodeOrgDBNotReady = "org_database_not_ready"
	// ProblemCodeConfirmRequired refuses destructive org-database requests without confirm: true.
	ProblemCodeConfirmRequired = "confirm_required"
	// ProblemCodeBucketNotDeclared refuses bucket operations when the environment has no bucket.
	ProblemCodeBucketNotDeclared = "bucket_not_declared"
	// ProblemCodeBucketRestoreNotConfirmed refuses a bucket object restore without confirm: true.
	ProblemCodeBucketRestoreNotConfirmed = "bucket_restore_not_confirmed"
	// ProblemCodeInvalidBucketRestoreRequest refuses a bucket object restore missing key or versionId.
	ProblemCodeInvalidBucketRestoreRequest = "invalid_bucket_restore_request"
	// ProblemCodeBucketObjectNotFound answers when the named object or version does not exist.
	ProblemCodeBucketObjectNotFound = "bucket_object_not_found"
	// ProblemCodeInvalidBucketVersionQuery refuses malformed bucket version listing parameters.
	ProblemCodeInvalidBucketVersionQuery = "invalid_bucket_version_query"
	// ProblemCodeBucketOperationRefused is Hosting's refusal of a bucket object operation.
	ProblemCodeBucketOperationRefused = "bucket_operation_refused"
)

// AppHostingEnvironment addresses one company's project environment.
type AppHostingEnvironment struct {
	CompanySlug            string
	ProjectEnvironmentUUID string
}

// AppHostingDeclaration is what the environment's server-side app needs. A nil Database or Bucket
// is not provisioned.
type AppHostingDeclaration struct {
	Database *AppHostingDatabase       `json:"database,omitempty"`
	Bucket   *AppHostingBucket         `json:"bucket,omitempty"`
	Storage  []AppHostingStorageVolume `json:"storage,omitempty"`
	Server   AppHostingServer          `json:"server"`
}

// AppHostingStorageVolume declares one managed NVMe volume mounted under /data/*.
type AppHostingStorageVolume struct {
	Key       string `json:"key"`
	MountPath string `json:"mountPath"`
	SizeMib   int    `json:"sizeMib"`
}

// AppHostingServer is the app server. RepositorySelectionUUID comes from SelectRepository. Runtime
// is dotnet, go, laravel, node, python, ruby or rust. BuildCommand builds the server in SourceRoot;
// a compiled runtime's build must write the executable RunCommand names. RunCommand starts the
// server, run in SourceRoot, the repository directory the build runs in (empty for its root).
// SystemPackages are up to 16 unique operating system package names the build installs. Secrets
// name environment values whose values are written with SetSecret; the server starts once every one
// has a value. DATABASE_URL, the S3_* names and CUSTD_* names are reserved and may not appear in
// Env or Secrets. Routes are up to 16 path prefixes on the app's own domain proxied to the server,
// such as "/api/" for SPA + API or "/" for full SSR; empty means "/api/" with a static release and
// "/" without one. Custd-owned paths (/.well-known/custd.json, /downloads/, /cards/) stay Custd's.
type AppHostingServer struct {
	RepositorySelectionUUID string                    `json:"repositorySelectionUuid"`
	SourceRoot              string                    `json:"sourceRoot,omitempty"`
	SourceExclude           []string                  `json:"sourceExclude,omitempty"`
	BuildCommand            []string                  `json:"buildCommand,omitempty"`
	RunCommand              []string                  `json:"runCommand"`
	Runtime                 string                    `json:"runtime"`
	RuntimeVersion          string                    `json:"runtimeVersion,omitempty"`
	PackageSize             string                    `json:"packageSize,omitempty"`
	ExtraStorageGib         int                       `json:"extraStorageGib,omitempty"`
	SystemPackages          []string                  `json:"systemPackages,omitempty"`
	HealthPath              string                    `json:"healthPath"`
	Env                     []AppHostingEnvVar        `json:"env,omitempty"`
	Secrets                 []AppHostingSecretEnv     `json:"secrets,omitempty"`
	Schedules               []AppHostingSchedule      `json:"schedules,omitempty"`
	Resources               AppHostingServerResources `json:"resources"`
	Port                    int                       `json:"port"`
	Routes                  []string                  `json:"routes,omitempty"`
}

// AppHostingSchedule is a named recurring job run from the app's release bundle.
type AppHostingSchedule struct {
	Key            string   `json:"key"`
	Command        []string `json:"command"`
	Cron           string   `json:"cron"`
	Timezone       string   `json:"timezone,omitempty"`
	TimeoutSeconds int64    `json:"timeoutSeconds,omitempty"`
}

// AppHostingSecretEnv names one secret environment value. The declaration holds only its name.
type AppHostingSecretEnv struct {
	Name string `json:"name"`
}

// AppHostingSecretValue is one declared secret's value. It is written once and never returned.
type AppHostingSecretValue struct {
	Value string `json:"value"`
}

// AppHostingServerResources are CPU and memory requests and limits. A zero limit means none.
type AppHostingServerResources struct {
	CPURequestMillicores int `json:"cpuRequestMillicores"`
	CPULimitMillicores   int `json:"cpuLimitMillicores,omitempty"`
	MemoryRequestMib     int `json:"memoryRequestMib"`
	MemoryLimitMib       int `json:"memoryLimitMib,omitempty"`
}

// AppHostingEnvVar is one public (non-secret) environment value.
type AppHostingEnvVar struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// AppHostingDatabase is the app's PostgreSQL database. MigrationCommand runs once per release
// before it serves; a failed run keeps the previous release serving. StorageGib is the database
// server's data disk in whole GiB (1-1024); nil omits it and the server uses its default of 2.
type AppHostingDatabase struct {
	Engine           string   `json:"engine"`
	Extensions       []string `json:"extensions,omitempty"`
	MigrationCommand []string `json:"migrationCommand,omitempty"`
	PerOrganisation  bool     `json:"perOrganisation,omitempty"`
	StorageGib       *int     `json:"storageGib,omitempty"`
}

// AppHostingBucket versioning modes and status states.
const (
	AppHostingBucketVersioningOff       = "off"
	AppHostingBucketVersioningEnabled   = "enabled"
	AppHostingBucketVersioningSuspended = "suspended"

	AppHostingBucketVersioningStateNotConfigured = "not_configured"
	AppHostingBucketVersioningStatePending       = "pending"
	AppHostingBucketVersioningStateApplied       = "applied"
	AppHostingBucketVersioningStateDegraded      = "degraded"
	AppHostingBucketVersioningStateRefused       = "refused"
)

// AppHostingBucket is the environment's private bucket, sized in GiB, with optional object
// versioning and noncurrent version retention (1..365 days).
type AppHostingBucket struct {
	Versioning              string `json:"versioning,omitempty"`
	PackageGib              int    `json:"packageGib"`
	NoncurrentRetentionDays int    `json:"noncurrentRetentionDays,omitempty"`
}

// AppHostingDeclarationResponse is the recorded declaration revision.
type AppHostingDeclarationResponse struct {
	Declaration AppHostingDeclaration `json:"declaration"`
	Revision    int                   `json:"revision"`
}

// AppHostingStatus is the app's one state with its reason, and what is declared, applied and deployed.
// State is provisioning, applying, ready, failed, removing or removed.
type AppHostingStatus struct {
	NextAttemptAt   *time.Time `json:"nextAttemptAt,omitempty"`
	ObservedAt      *time.Time `json:"observedAt,omitempty"`
	State           string     `json:"state"`
	ReasonCode      string     `json:"reasonCode,omitempty"`
	ReasonDetail    string     `json:"reasonDetail,omitempty"`
	SourceCommitSHA string     `json:"sourceCommitSha,omitempty"`
	// Removal is the removal's receipt, once Hosting has accepted it; nil before then.
	Removal          *AppHostingRemovalReceipt `json:"removal,omitempty"`
	DeclaredRevision int                       `json:"declaredRevision"`
	AppliedRevision  int                       `json:"appliedRevision"`
	Attempts         int                       `json:"attempts"`
	DeployPending    bool                      `json:"deployPending"`
	RemovalRequested bool                      `json:"removalRequested"`
	Running          bool                      `json:"running"`
}

// AppHostingRemovalReceipt is what a removal's caller keeps: a Reference to quote, when deleting
// the environment was approved, and until when backups can still restore the data. After
// DataRecoverableUntil nothing of the app's data remains.
type AppHostingRemovalReceipt struct {
	DeletionApprovedAt   *time.Time `json:"deletionApprovedAt,omitempty"`
	DataRecoverableUntil *time.Time `json:"dataRecoverableUntil,omitempty"`
	Reference            string     `json:"reference"`
}

// AppHostingEnvironmentLimitRequest is a platform operator's new limit for a company, 0 to 100.
type AppHostingEnvironmentLimitRequest struct {
	Limit int `json:"limit"`
}

// AppHostingExtraStorage describes optional extra storage step and max limits.
type AppHostingExtraStorage struct {
	BlockGB int `json:"blockGb"`
	MaxGib  int `json:"maxGib"`
	StepGib int `json:"stepGib"`
}

// AppHostingPackage describes one selectable hosting package size.
type AppHostingPackage struct {
	AppFilesFloorGib int    `json:"appFilesFloorGib"`
	CPUMillicores    int    `json:"cpuMillicores"`
	MemoryMib        int    `json:"memoryMib"`
	Size             string `json:"size"`
	StorageGib       int    `json:"storageGib"`
}

// AppHostingEnvironmentLimit is how many server-side app environments the company may hold and
// holds. Only a platform operator sees HostingPool, or HostingPoolDetail when it could not be read.
type AppHostingEnvironmentLimit struct {
	ExtraStorage      *AppHostingExtraStorage `json:"extraStorage,omitempty"`
	HostingPool       *AppHostingPool         `json:"hostingPool,omitempty"`
	HostingPoolDetail string                  `json:"hostingPoolDetail,omitempty"`
	Limit             int                     `json:"limit"`
	Packages          []AppHostingPackage     `json:"packages,omitempty"`
	Used              int                     `json:"used"`
}

// AppHostingPool is Custd's Hosting capacity in units and what is left after every live
// environment's slice. Each is nil when Hosting records no pool.
type AppHostingPool struct {
	Units     *int                  `json:"units"`
	Total     *AppHostingPoolBudget `json:"total"`
	Remaining *AppHostingPoolBudget `json:"remaining"`
}

// AppHostingPoolBudget is one pool budget. A remaining dimension is negative when more is held
// than the recorded pool.
type AppHostingPoolBudget struct {
	CPURequestMillicores int `json:"cpuRequestMillicores"`
	MemoryRequestMib     int `json:"memoryRequestMib"`
	StorageLimitMib      int `json:"storageLimitMib"`
}

// AppHostingDatabaseExport is one export of the app's database: a dump the owner downloads before
// ExpiresAt. ID is what DownloadDatabaseExport names.
type AppHostingDatabaseExport struct {
	RequestedAt   *time.Time `json:"requestedAt,omitempty"`
	CompletedAt   *time.Time `json:"completedAt,omitempty"`
	ExpiresAt     *time.Time `json:"expiresAt,omitempty"`
	CapturedAt    *time.Time `json:"capturedAt,omitempty"`
	SizeBytes     *int64     `json:"sizeBytes,omitempty"`
	FailureReason string     `json:"failureReason,omitempty"`
	SourceLabel   string     `json:"sourceLabel,omitempty"`
	ID            string     `json:"id"`
	Status        string     `json:"status"`
	Format        string     `json:"format"`
	RestoreTool   string     `json:"restoreTool"`
	Downloadable  bool       `json:"downloadable"`
	Restorable    bool       `json:"restorable"`
}

// AppHostingDatabaseExportList is the app's exports, newest first.
type AppHostingDatabaseExportList struct {
	Exports []AppHostingDatabaseExport `json:"exports"`
}

// AppHostingDatabaseExportDownload is a short-lived link to one export file. The link hands over
// every row of the database: keep it out of logs.
type AppHostingDatabaseExportDownload struct {
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
	URL         string     `json:"url"`
	FileName    string     `json:"fileName"`
	RestoreTool string     `json:"restoreTool"`
}

// AppHostingLogs are the app's recent container output. Readable is false, with Detail, when the
// output cannot be read yet.
type AppHostingLogs struct {
	Detail   string               `json:"detail,omitempty"`
	Entries  []AppHostingLogEntry `json:"entries"`
	Readable bool                 `json:"readable"`
}

// AppHostingLogEntry is one container's recent lines.
type AppHostingLogEntry struct {
	Container string   `json:"container"`
	Lines     []string `json:"lines"`
}

// AppHostingResourceStatus is the environment's database and bucket, without credentials.
type AppHostingResourceStatus struct {
	Databases []AppHostingDatabaseStatus `json:"databases"`
	Buckets   []AppHostingBucketStatus   `json:"buckets"`
}

// AppHostingDatabaseBackup is the database's backup state.
type AppHostingDatabaseBackup struct {
	LastSuccessAt *time.Time `json:"lastSuccessAt,omitempty"`
	State         string     `json:"state"`
	Detail        string     `json:"detail,omitempty"`
}

// AppHostingDatabaseStatus is one database.
type AppHostingDatabaseStatus struct {
	Backup            *AppHostingDatabaseBackup `json:"backup,omitempty"`
	RetirementFailure *string                   `json:"retirementFailure,omitempty"`
	Name              string                    `json:"name"`
	Engine            string                    `json:"engine"`
	RetirementStatus  string                    `json:"retirementStatus,omitempty"`
	Extensions        []string                  `json:"extensions"`
}

// AppHostingBucketVersioningStatus is one bucket's declared and applied object versioning state.
type AppHostingBucketVersioningStatus struct {
	AppliedAt               *time.Time `json:"appliedAt,omitempty"`
	NoncurrentRetentionDays *int       `json:"noncurrentRetentionDays,omitempty"`
	AppliedRetentionDays    *int       `json:"appliedRetentionDays,omitempty"`
	AppliedMode             string     `json:"appliedMode,omitempty"`
	Error                   string     `json:"error,omitempty"`
	Mode                    string     `json:"mode"`
	State                   string     `json:"state"`
}

// AppHostingBucketStatus is one bucket's state and usage.
type AppHostingBucketStatus struct {
	UsedBytes     *int64                            `json:"usedBytes,omitempty"`
	Versioning    *AppHostingBucketVersioningStatus `json:"versioning,omitempty"`
	Name          string                            `json:"name"`
	Status        string                            `json:"status"`
	StatusMessage string                            `json:"statusMessage,omitempty"`
	CapacityBytes int64                             `json:"capacityBytes"`
	UsageStale    bool                              `json:"usageStale"`
}

// AppHostingGitHubConnect is the Custd GitHub App install URL to open in a browser, and its expiry.
// AuthorizeURL, when present, connects an installation that already exists.
type AppHostingGitHubConnect struct {
	ExpiresAt    time.Time `json:"expiresAt"`
	InstallURL   string    `json:"installUrl"`
	AuthorizeURL string    `json:"authorizeUrl,omitempty"`
}

// AppHostingGitHubCallbackRequest is what GitHub's redirect gave the callback page. InstallationID
// is zero when the redirect named no installation.
type AppHostingGitHubCallbackRequest struct {
	State          string `json:"state"`
	Code           string `json:"code"`
	InstallationID int64  `json:"installationId,omitempty"`
}

// AppHostingGitHubCallback is the verified installation and the repositories the company may select.
// Installations, when present, lists each installation the callback connected.
type AppHostingGitHubCallback struct {
	AccountLogin   string                                 `json:"accountLogin"`
	Repositories   []AppHostingGitHubRepository           `json:"repositories"`
	Installations  []AppHostingGitHubCallbackInstallation `json:"installations,omitempty"`
	InstallationID int64                                  `json:"installationId"`
}

// AppHostingGitHubCallbackInstallation is one connected installation and its selectable
// repositories.
type AppHostingGitHubCallbackInstallation struct {
	AccountLogin   string                       `json:"accountLogin"`
	Repositories   []AppHostingGitHubRepository `json:"repositories"`
	InstallationID int64                        `json:"installationId"`
}

// AppHostingGitHubRepository is one repository the installer and the installation can both access.
type AppHostingGitHubRepository struct {
	FullName      string `json:"fullName"`
	DefaultBranch string `json:"defaultBranch"`
	ID            int64  `json:"id"`
	Private       bool   `json:"private"`
}

// AppHostingGitHubRepositoryRequest selects one repository of a connected installation.
type AppHostingGitHubRepositoryRequest struct {
	InstallationID int64 `json:"installationId"`
	RepositoryID   int64 `json:"repositoryId"`
}

// AppHostingGitHubRepositorySelection is the environment's selected repository. Status is active,
// suspended or removed.
type AppHostingGitHubRepositorySelection struct {
	RepositorySelectionUUID string `json:"repositorySelectionUuid"`
	RepositoryFullName      string `json:"repositoryFullName"`
	Status                  string `json:"status"`
	InstallationID          int64  `json:"installationId"`
	RepositoryID            int64  `json:"repositoryId"`
}

// AppHostingSelectedRepository is the environment's repository: Connected is false, with no
// Repository, until one is selected.
type AppHostingSelectedRepository struct {
	Repository *AppHostingGitHubRepositorySelection `json:"repository,omitempty"`
	Connected  bool                                 `json:"connected"`
}

// AppHostingEnvironmentList is the company's server-side apps, ordered by project environment UUID.
type AppHostingEnvironmentList struct {
	Environments []AppHostingEnvironmentSummary `json:"environments"`
}

// AppHostingEnvironmentSummary is one project environment's app at a glance.
type AppHostingEnvironmentSummary struct {
	ObservedAt             *time.Time `json:"observedAt,omitempty"`
	ProjectEnvironmentUUID string     `json:"projectEnvironmentUuid"`
	State                  string     `json:"state"`
	ReasonCode             string     `json:"reasonCode,omitempty"`
	DeclaredRevision       int        `json:"declaredRevision"`
	AppliedRevision        int        `json:"appliedRevision"`
	DeployPending          bool       `json:"deployPending"`
	RemovalRequested       bool       `json:"removalRequested"`
	Running                bool       `json:"running"`
}

// AppHostingGitHubConnection is the company's GitHub connection: whether the Custd GitHub App is
// configured, and each installation with the repositories its installer was shown.
type AppHostingGitHubConnection struct {
	Installations []AppHostingGitHubInstallation `json:"installations"`
	Configured    bool                           `json:"configured"`
}

// AppHostingGitHubInstallation is one live installation. Status is active, suspended or removed.
type AppHostingGitHubInstallation struct {
	Status         string                            `json:"status"`
	AccountLogin   string                            `json:"accountLogin"`
	Repositories   []AppHostingGitHubShownRepository `json:"repositories"`
	InstallationID int64                             `json:"installationId"`
}

// AppHostingGitHubShownRepository is one repository the installer was shown.
type AppHostingGitHubShownRepository struct {
	FullName string `json:"fullName"`
	ID       int64  `json:"id"`
}

// List reads the company's server-side apps.
func (h *AppHostingClient) List(ctx context.Context, companySlug string) (*AppHostingEnvironmentList, error) {
	company := strings.TrimSpace(companySlug)
	if company == "" {
		return nil, validationErrorf("custd: app hosting needs a company slug")
	}
	return appHostingCall[AppHostingEnvironmentList](ctx, h, http.MethodGet, appHostingCompanyPath(company), nil)
}

// GitHub reads the company's GitHub connection, so a client without a browser callback can select
// a repository.
func (h *AppHostingClient) GitHub(ctx context.Context, env AppHostingEnvironment) (*AppHostingGitHubConnection, error) {
	return appHostingRequest[AppHostingGitHubConnection](ctx, h, http.MethodGet, env, "/github", nil)
}

// Declaration reads the latest declared revision.
func (h *AppHostingClient) Declaration(ctx context.Context, env AppHostingEnvironment) (*AppHostingDeclarationResponse, error) {
	return appHostingRequest[AppHostingDeclarationResponse](ctx, h, http.MethodGet, env, "/declaration", nil)
}

// Repository reads the environment's selected repository.
func (h *AppHostingClient) Repository(ctx context.Context, env AppHostingEnvironment) (*AppHostingSelectedRepository, error) {
	return appHostingRequest[AppHostingSelectedRepository](ctx, h, http.MethodGet, env, "/github/repository", nil)
}

// Declare records the environment's declaration; an identical declaration returns its revision.
func (h *AppHostingClient) Declare(ctx context.Context, env AppHostingEnvironment, declaration *AppHostingDeclaration) (*AppHostingDeclarationResponse, error) {
	return appHostingRequest[AppHostingDeclarationResponse](ctx, h, http.MethodPut, env, "/declaration", declaration)
}

// SetSecret writes the value of a secret the latest declaration names. The value goes to the app's
// secret store and no call returns it. It is accepted once the app's status is secrets_required or
// it runs its latest declaration.
func (h *AppHostingClient) SetSecret(ctx context.Context, env AppHostingEnvironment, name, value string) error {
	secret := strings.TrimSpace(name)
	if secret == "" {
		return validationErrorf("custd: app hosting secret needs a name")
	}
	path, err := appHostingPath(env)
	if err != nil {
		return err
	}
	_, err = appHostingSend(ctx, h, http.MethodPut, path+"/secrets/"+url.PathEscape(secret), AppHostingSecretValue{Value: value})
	return err
}

// GiveServerCredential issues the app's server a new Custd credential and writes it into the
// server's reserved CUSTD_* secrets; it is never returned. Calling it again rotates the credential.
func (h *AppHostingClient) GiveServerCredential(ctx context.Context, env AppHostingEnvironment) error {
	path, err := appHostingPath(env)
	if err != nil {
		return err
	}
	_, err = appHostingSend(ctx, h, http.MethodPost, path+"/server-credential", nil)
	return err
}

// Deploy schedules a build of the selected repository's default branch.
func (h *AppHostingClient) Deploy(ctx context.Context, env AppHostingEnvironment) (*AppHostingStatus, error) {
	return appHostingRequest[AppHostingStatus](ctx, h, http.MethodPost, env, "/deploys", nil)
}

// Remove schedules removal of the app server, database and bucket. confirm must name the project
// environment's UUID again, so a caller names what it removes; app-delivery refuses any other
// value with ProblemCodeRemovalNotConfirmed. The receipt arrives on a later Status once Hosting
// accepts the removal.
func (h *AppHostingClient) Remove(ctx context.Context, env AppHostingEnvironment, confirm string) (*AppHostingStatus, error) {
	confirmation := strings.TrimSpace(confirm)
	if confirmation == "" {
		return nil, validationErrorf("custd: app hosting removal needs the project environment UUID as its confirmation")
	}
	return appHostingRequest[AppHostingStatus](ctx, h, http.MethodDelete, env, "?confirm="+url.QueryEscape(confirmation), nil)
}

// EnvironmentLimit reads how many server-side app environments the company may hold and holds.
func (h *AppHostingClient) EnvironmentLimit(ctx context.Context, companySlug string) (*AppHostingEnvironmentLimit, error) {
	path, err := appHostingLimitPath(companySlug)
	if err != nil {
		return nil, err
	}
	return appHostingCall[AppHostingEnvironmentLimit](ctx, h, http.MethodGet, path, nil)
}

// SetEnvironmentLimit changes the company's limit. Only a Custd platform operator may.
func (h *AppHostingClient) SetEnvironmentLimit(ctx context.Context, companySlug string, request AppHostingEnvironmentLimitRequest) (*AppHostingEnvironmentLimit, error) {
	path, err := appHostingLimitPath(companySlug)
	if err != nil {
		return nil, err
	}
	return appHostingCall[AppHostingEnvironmentLimit](ctx, h, http.MethodPut, path, request)
}

// AppHostingDatabaseBackupSource is one retained native database capture that can be prepared for
// restore.
type AppHostingDatabaseBackupSource struct {
	CapturedAt  *time.Time `json:"capturedAt,omitempty"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
	ID          string     `json:"id"`
	Label       string     `json:"label"`
	Format      string     `json:"format"`
	RestoreTool string     `json:"restoreTool"`
	ScopeLabel  string     `json:"scopeLabel"`
}

// AppHostingDatabaseBackupSourceList is the app's discovered native backups and the state of that
// discovery.
type AppHostingDatabaseBackupSourceList struct {
	Status        string                           `json:"status"`
	FailureReason string                           `json:"failureReason,omitempty"`
	Sources       []AppHostingDatabaseBackupSource `json:"sources"`
}

// DatabaseBackupSources lists the app's discovered native database backups.
func (h *AppHostingClient) DatabaseBackupSources(
	ctx context.Context, env AppHostingEnvironment,
) (*AppHostingDatabaseBackupSourceList, error) {
	return appHostingRequest[AppHostingDatabaseBackupSourceList](
		ctx, h, http.MethodGet, env, "/database-backup-sources", nil,
	)
}

// RefreshDatabaseBackupSources discovers the app's native database backups again.
func (h *AppHostingClient) RefreshDatabaseBackupSources(
	ctx context.Context, env AppHostingEnvironment,
) (*AppHostingDatabaseBackupSourceList, error) {
	return appHostingRequest[AppHostingDatabaseBackupSourceList](
		ctx, h, http.MethodPost, env, "/database-backup-sources/refresh", nil,
	)
}

// AppHostingDatabaseExportRequest selects what an export is made from. The zero value dumps the
// app's live database; SourceID names a native backup from DatabaseBackupSources.
type AppHostingDatabaseExportRequest struct {
	SourceID string `json:"sourceId,omitempty"`
}

// RequestDatabaseExport asks for an export of the app's live database, as the owner does before
// removal, or of one native backup when req names a source.
func (h *AppHostingClient) RequestDatabaseExport(
	ctx context.Context, env AppHostingEnvironment, req AppHostingDatabaseExportRequest,
) (*AppHostingDatabaseExport, error) {
	var payload any
	if req.SourceID != "" {
		payload = req
	}
	return appHostingRequest[AppHostingDatabaseExport](ctx, h, http.MethodPost, env, "/database-exports", payload)
}

// DatabaseExports lists the app's database exports, without links.
func (h *AppHostingClient) DatabaseExports(ctx context.Context, env AppHostingEnvironment) (*AppHostingDatabaseExportList, error) {
	return appHostingRequest[AppHostingDatabaseExportList](ctx, h, http.MethodGet, env, "/database-exports", nil)
}

// DownloadDatabaseExport takes a short-lived link to one finished export.
func (h *AppHostingClient) DownloadDatabaseExport(ctx context.Context, env AppHostingEnvironment, exportID string) (*AppHostingDatabaseExportDownload, error) {
	export := strings.TrimSpace(exportID)
	if export == "" {
		return nil, validationErrorf("custd: app hosting export download needs an export id")
	}
	return appHostingRequest[AppHostingDatabaseExportDownload](ctx, h, http.MethodPost, env, "/database-exports/"+url.PathEscape(export)+"/download", nil)
}

// Status reads the app's state.
func (h *AppHostingClient) Status(ctx context.Context, env AppHostingEnvironment) (*AppHostingStatus, error) {
	return appHostingRequest[AppHostingStatus](ctx, h, http.MethodGet, env, "/status", nil)
}

// Logs reads the app's recent container output.
func (h *AppHostingClient) Logs(ctx context.Context, env AppHostingEnvironment) (*AppHostingLogs, error) {
	return appHostingRequest[AppHostingLogs](ctx, h, http.MethodGet, env, "/logs", nil)
}

// Resources reads the environment's database and bucket.
func (h *AppHostingClient) Resources(ctx context.Context, env AppHostingEnvironment) (*AppHostingResourceStatus, error) {
	return appHostingRequest[AppHostingResourceStatus](ctx, h, http.MethodGet, env, "/resources", nil)
}

// ConnectGitHub starts connecting GitHub and returns the install URL to open in a browser.
func (h *AppHostingClient) ConnectGitHub(ctx context.Context, env AppHostingEnvironment) (*AppHostingGitHubConnect, error) {
	return appHostingRequest[AppHostingGitHubConnect](ctx, h, http.MethodPost, env, "/github/connect", nil)
}

// CompleteGitHub finishes a connection the same principal started, with what GitHub's redirect gave.
func (h *AppHostingClient) CompleteGitHub(ctx context.Context, env AppHostingEnvironment, request AppHostingGitHubCallbackRequest) (*AppHostingGitHubCallback, error) {
	return appHostingRequest[AppHostingGitHubCallback](ctx, h, http.MethodPost, env, "/github/callback", request)
}

// SelectRepository selects the environment's repository; a declaration names it by its UUID.
func (h *AppHostingClient) SelectRepository(ctx context.Context, env AppHostingEnvironment, request AppHostingGitHubRepositoryRequest) (*AppHostingGitHubRepositorySelection, error) {
	return appHostingRequest[AppHostingGitHubRepositorySelection](ctx, h, http.MethodPost, env, "/github/repository", request)
}

func appHostingCompanyPath(company string) string {
	return "/api/v1/app-hosting/companies/" + url.PathEscape(company) + "/environments"
}

func appHostingLimitPath(companySlug string) (string, error) {
	company := strings.TrimSpace(companySlug)
	if company == "" {
		return "", validationErrorf("custd: app hosting needs a company slug")
	}
	return "/api/v1/app-hosting/companies/" + url.PathEscape(company) + "/environment-limit", nil
}

func appHostingPath(env AppHostingEnvironment) (string, error) {
	company, environment := strings.TrimSpace(env.CompanySlug), strings.TrimSpace(env.ProjectEnvironmentUUID)
	if company == "" || environment == "" {
		return "", validationErrorf("custd: app hosting needs a company slug and a project environment UUID")
	}
	return appHostingCompanyPath(company) + "/" + url.PathEscape(environment), nil
}

func appHostingRequest[T any](ctx context.Context, h *AppHostingClient, method string, env AppHostingEnvironment, suffix string, payload any) (*T, error) {
	path, err := appHostingPath(env)
	if err != nil {
		return nil, err
	}
	return appHostingCall[T](ctx, h, method, path+suffix, payload)
}

func appHostingCall[T any](ctx context.Context, h *AppHostingClient, method, path string, payload any) (*T, error) {
	response, err := appHostingSend(ctx, h, method, path, payload)
	if err != nil {
		return nil, err
	}
	var out T
	if err := unmarshalResponse(response, &out); err != nil {
		return nil, fmt.Errorf("custd: decode app hosting response: %w", err)
	}
	return &out, nil
}

// appHostingSend sends one request and returns the accepted response body.
func appHostingSend(ctx context.Context, h *AppHostingClient, method, path string, payload any) ([]byte, error) {
	body, err := encodeRequestBody(payload, "app hosting")
	if err != nil {
		return nil, err
	}
	_, response, err := h.client.exchangeChecked(ctx, "app hosting request", &bufferedRequest{
		Method: method, URL: strings.TrimRight(h.client.config.BaseURL, "/") + path,
		Headers: h.client.headers(false), Body: body,
	})
	return response, err
}
