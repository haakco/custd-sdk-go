package custd

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// AppHostingOrgDatabase describes one organisation's dedicated PostgreSQL database in a 1B-b app.
type AppHostingOrgDatabase struct {
	CompanyUUID            string     `json:"companyUuid"`
	ProjectEnvironmentUUID string     `json:"projectEnvironmentUuid"`
	OrganisationUUID       string     `json:"organisationUuid"`
	DatabaseKey            string     `json:"databaseKey"`
	HostingDatabaseUUID    string     `json:"hostingDatabaseUuid,omitempty"`
	State                  string     `json:"state"`
	ReadyForTraffic        bool       `json:"readyForTraffic"`
	CurrentRelease         string     `json:"currentRelease"`
	TargetRelease          string     `json:"targetRelease"`
	LastMigrationRunName   string     `json:"lastMigrationRunName,omitempty"`
	LastMigrationExitCode  *int       `json:"lastMigrationExitCode,omitempty"`
	FailureReason          string     `json:"failureReason,omitempty"`
	RetiredAt              *time.Time `json:"retiredAt,omitempty"`
	DropAfter              *time.Time `json:"dropAfter,omitempty"`
	CreatedAt              time.Time  `json:"createdAt"`
	UpdatedAt              time.Time  `json:"updatedAt"`
}

// AppHostingOrgDatabaseList lists every per-organisation database in a project environment.
type AppHostingOrgDatabaseList struct {
	OrgDatabases []AppHostingOrgDatabase `json:"orgDatabases"`
}

