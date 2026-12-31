package custd

import (
	"context"
	"time"
)

const appHostingSurfacePath = "/api/v1/app-hosting/companies/acme/environments/env-1"

var appHostingSurfaceEnv = AppHostingEnvironment{CompanySlug: "acme", ProjectEnvironmentUUID: "env-1"}

var appHostingSurfaceRows = []surfaceRow{
	{id: "app-delivery PUT /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/declaration", path: appHostingSurfacePath + "/declaration", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.Declare(context.Background(), appHostingSurfaceEnv, AppHostingDeclaration{Server: AppHostingServer{RepositorySelectionUUID: "sel-1", Runtime: "node", RunCommand: []string{"./server"}, HealthPath: "/health", Port: 8080}})
		return err
	}},
	{id: "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/deploys", path: appHostingSurfacePath + "/deploys", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.Deploy(context.Background(), appHostingSurfaceEnv)
		return err
	}},
	{id: "app-delivery DELETE /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}", path: appHostingSurfacePath, call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.Remove(context.Background(), appHostingSurfaceEnv, "env-1")
		return err
	}},
	{id: "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/status", path: appHostingSurfacePath + "/status", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.Status(context.Background(), appHostingSurfaceEnv)
		return err
	}},
	{id: "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/logs", path: appHostingSurfacePath + "/logs", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.Logs(context.Background(), appHostingSurfaceEnv)
		return err
	}},
	{id: "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/resources", path: appHostingSurfacePath + "/resources", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.Resources(context.Background(), appHostingSurfaceEnv)
		return err
	}},
	{id: "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/github/connect", path: appHostingSurfacePath + "/github/connect", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.ConnectGitHub(context.Background(), appHostingSurfaceEnv)
		return err
	}},
	{id: "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/github/callback", path: appHostingSurfacePath + "/github/callback", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.CompleteGitHub(context.Background(), appHostingSurfaceEnv, AppHostingGitHubCallbackRequest{State: "s", Code: "c", InstallationID: new(int64(7))})
		return err
	}},
	{id: "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/github/repository", path: appHostingSurfacePath + "/github/repository", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.SelectRepository(context.Background(), appHostingSurfaceEnv, AppHostingGitHubRepositoryRequest{InstallationID: 7, RepositoryID: 9})
		return err
	}},
	{id: "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/declaration", path: appHostingSurfacePath + "/declaration", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.Declaration(context.Background(), appHostingSurfaceEnv)
		return err
	}},
	{id: "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/github/repository", path: appHostingSurfacePath + "/github/repository", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.Repository(context.Background(), appHostingSurfaceEnv)
		return err
	}},
	{id: "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments", path: "/api/v1/app-hosting/companies/acme/environments", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.List(context.Background(), "acme")
		return err
	}},
	{id: "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/github", path: appHostingSurfacePath + "/github", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.GitHub(context.Background(), appHostingSurfaceEnv)
		return err
	}},
	{id: "app-delivery PUT /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/secrets/{name}", path: appHostingSurfacePath + "/secrets/API_KEY", call: func(e *surfaceEnv) error {
		return e.client.AppHosting.SetSecret(context.Background(), appHostingSurfaceEnv, "API_KEY", "value")
	}},
	{id: "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/server-credential", path: appHostingSurfacePath + "/server-credential", call: func(e *surfaceEnv) error {
		return e.client.AppHosting.GiveServerCredential(context.Background(), appHostingSurfaceEnv, "")
	}},
	{id: "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environment-limit", path: "/api/v1/app-hosting/companies/acme/environment-limit", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.EnvironmentLimit(context.Background(), "acme")
		return err
	}},
	{id: "app-delivery PUT /api/v1/app-hosting/companies/{companySlug}/environment-limit", path: "/api/v1/app-hosting/companies/acme/environment-limit", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.SetEnvironmentLimit(context.Background(), "acme", AppHostingEnvironmentLimitRequest{Limit: new(int64(3))})
		return err
	}},
	{id: "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/database-exports", path: appHostingSurfacePath + "/database-exports", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.RequestDatabaseExport(context.Background(), appHostingSurfaceEnv, AppHostingDatabaseExportRequest{})
		return err
	}},
	{id: "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/database-exports", path: appHostingSurfacePath + "/database-exports", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.DatabaseExports(context.Background(), appHostingSurfaceEnv)
		return err
	}},
	{id: "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/database-exports/{exportId}/download", path: appHostingSurfacePath + "/database-exports/exp-1/download", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.DownloadDatabaseExport(context.Background(), appHostingSurfaceEnv, "exp-1")
		return err
	}},
	{id: "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/domains", path: appHostingSurfacePath + "/domains", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.Domains(context.Background(), appHostingSurfaceEnv)
		return err
	}},
	{id: "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/domains", path: appHostingSurfacePath + "/domains", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.AddDomain(context.Background(), appHostingSurfaceEnv, AppHostingDomainRequest{Hostname: "app.example.com", Target: AppHostingDomainPages})
		return err
	}},
	{id: "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/domains/{domainId}/check", path: appHostingSurfacePath + "/domains/dom-1/check", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.CheckDomain(context.Background(), appHostingSurfaceEnv, "dom-1")
		return err
	}},
	{id: "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/domains/{domainId}/main", path: appHostingSurfacePath + "/domains/dom-1/main", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.MakeDomainMain(context.Background(), appHostingSurfaceEnv, "dom-1")
		return err
	}},
	{id: "app-delivery DELETE /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/domains/{domainId}", path: appHostingSurfacePath + "/domains/dom-1", call: func(e *surfaceEnv) error {
		return e.client.AppHosting.RemoveDomain(context.Background(), appHostingSurfaceEnv, "dom-1")
	}},
	{id: "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/log-history", path: appHostingSurfacePath + "/log-history", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.LogHistory(context.Background(), appHostingSurfaceEnv, AppHostingLogHistoryOptions{Start: "2026-12-08T10:00:00Z", End: "2026-12-08T11:00:00Z", Limit: 50})
		return err
	}},
	{id: "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/usage", path: appHostingSurfacePath + "/usage", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.Usage(context.Background(), appHostingSurfaceEnv, ResourceUsageRangeDay)
		return err
	}},
	{id: "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/usage/live", path: appHostingSurfacePath + "/usage/live", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.UsageLive(context.Background(), appHostingSurfaceEnv, ResourceUsageSpeedFastest)
		return err
	}},
	{id: "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/database-restores", path: appHostingSurfacePath + "/database-restores", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.RequestDatabaseRestore(context.Background(), appHostingSurfaceEnv, AppHostingDatabaseRestoreRequest{ExportID: "exp-1", Confirm: true})
		return err
	}},
	{id: "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/database-restores/{restoreId}", path: appHostingSurfacePath + "/database-restores/res-1", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.DatabaseRestore(context.Background(), appHostingSurfaceEnv, "res-1")
		return err
	}},
	{id: "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/schedules", path: appHostingSurfacePath + "/schedules", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.Schedules(context.Background(), appHostingSurfaceEnv)
		return err
	}},
	{id: "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/schedules/runs/{runName}/log", path: appHostingSurfacePath + "/schedules/runs/run-1/log", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.ScheduleRunLog(context.Background(), appHostingSurfaceEnv, "run-1")
		return err
	}},
	{id: "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/schedules/{key}/pause", path: appHostingSurfacePath + "/schedules/cleanup/pause", call: func(e *surfaceEnv) error {
		return e.client.AppHosting.PauseSchedule(context.Background(), appHostingSurfaceEnv, "cleanup")
	}},
	{id: "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/schedules/{key}/resume", path: appHostingSurfacePath + "/schedules/cleanup/resume", call: func(e *surfaceEnv) error {
		return e.client.AppHosting.ResumeSchedule(context.Background(), appHostingSurfaceEnv, "cleanup")
	}},
	{id: "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/schedules/{key}/run", path: appHostingSurfacePath + "/schedules/cleanup/run", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.RunScheduleNow(context.Background(), appHostingSurfaceEnv, "cleanup")
		return err
	}},
	{id: "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/bucket/versions", path: appHostingSurfacePath + "/bucket/versions", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.BucketVersions(context.Background(), appHostingSurfaceEnv, AppHostingBucketVersionQuery{
			Prefix: "uploads/", KeyMarker: "uploads/a", VersionIDMarker: "v0", Limit: 25,
		})
		return err
	}},
	{id: "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/bucket/restore", path: appHostingSurfacePath + "/bucket/restore", call: func(e *surfaceEnv) error {
		_, err := e.client.AppHosting.RestoreBucketObject(context.Background(), appHostingSurfaceEnv, AppHostingBucketObjectRestoreRequest{
			Key: "uploads/a", VersionID: "v1", Confirm: true,
		})
		return err
	}},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/database-backup-sources",
		path: appHostingSurfacePath + "/database-backup-sources",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.DatabaseBackupSources(context.Background(), appHostingSurfaceEnv)
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/database-backup-sources/refresh",
		path: appHostingSurfacePath + "/database-backup-sources/refresh",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.RefreshDatabaseBackupSources(context.Background(), appHostingSurfaceEnv)
			return err
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/org-databases",
		path: appHostingSurfacePath + "/org-databases",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.ListOrgDatabases(context.Background(), appHostingSurfaceEnv)
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/org-databases",
		path: appHostingSurfacePath + "/org-databases",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.EnsureOrgDatabase(context.Background(), appHostingSurfaceEnv, "o1")
			return err
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/org-databases/{organisationUuid}",
		path: appHostingSurfacePath + "/org-databases/o1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.OrgDatabase(context.Background(), appHostingSurfaceEnv, "o1")
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/org-databases/migrate",
		path: appHostingSurfacePath + "/org-databases/migrate",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.StartOrgDatabaseFleetMigration(context.Background(), appHostingSurfaceEnv, "v1")
			return err
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/org-databases/migrations/{migrationUuid}",
		path: appHostingSurfacePath + "/org-databases/migrations/m1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.OrgDatabaseFleetMigration(context.Background(), appHostingSurfaceEnv, "m1")
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/org-databases/migrations/{migrationUuid}/retry",
		path: appHostingSurfacePath + "/org-databases/migrations/m1/retry",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.RetryOrgDatabaseFleetMigration(context.Background(), appHostingSurfaceEnv, "m1")
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/org-databases/{organisationUuid}/restore",
		path: appHostingSurfacePath + "/org-databases/o1/restore",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.RestoreOrgDatabase(context.Background(), appHostingSurfaceEnv, "o1", AppHostingOrgDatabaseRestoreRequest{Confirm: true})
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/org-databases/{organisationUuid}/retire",
		path: appHostingSurfacePath + "/org-databases/o1/retire",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.RetireOrgDatabase(context.Background(), appHostingSurfaceEnv, "o1", AppHostingOrgDatabaseRetireRequest{Confirm: true})
			return err
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access",
		path: appHostingSurfacePath + "/private-access",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.GetAppHostingPrivateAccess(context.Background(), appHostingSurfaceEnv, AppHostingPrivateAccessIncludeTLSFalse)
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/reconcile",
		path: appHostingSurfacePath + "/private-access/reconcile",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.ReconcileAppHostingPrivateAccess(context.Background(), appHostingSurfaceEnv)
			return err
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/devices",
		path: appHostingSurfacePath + "/private-access/devices",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.ListAppHostingPrivateAccessDevices(context.Background(), appHostingSurfaceEnv, "owner-1")
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/devices",
		path: appHostingSurfacePath + "/private-access/devices",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.EnrollAppHostingPrivateAccessDevice(context.Background(), appHostingSurfaceEnv, AppHostingPrivateAccessEnrollDeviceRequest{
				Label:     "MacBook Pro",
				PublicKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
			})
			return err
		},
	},
	{
		id:   "app-delivery DELETE /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/devices/{deviceUuid}",
		path: appHostingSurfacePath + "/private-access/devices/dev-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.RevokeAppHostingPrivateAccessDevice(context.Background(), appHostingSurfaceEnv, "dev-1")
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/devices/revoke-owner",
		path: appHostingSurfacePath + "/private-access/devices/revoke-owner",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.RevokeAppHostingPrivateAccessOwnerDevices(context.Background(), appHostingSurfaceEnv, AppHostingPrivateAccessRevokeOwnerRequest{
				ExternalOwnerID: "owner-1",
			})
			return err
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/targets",
		path: appHostingSurfacePath + "/private-access/targets",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.ListAppHostingPrivateAccessTargets(context.Background(), appHostingSurfaceEnv)
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/targets",
		path: appHostingSurfacePath + "/private-access/targets",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.CreateAppHostingPrivateAccessTarget(context.Background(), appHostingSurfaceEnv, AppHostingPrivateAccessCreateTargetRequest{
				Kind:         AppHostingPrivateAccessCreateTargetRequestKindDatabase,
				AccessMode:   "read-only",
				DatabaseUUID: "db-1",
				Hostname:     "internal.example.com",
				Port:         new(int64(5432)),
				PortName:     "pg",
				Protocol:     AppHostingPrivateAccessCreateTargetRequestProtocolTcp,
				WorkloadUUID: "wl-1",
			})
			return err
		},
	},
	{
		id:   "app-delivery DELETE /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/targets/{targetUuid}",
		path: appHostingSurfacePath + "/private-access/targets/tgt-1",
		call: func(e *surfaceEnv) error {
			return e.client.AppHosting.DeleteAppHostingPrivateAccessTarget(context.Background(), appHostingSurfaceEnv, "tgt-1")
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/grants",
		path: appHostingSurfacePath + "/private-access/grants",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.ListAppHostingPrivateAccessGrants(context.Background(), appHostingSurfaceEnv)
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/grants",
		path: appHostingSurfacePath + "/private-access/grants",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.CreateAppHostingPrivateAccessGrant(context.Background(), appHostingSurfaceEnv, AppHostingPrivateAccessCreateGrantRequest{
				DeviceUUID: "dev-1",
				Scope:      AppHostingPrivateAccessCreateGrantRequestScopeTarget,
				TargetUUID: "tgt-1",
				ExpiresAt:  "2026-12-31T23:59:59Z",
			})
			return err
		},
	},
	{
		id:   "app-delivery DELETE /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/grants/{grantUuid}",
		path: appHostingSurfacePath + "/private-access/grants/gnt-1",
		call: func(e *surfaceEnv) error {
			return e.client.AppHosting.DeleteAppHostingPrivateAccessGrant(context.Background(), appHostingSurfaceEnv, "gnt-1")
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/connectors",
		path: appHostingSurfacePath + "/private-access/connectors",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.ListAppHostingPrivateAccessConnectors(context.Background(), appHostingSurfaceEnv)
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/connectors",
		path: appHostingSurfacePath + "/private-access/connectors",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.CreateAppHostingPrivateAccessConnector(context.Background(), appHostingSurfaceEnv, AppHostingPrivateAccessCreateConnectorRequest{
				Label:     "HQ Connector",
				PublicKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
			})
			return err
		},
	},
	{
		id:   "app-delivery DELETE /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/connectors/{connectorUuid}",
		path: appHostingSurfacePath + "/private-access/connectors/conn-1",
		call: func(e *surfaceEnv) error {
			return e.client.AppHosting.DeleteAppHostingPrivateAccessConnector(context.Background(), appHostingSurfaceEnv, "conn-1")
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/connector-targets",
		path: appHostingSurfacePath + "/private-access/connector-targets",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.ListAppHostingPrivateAccessConnectorTargets(context.Background(), appHostingSurfaceEnv)
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/connector-targets",
		path: appHostingSurfacePath + "/private-access/connector-targets",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.CreateAppHostingPrivateAccessConnectorTarget(context.Background(), appHostingSurfaceEnv, AppHostingPrivateAccessCreateConnectorTargetRequest{
				ConnectorUUID: "conn-1",
				Label:         "ERP DB",
				Protocol:      AppHostingPrivateAccessCreateConnectorTargetRequestProtocolTcp,
				RemoteHost:    "10.0.1.10",
				RemotePort:    5432,
				WorkloadUUID:  "wl-1",
			})
			return err
		},
	},
	{
		id:   "app-delivery DELETE /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/connector-targets/{connectorTargetUuid}",
		path: appHostingSurfacePath + "/private-access/connector-targets/ctgt-1",
		call: func(e *surfaceEnv) error {
			return e.client.AppHosting.DeleteAppHostingPrivateAccessConnectorTarget(context.Background(), appHostingSurfaceEnv, "ctgt-1")
		},
	},
	{
		id:   "app-delivery PATCH /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/targets/{targetUuid}",
		path: appHostingSurfacePath + "/private-access/targets/tgt-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.UpdateAppHostingPrivateAccessTargetMode(context.Background(), appHostingSurfaceEnv, "tgt-1", AppHostingPrivateAccessTargetModeRequest{
				AccessMode: AppHostingPrivateAccessTargetModeRequestAccessModeRequestOnly,
				DryRun:     true,
			})
			return err
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/requests",
		path: appHostingSurfacePath + "/private-access/requests",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.ListAppHostingPrivateAccessRequests(context.Background(), appHostingSurfaceEnv, ListAppHostingPrivateAccessRequestsStatusPending)
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/requests",
		path: appHostingSurfacePath + "/private-access/requests",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.CreateAppHostingPrivateAccessRequest(context.Background(), appHostingSurfaceEnv, AppHostingPrivateAccessCreateRequestBody{
				DeviceUUID:               "dev-1",
				RequestedDurationMinutes: 60,
				Reason:                   "Investigate prod incident",
				Scope:                    AppHostingPrivateAccessCreateRequestBodyScopeTarget,
				TargetUUID:               "tgt-1",
			})
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/requests/{requestUuid}/approve",
		path: appHostingSurfacePath + "/private-access/requests/req-1/approve",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.ApproveAppHostingPrivateAccessRequest(context.Background(), appHostingSurfaceEnv, "req-1", AppHostingPrivateAccessApproveRequestBody{
				ApprovedDurationMinutes: new(int64(30)),
				DecisionNote:            "Approved for incident triage",
			})
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/requests/{requestUuid}/deny",
		path: appHostingSurfacePath + "/private-access/requests/req-1/deny",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.DenyAppHostingPrivateAccessRequest(context.Background(), appHostingSurfaceEnv, "req-1", AppHostingPrivateAccessDecisionNoteBody{
				DecisionNote: "Use staging instead",
			})
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/requests/{requestUuid}/cancel",
		path: appHostingSurfacePath + "/private-access/requests/req-1/cancel",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.CancelAppHostingPrivateAccessRequest(context.Background(), appHostingSurfaceEnv, "req-1", AppHostingPrivateAccessDecisionNoteBody{
				DecisionNote: "No longer needed",
			})
			return err
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/current-access",
		path: appHostingSurfacePath + "/private-access/current-access",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.GetAppHostingPrivateAccessCurrentAccess(context.Background(), appHostingSurfaceEnv)
			return err
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/current-access/export",
		path: appHostingSurfacePath + "/private-access/current-access/export",
		call: func(e *surfaceEnv) error {
			exp, err := e.client.AppHosting.ExportAppHostingPrivateAccessCurrentAccess(context.Background(), appHostingSurfaceEnv, ExportAppHostingPrivateAccessCurrentAccessFormatJSON)
			if err != nil {
				return err
			}
			return exp.Body.Close()
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/history",
		path: appHostingSurfacePath + "/private-access/history",
		call: func(e *surfaceEnv) error {
			since := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
			until := time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)
			_, err := e.client.AppHosting.GetAppHostingPrivateAccessHistory(context.Background(), appHostingSurfaceEnv, since, until, 50)
			return err
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/private-access/history/export",
		path: appHostingSurfacePath + "/private-access/history/export",
		call: func(e *surfaceEnv) error {
			since := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
			until := time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)
			exp, err := e.client.AppHosting.ExportAppHostingPrivateAccessHistory(context.Background(), appHostingSurfaceEnv, ExportAppHostingPrivateAccessHistoryFormatJSON, since, until)
			if err != nil {
				return err
			}
			return exp.Body.Close()
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies",
		path: appHostingSurfacePath + "/site-copies",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.CreateSiteCopy(context.Background(), appHostingSurfaceEnv, AppHostingSiteCopyRequest{ExpiresInMinutes: new(int64(60))})
			return err
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies",
		path: appHostingSurfacePath + "/site-copies",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.SiteCopies(context.Background(), appHostingSurfaceEnv)
			return err
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies/{siteCopyUuid}",
		path: appHostingSurfacePath + "/site-copies/copy-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.SiteCopy(context.Background(), appHostingSurfaceEnv, "copy-1")
			return err
		},
	},
	{
		id:   "app-delivery DELETE /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies/{siteCopyUuid}",
		path: appHostingSurfacePath + "/site-copies/copy-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.DeleteSiteCopy(context.Background(), appHostingSurfaceEnv, "copy-1")
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies/{siteCopyUuid}/access-credential",
		path: appHostingSurfacePath + "/site-copies/copy-1/access-credential",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.IssueSiteCopyAccessCredential(context.Background(), appHostingSurfaceEnv, "copy-1")
			return err
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies/{siteCopyUuid}/captured-mail",
		path: appHostingSurfacePath + "/site-copies/copy-1/captured-mail",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.SiteCopyCapturedMail(context.Background(), appHostingSurfaceEnv, "copy-1", "reset", 20)
			return err
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies/{siteCopyUuid}/captured-mail/{messageId}",
		path: appHostingSurfacePath + "/site-copies/copy-1/captured-mail/msg-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.SiteCopyCapturedMailMessage(context.Background(), appHostingSurfaceEnv, "copy-1", "msg-1")
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies/{siteCopyUuid}/file-replacements",
		path: appHostingSurfacePath + "/site-copies/copy-1/file-replacements",
		call: func(e *surfaceEnv) error {
			sha := "0123456789abcdef"
			_, err := e.client.AppHosting.ReplaceSiteCopyFiles(context.Background(), appHostingSurfaceEnv, "copy-1", AppHostingSiteCopyReplaceFilesRequest{
				Files: []AppHostingSiteCopyFileInput{{Path: "wp-content/a.php", ExpectedSHA256: &sha, ContentBase64: "PD9waHA="}},
			})
			return err
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies/{siteCopyUuid}/file-replacements/{taskUuid}",
		path: appHostingSurfacePath + "/site-copies/copy-1/file-replacements/task-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.SiteCopyFileReplacement(context.Background(), appHostingSurfaceEnv, "copy-1", "task-1")
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies/{siteCopyUuid}/imports",
		path: appHostingSurfacePath + "/site-copies/copy-1/imports",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.OpenSiteCopyImport(context.Background(), appHostingSurfaceEnv, "copy-1", AppHostingSiteCopyOpenImportRequest{
				Files: []AppHostingSiteCopyImportUploadFile{{Name: "site.zip", Bytes: 1024}},
			})
			return err
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies/{siteCopyUuid}/imports/{importUuid}",
		path: appHostingSurfacePath + "/site-copies/copy-1/imports/imp-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.SiteCopyImport(context.Background(), appHostingSurfaceEnv, "copy-1", "imp-1")
			return err
		},
	},
	{
		id:   "app-delivery DELETE /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies/{siteCopyUuid}/imports/{importUuid}",
		path: appHostingSurfacePath + "/site-copies/copy-1/imports/imp-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.DiscardSiteCopyImport(context.Background(), appHostingSurfaceEnv, "copy-1", "imp-1")
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies/{siteCopyUuid}/imports/{importUuid}/files",
		path: appHostingSurfacePath + "/site-copies/copy-1/imports/imp-1/files",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.UploadSiteCopyImportFile(context.Background(), appHostingSurfaceEnv, "copy-1", "imp-1", "site.zip", []byte("PK"))
			return err
		},
	},
	{
		id:   "app-delivery PUT /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies/{siteCopyUuid}/imports/{importUuid}/settings",
		path: appHostingSurfacePath + "/site-copies/copy-1/imports/imp-1/settings",
		call: func(e *surfaceEnv) error {
			prefix, oldAddr := "wp_", "https://old.example"
			_, err := e.client.AppHosting.UpdateSiteCopyImportSettings(context.Background(), appHostingSurfaceEnv, "copy-1", "imp-1", AppHostingSiteCopyUpdateImportSettingsRequest{
				TablePrefix: &prefix, OldAddress: &oldAddr, CheckOldLinks: true,
			})
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies/{siteCopyUuid}/imports/{importUuid}/retry-staging",
		path: appHostingSurfacePath + "/site-copies/copy-1/imports/imp-1/retry-staging",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.RetrySiteCopyImportStaging(context.Background(), appHostingSurfaceEnv, "copy-1", "imp-1")
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies/{siteCopyUuid}/imports/{importUuid}/confirm",
		path: appHostingSurfacePath + "/site-copies/copy-1/imports/imp-1/confirm",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.ConfirmSiteCopyImport(context.Background(), appHostingSurfaceEnv, "copy-1", "imp-1", AppHostingSiteCopyConfirmImportRequest{PhpVersion: "8.3"})
			return err
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies/{siteCopyUuid}/recoveries/{recoveryUuid}",
		path: appHostingSurfacePath + "/site-copies/copy-1/recoveries/rec-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.SiteCopyRecovery(context.Background(), appHostingSurfaceEnv, "copy-1", "rec-1")
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies/{siteCopyUuid}/recoveries/{recoveryUuid}/cancel",
		path: appHostingSurfacePath + "/site-copies/copy-1/recoveries/rec-1/cancel",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.CancelSiteCopyRecovery(context.Background(), appHostingSurfaceEnv, "copy-1", "rec-1")
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies/{siteCopyUuid}/recoveries/{recoveryUuid}/retry",
		path: appHostingSurfacePath + "/site-copies/copy-1/recoveries/rec-1/retry",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.RetrySiteCopyRecovery(context.Background(), appHostingSurfaceEnv, "copy-1", "rec-1")
			return err
		},
	},
	{
		id:   "app-delivery POST /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies/{siteCopyUuid}/page-checks",
		path: appHostingSurfacePath + "/site-copies/copy-1/page-checks",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.CheckSiteCopyPages(context.Background(), appHostingSurfaceEnv, "copy-1", AppHostingSiteCopyCheckPagesRequest{
				Pages: []string{"home", "checkout"}, CheckoutPath: "/checkout",
			})
			return err
		},
	},
	{
		id:   "app-delivery GET /api/v1/app-hosting/companies/{companySlug}/environments/{projectEnvironmentUuid}/site-copies/{siteCopyUuid}/page-checks/{taskUuid}",
		path: appHostingSurfacePath + "/site-copies/copy-1/page-checks/task-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppHosting.SiteCopyPageCheck(context.Background(), appHostingSurfaceEnv, "copy-1", "task-1")
			return err
		},
	},
}