// AppHostingFleetMigrationTarget captures one organisation's target state in a fleet migration.
type AppHostingFleetMigrationTarget struct {
	MigrationUUID    string    `json:"migrationUuid"`
	OrganisationUUID string    `json:"organisationUuid"`
	DatabaseKey      string    `json:"databaseKey"`
	State            string    `json:"state"`
	HostingRunName   string    `json:"hostingRunName,omitempty"`
	ExitCode         *int      `json:"exitCode,omitempty"`
	FailureReason    string    `json:"failureReason,omitempty"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

// AppHostingFleetMigration tracks one release migration executed across active organisation databases.
type AppHostingFleetMigration struct {
	MigrationUUID          string                           `json:"migrationUuid"`
	CompanyUUID            string                           `json:"companyUuid"`
	ProjectEnvironmentUUID string                           `json:"projectEnvironmentUuid"`
	ReleaseVersion         string                           `json:"releaseVersion"`
	State                  string                           `json:"state"`
	TotalCount             int                              `json:"totalCount"`
	CompletedCount         int                              `json:"completedCount"`
	FailedCount            int                              `json:"failedCount"`
	StartedAt              time.Time                        `json:"startedAt"`
	CompletedAt            *time.Time                       `json:"completedAt,omitempty"`
	UpdatedAt              time.Time                        `json:"updatedAt"`
	Targets                []AppHostingFleetMigrationTarget `json:"targets"`
}

// AppHostingOrgDatabaseRestoreRequest requests a single-organisation scoped PITR restore.
type AppHostingOrgDatabaseRestoreRequest struct {
	RecoveryTargetTime string `json:"recoveryTargetTime,omitempty"`
	Confirm            bool   `json:"confirm"`
}

// AppHostingScopedDatabaseRestore is the Hosting scoped restore receipt for one organisation DB.
type AppHostingScopedDatabaseRestore struct {
	UUID          string  `json:"uuid"`
	DatabaseUUID  string  `json:"databaseUuid"`
	Status        string  `json:"status"`
	Phase         string  `json:"phase"`
	FailureReason *string `json:"failureReason"`
	RequestedAt   string  `json:"requestedAt"`
	CompletedAt   *string `json:"completedAt"`
}

// AppHostingOrgDatabaseRetireRequest retires one organisation database with retention days.
type AppHostingOrgDatabaseRetireRequest struct {
	RetainDays int  `json:"retainDays,omitempty"`
	Confirm    bool `json:"confirm"`
}

// ListOrgDatabases lists every per-organisation PostgreSQL database in the project environment.
func (h *AppHostingClient) ListOrgDatabases(
	ctx context.Context, env AppHostingEnvironment,
) (*AppHostingOrgDatabaseList, error) {
	return appHostingRequest[AppHostingOrgDatabaseList](ctx, h, http.MethodGet, env, "/org-databases", nil)
}

// EnsureOrgDatabase provisions and migrates one organisation's dedicated PostgreSQL database.
func (h *AppHostingClient) EnsureOrgDatabase(
	ctx context.Context, env AppHostingEnvironment, organisationUUID string,
) (*AppHostingOrgDatabase, error) {
	org := strings.TrimSpace(organisationUUID)
	if org == "" {
		return nil, validationErrorf("custd: org database needs an organisation uuid")
	}
	return appHostingRequest[AppHostingOrgDatabase](
		ctx, h, http.MethodPost, env, "/org-databases", map[string]string{"organisationUuid": org},
	)
}

// OrgDatabase returns one organisation database with live traffic readiness.
func (h *AppHostingClient) OrgDatabase(
	ctx context.Context, env AppHostingEnvironment, organisationUUID string,
) (*AppHostingOrgDatabase, error) {
	org := strings.TrimSpace(organisationUUID)
	if org == "" {
		return nil, validationErrorf("custd: org database needs an organisation uuid")
	}
	return appHostingRequest[AppHostingOrgDatabase](
		ctx, h, http.MethodGet, env, "/org-databases/"+url.PathEscape(org), nil,
	)
}

// StartOrgDatabaseFleetMigration runs database migrations across active organisation databases.
func (h *AppHostingClient) StartOrgDatabaseFleetMigration(
	ctx context.Context, env AppHostingEnvironment, releaseVersion string,
) (*AppHostingFleetMigration, error) {
	body := map[string]string{}
	if rel := strings.TrimSpace(releaseVersion); rel != "" {
		body["releaseVersion"] = rel
	}
	return appHostingRequest[AppHostingFleetMigration](ctx, h, http.MethodPost, env, "/org-databases/migrate", body)
}

// OrgDatabaseFleetMigration reads a tracked fleet migration and its target statuses.
func (h *AppHostingClient) OrgDatabaseFleetMigration(
	ctx context.Context, env AppHostingEnvironment, migrationUUID string,
) (*AppHostingFleetMigration, error) {
	mig := strings.TrimSpace(migrationUUID)
	if mig == "" {
		return nil, validationErrorf("custd: org database fleet migration needs a migration uuid")
	}
	return appHostingRequest[AppHostingFleetMigration](
		ctx, h, http.MethodGet, env, "/org-databases/migrations/"+url.PathEscape(mig), nil,
	)
}

// RetryOrgDatabaseFleetMigration retries only failed or incomplete targets in a fleet migration.
func (h *AppHostingClient) RetryOrgDatabaseFleetMigration(
	ctx context.Context, env AppHostingEnvironment, migrationUUID string,
) (*AppHostingFleetMigration, error) {
	mig := strings.TrimSpace(migrationUUID)
	if mig == "" {
		return nil, validationErrorf("custd: org database fleet migration needs a migration uuid")
	}
	return appHostingRequest[AppHostingFleetMigration](
		ctx, h, http.MethodPost, env, "/org-databases/migrations/"+url.PathEscape(mig)+"/retry", nil,
	)
}

// RestoreOrgDatabase triggers a scoped PITR restore of a single organisation database.
func (h *AppHostingClient) RestoreOrgDatabase(
	ctx context.Context, env AppHostingEnvironment, organisationUUID string, req AppHostingOrgDatabaseRestoreRequest,
) (*AppHostingScopedDatabaseRestore, error) {
	org := strings.TrimSpace(organisationUUID)
	if org == "" {
		return nil, validationErrorf("custd: org database restore needs an organisation uuid")
	}
	return appHostingRequest[AppHostingScopedDatabaseRestore](
		ctx, h, http.MethodPost, env, "/org-databases/"+url.PathEscape(org)+"/restore", req,
	)
}

// RetireOrgDatabase schedules one organisation database for Hosting retirement after retention.
func (h *AppHostingClient) RetireOrgDatabase(
	ctx context.Context, env AppHostingEnvironment, organisationUUID string, req AppHostingOrgDatabaseRetireRequest,
) (*AppHostingOrgDatabase, error) {
	org := strings.TrimSpace(organisationUUID)
	if org == "" {
		return nil, validationErrorf("custd: org database retire needs an organisation uuid")
	}
	return appHostingRequest[AppHostingOrgDatabase](
		ctx, h, http.MethodPost, env, "/org-databases/"+url.PathEscape(org)+"/retire", req,
	)
}
