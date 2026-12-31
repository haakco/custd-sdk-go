package custd

import (
	"bytes"
	"context"
	"time"
)

var wave2SurfaceRows = []surfaceRow{
	// Admin API auth takeover (4)
	{
		id:   "admin-api GET /api/v1/admin/auth-projects/{projectId}/environments/{environmentId}/account-webhooks",
		path: "/api/v1/admin/auth-projects/proj-1/environments/env-1/account-webhooks",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.GetAuthProjectAccountWebhook(
				context.Background(), "proj-1", "env-1", AuthProjectRequestOptions{OwningUserUUID: "owner-1"},
			)
			return err
		},
	},
	{
		id:   "admin-api PUT /api/v1/admin/auth-projects/{projectId}/environments/{environmentId}/account-webhooks",
		path: "/api/v1/admin/auth-projects/proj-1/environments/env-1/account-webhooks",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.UpsertAuthProjectAccountWebhook(
				context.Background(), "proj-1", "env-1",
				AuthProjectAccountWebhookUpsertRequest{
					EndpointURL: "https://app.example.com/webhooks/account",
					Enabled:     new(true),
					EventTypes:  []string{"principal.suspended"},
				},
				AuthProjectRequestOptions{OwningUserUUID: "owner-1"},
			)
			return err
		},
	},
	{
		id:   "admin-api PATCH /api/v1/admin/auth-projects/{projectId}/environments/{environmentId}/organisations/{organisationId}",
		path: "/api/v1/admin/auth-projects/proj-1/environments/env-1/organisations/org-1",
		call: func(e *surfaceEnv) error {
			mfa := true
			_, err := e.client.Admin.AuthProjects.UpdateAuthProjectOrganisation(
				context.Background(), "proj-1", "env-1", "org-1",
				AuthProjectOrganisationUpdateRequest{MFARequired: &mfa},
				AuthProjectRequestOptions{OwningUserUUID: "owner-1"},
			)
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/auth-projects/{projectId}/environments/{environmentId}/principals/import",
		path: "/api/v1/admin/auth-projects/proj-1/environments/env-1/principals/import",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.ImportApplicationPrincipals(
				context.Background(), "proj-1", "env-1",
				PrincipalImportRequest{Rows: []PrincipalImportRow{{Email: "alice@example.com"}}},
				AuthProjectRequestOptions{OwningUserUUID: "owner-1"},
			)
			return err
		},
	},

	// Files API: files & exports (11)
	{
		id:   "files-api POST /api/v1/files/organisations/{orgId}/files",
		path: "/api/v1/files/organisations/org-1/files",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.UploadFile(context.Background(), "org-1", bytes.NewReader([]byte("pdf")), UploadFileOptions{
				Profile:             "document",
				Filename:            "intake.pdf",
				DeclaredContentType: "application/pdf",
				IdempotencyKey:      "key-1",
				SHA256Hex:           "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			})
			return err
		},
	},
	{
		id:   "files-api PUT /api/v1/files/organisations/{orgId}/files/{fileId}/content",
		path: "/api/v1/files/organisations/org-1/files/file-1/content",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.ReplaceFileContent(context.Background(), "org-1", "file-1", bytes.NewReader([]byte("pdf2")), ReplaceFileContentOptions{
				Filename:            "intake-v2.pdf",
				DeclaredContentType: "application/pdf",
				SHA256Hex:           "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
			})
			return err
		},
	},
	{
		id:   "files-api GET /api/v1/files/organisations/{orgId}/files",
		path: "/api/v1/files/organisations/org-1/files",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.ListFiles(context.Background(), "org-1", ListFilesOptions{
				Profile: "document", Limit: 50, Offset: 10,
			})
			return err
		},
	},
	{
		id:   "files-api GET /api/v1/files/organisations/{orgId}/files/{fileId}",
		path: "/api/v1/files/organisations/org-1/files/file-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.GetFile(context.Background(), "org-1", "file-1")
			return err
		},
	},
	{
		id:   "files-api DELETE /api/v1/files/organisations/{orgId}/files/{fileId}",
		path: "/api/v1/files/organisations/org-1/files/file-1",
		call: func(e *surfaceEnv) error {
			return e.client.Files.DeleteFile(context.Background(), "org-1", "file-1")
		},
	},
	{
		id:   "files-api POST /api/v1/files/organisations/{orgId}/files/{fileId}/grants",
		path: "/api/v1/files/organisations/org-1/files/file-1/grants",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.CreateDownloadGrant(context.Background(), "org-1", "file-1", CreateDownloadGrantRequest{
				Disposition: "attachment", TTLSeconds: 300,
			})
			return err
		},
	},
	{
		id:   "files-api GET /api/v1/files/downloads/{grantToken}",
		path: "/api/v1/files/downloads/tok-1",
		call: func(e *surfaceEnv) error {
			dl, err := e.client.Files.DownloadFile(context.Background(), "tok-1", DownloadFileOptions{
				OrganisationID: "org-1", EnvironmentID: "env-1",
			})
			if dl != nil && dl.Body != nil {
				_ = dl.Body.Close()
			}
			return err
		},
	},
	{
		id:   "files-api GET /api/v1/files/organisations/{orgId}/usage",
		path: "/api/v1/files/organisations/org-1/usage",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.GetFileUsage(context.Background(), "org-1")
			return err
		},
	},
	{
		id:   "files-api PUT /api/v1/files/organisations/{orgId}/quota",
		path: "/api/v1/files/organisations/org-1/quota",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.SetFileQuota(context.Background(), "org-1", SetFileQuotaRequest{
				MaxBytes: 1024, MaxFiles: 10,
			})
			return err
		},
	},
	{
		id:   "files-api GET /api/v1/files/organisations/{orgId}/export",
		path: "/api/v1/files/organisations/org-1/export",
		call: func(e *surfaceEnv) error {
			dl, err := e.client.Files.ExportOrganisationFiles(context.Background(), "org-1")
			if dl != nil && dl.Body != nil {
				_ = dl.Body.Close()
			}
			return err
		},
	},
	{
		id:   "files-api POST /api/v1/files/organisations/{orgId}/files/lookup-idempotency",
		path: "/api/v1/files/organisations/org-1/files/lookup-idempotency",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.LookupIdempotencyKeys(context.Background(), "org-1", LookupIdempotencyKeysRequest{
				Keys: []string{"key-1"},
			})
			return err
		},
	},

	// Files API: buckets (10)
	{
		id:   "files-api POST /api/v1/files/environments/{envId}/buckets",
		path: "/api/v1/files/environments/env-1/buckets",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.CreateBucket(context.Background(), "env-1", CreateBucketRequest{Name: "client-exports"})
			return err
		},
	},
	{
		id:   "files-api GET /api/v1/files/environments/{envId}/buckets",
		path: "/api/v1/files/environments/env-1/buckets",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.ListBuckets(context.Background(), "env-1")
			return err
		},
	},
	{
		id:   "files-api GET /api/v1/files/environments/{envId}/buckets/{bucketId}",
		path: "/api/v1/files/environments/env-1/buckets/bkt-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.GetBucket(context.Background(), "env-1", "bkt-1")
			return err
		},
	},
	{
		id:   "files-api DELETE /api/v1/files/environments/{envId}/buckets/{bucketId}",
		path: "/api/v1/files/environments/env-1/buckets/bkt-1",
		call: func(e *surfaceEnv) error {
			return e.client.Files.DeleteBucket(context.Background(), "env-1", "bkt-1")
		},
	},
	{
		id:   "files-api PUT /api/v1/files/environments/{envId}/buckets/{bucketId}/versioning",
		path: "/api/v1/files/environments/env-1/buckets/bkt-1/versioning",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.UpdateBucketVersioning(context.Background(), "env-1", "bkt-1", UpdateBucketVersioningRequest{
				Versioning: "enabled",
			})
			return err
		},
	},
	{
		id:   "files-api GET /api/v1/files/environments/{envId}/buckets/{bucketId}/versions",
		path: "/api/v1/files/environments/env-1/buckets/bkt-1/versions",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.ListBucketVersions(context.Background(), "env-1", "bkt-1", ListBucketVersionsOptions{
				Prefix: "docs/", KeyMarker: "k1", VersionIDMarker: "v1", Limit: 100,
			})
			return err
		},
	},
	{
		id:   "files-api POST /api/v1/files/environments/{envId}/buckets/{bucketId}/restore",
		path: "/api/v1/files/environments/env-1/buckets/bkt-1/restore",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.RestoreBucketObject(context.Background(), "env-1", "bkt-1", RestoreBucketObjectRequest{
				Key: "docs/a.pdf", VersionID: "v1", Confirm: true,
			})
			return err
		},
	},
	{
		id:   "files-api GET /api/v1/files/environments/{envId}/buckets/{bucketId}/credentials",
		path: "/api/v1/files/environments/env-1/buckets/bkt-1/credentials",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.ListBucketCredentials(context.Background(), "env-1", "bkt-1")
			return err
		},
	},
	{
		id:   "files-api POST /api/v1/files/environments/{envId}/buckets/{bucketId}/credentials",
		path: "/api/v1/files/environments/env-1/buckets/bkt-1/credentials",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.IssueBucketCredential(context.Background(), "env-1", "bkt-1")
			return err
		},
	},
	{
		id:   "files-api DELETE /api/v1/files/environments/{envId}/buckets/{bucketId}/credentials/{credentialId}",
		path: "/api/v1/files/environments/env-1/buckets/bkt-1/credentials/cred-1",
		call: func(e *surfaceEnv) error {
			return e.client.Files.RevokeBucketCredential(context.Background(), "env-1", "bkt-1", "cred-1")
		},
	},

	// Files API: managed SQLite backups (10)
	{
		id:   "files-api POST /api/v1/files/environments/{envId}/sqlite-backups",
		path: "/api/v1/files/environments/env-1/sqlite-backups",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.CreateSqliteBackup(context.Background(), "env-1", SqliteBackupCreateRequest{
				Name:       "orders-db",
				DBPathHint: "/data/orders.db",
			})
			return err
		},
	},
	{
		id:   "files-api GET /api/v1/files/environments/{envId}/sqlite-backups",
		path: "/api/v1/files/environments/env-1/sqlite-backups",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.ListSqliteBackups(context.Background(), "env-1")
			return err
		},
	},
	{
		id:   "files-api GET /api/v1/files/environments/{envId}/sqlite-backups/health",
		path: "/api/v1/files/environments/env-1/sqlite-backups/health",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.GetSqliteBackupsHealth(context.Background(), "env-1")
			return err
		},
	},
	{
		id:   "files-api GET /api/v1/files/environments/{envId}/sqlite-backups/{backupId}",
		path: "/api/v1/files/environments/env-1/sqlite-backups/bkp-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.GetSqliteBackup(context.Background(), "env-1", "bkp-1")
			return err
		},
	},
	{
		id:   "files-api DELETE /api/v1/files/environments/{envId}/sqlite-backups/{backupId}",
		path: "/api/v1/files/environments/env-1/sqlite-backups/bkp-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.DeleteSqliteBackup(context.Background(), "env-1", "bkp-1")
			return err
		},
	},
	{
		id:   "files-api POST /api/v1/files/environments/{envId}/sqlite-backups/{backupId}/credentials",
		path: "/api/v1/files/environments/env-1/sqlite-backups/bkp-1/credentials",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.RotateSqliteBackupCredential(context.Background(), "env-1", "bkp-1")
			return err
		},
	},
	{
		id:   "files-api DELETE /api/v1/files/environments/{envId}/sqlite-backups/{backupId}/credentials/{credentialId}",
		path: "/api/v1/files/environments/env-1/sqlite-backups/bkp-1/credentials/cred-1",
		call: func(e *surfaceEnv) error {
			return e.client.Files.RevokeSqliteBackupCredential(context.Background(), "env-1", "bkp-1", "cred-1")
		},
	},
	{
		id:   "files-api POST /api/v1/files/environments/{envId}/sqlite-backups/{backupId}/downloads",
		path: "/api/v1/files/environments/env-1/sqlite-backups/bkp-1/downloads",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.RequestSqliteBackupDownload(context.Background(), "env-1", "bkp-1", SqliteBackupRequestDownloadRequest{
				TargetTimestamp: "2026-12-30T14:30:00Z",
			})
			return err
		},
	},
	{
		id:   "files-api GET /api/v1/files/environments/{envId}/sqlite-backups/{backupId}/operations",
		path: "/api/v1/files/environments/env-1/sqlite-backups/bkp-1/operations",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.ListSqliteBackupOperations(context.Background(), "env-1", "bkp-1")
			return err
		},
	},
	{
		id:   "files-api POST /api/v1/files/environments/{envId}/sqlite-backups/{backupId}/verify",
		path: "/api/v1/files/environments/env-1/sqlite-backups/bkp-1/verify",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Files.TriggerSqliteBackupVerify(context.Background(), "env-1", "bkp-1")
			return err
		},
	},

	// Notification API: environment notifications & captured messages (14)
	{
		id:   "notification-api POST /v1/notifications/environments/{environmentId}/templates",
		path: "/v1/notifications/environments/env-1/templates",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppNotifications.CreateAppNotificationTemplate(context.Background(), "env-1", CreateAppNotificationTemplateRequest{
				TemplateKey: "appt", Channel: "email", BodyTemplate: "hi {{name}}", DeclaredVariables: []string{"name"},
			})
			return err
		},
	},
	{
		id:   "notification-api GET /v1/notifications/environments/{environmentId}/templates",
		path: "/v1/notifications/environments/env-1/templates",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppNotifications.ListAppNotificationTemplates(context.Background(), "env-1")
			return err
		},
	},
	{
		id:   "notification-api GET /v1/notifications/environments/{environmentId}/templates/{templateKey}",
		path: "/v1/notifications/environments/env-1/templates/appt",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppNotifications.GetAppNotificationTemplate(context.Background(), "env-1", "appt", 1)
			return err
		},
	},
	{
		id:   "notification-api GET /v1/notifications/environments/{environmentId}/templates/{templateKey}/versions/{version}",
		path: "/v1/notifications/environments/env-1/templates/appt/versions/1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppNotifications.GetAppNotificationTemplateVersion(context.Background(), "env-1", "appt", 1)
			return err
		},
	},
	{
		id:   "notification-api POST /v1/notifications/environments/{environmentId}/preview",
		path: "/v1/notifications/environments/env-1/preview",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppNotifications.PreviewAppNotificationTemplate(context.Background(), "env-1", AppNotificationPreviewRequest{
				TemplateKey: "appt", Variables: map[string]any{"name": "Alice"},
			})
			return err
		},
	},
	{
		id:   "notification-api POST /v1/notifications/environments/{environmentId}/templates/{templateKey}/preview",
		path: "/v1/notifications/environments/env-1/templates/appt/preview",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppNotifications.PreviewAppNotificationTemplateByKey(context.Background(), "env-1", "appt", AppNotificationPreviewRequest{
				Variables: map[string]any{"name": "Alice"},
			})
			return err
		},
	},
	{
		id:   "notification-api GET /v1/notifications/environments/{environmentId}/sms-provider",
		path: "/v1/notifications/environments/env-1/sms-provider",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppNotifications.GetAppSMSProvider(context.Background(), "env-1")
			return err
		},
	},
	{
		id:   "notification-api PUT /v1/notifications/environments/{environmentId}/sms-provider",
		path: "/v1/notifications/environments/env-1/sms-provider",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppNotifications.UpsertAppSMSProvider(context.Background(), "env-1", UpsertAppSMSProviderRequest{
				ProviderSlug: "bulksms", SecretID: "sec-1",
			})
			return err
		},
	},
	{
		id:   "notification-api POST /v1/notifications/environments/{environmentId}/send",
		path: "/v1/notifications/environments/env-1/send",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppNotifications.SendAppNotification(context.Background(), "env-1", SendAppNotificationRequest{
				TemplateKey: "appt", SourceKey: "src-1", RecipientEmail: "a@example.com",
			})
			return err
		},
	},
	{
		id:   "notification-api POST /v1/notifications/environments/{environmentId}/cancel",
		path: "/v1/notifications/environments/env-1/cancel",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppNotifications.CancelAppNotification(context.Background(), "env-1", CancelAppNotificationRequest{
				SourceKey: "src-1",
			})
			return err
		},
	},
	{
		id:   "notification-api GET /v1/notifications/environments/{environmentId}/deliveries/{sourceKey}",
		path: "/v1/notifications/environments/env-1/deliveries/src-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppNotifications.GetAppNotificationStatus(context.Background(), "env-1", "src-1")
			return err
		},
	},
	{
		id:   "notification-api GET /v1/notifications/environments/{environmentId}/captured-messages",
		path: "/v1/notifications/environments/env-1/captured-messages",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppNotifications.ListCapturedMessages(
				context.Background(), "env-1", ListCapturedMessagesChannelEmail, "a@example.com",
				time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), 20,
			)
			return err
		},
	},
	{
		id:   "notification-api GET /v1/notifications/environments/{environmentId}/captured-messages/{messageId}",
		path: "/v1/notifications/environments/env-1/captured-messages/msg-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppNotifications.GetCapturedMessage(context.Background(), "env-1", "msg-1")
			return err
		},
	},
	{
		id:   "notification-api DELETE /v1/notifications/environments/{environmentId}/captured-messages",
		path: "/v1/notifications/environments/env-1/captured-messages",
		call: func(e *surfaceEnv) error {
			_, err := e.client.AppNotifications.ClearCapturedMessages(context.Background(), "env-1")
			return err
		},
	},

	// Project Secrets API (5)
	{
		id:   "project-secrets PUT /api/v1/project-secrets/projects/{projectId}/environments/{envId}/secrets/{name}",
		path: "/api/v1/project-secrets/projects/proj-1/environments/env-1/secrets/openai-key",
		call: func(e *surfaceEnv) error {
			_, err := e.client.ProjectSecrets.PutProjectSecret(context.Background(), "proj-1", "env-1", "openai-key", PutProjectSecretRequest{
				CompanyID: "co-1", Purpose: "vision", Value: "sk-test",
			})
			return err
		},
	},
	{
		id:   "project-secrets GET /api/v1/project-secrets/projects/{projectId}/environments/{envId}/secrets",
		path: "/api/v1/project-secrets/projects/proj-1/environments/env-1/secrets",
		call: func(e *surfaceEnv) error {
			_, err := e.client.ProjectSecrets.ListProjectSecrets(context.Background(), "proj-1", "env-1", "co-1")
			return err
		},
	},
	{
		id:   "project-secrets DELETE /api/v1/project-secrets/projects/{projectId}/environments/{envId}/secrets/{secretId}",
		path: "/api/v1/project-secrets/projects/proj-1/environments/env-1/secrets/sec-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.ProjectSecrets.DeleteProjectSecret(context.Background(), "proj-1", "env-1", "sec-1", "co-1")
			return err
		},
	},
	{
		id:   "project-secrets POST /api/v1/project-secrets/projects/{projectId}/environments/{envId}/secrets/{secretId}/bindings",
		path: "/api/v1/project-secrets/projects/proj-1/environments/env-1/secrets/sec-1/bindings",
		call: func(e *surfaceEnv) error {
			_, err := e.client.ProjectSecrets.CreateProjectSecretBinding(context.Background(), "proj-1", "env-1", "sec-1", CreateProjectSecretBindingRequest{
				CompanyID: "co-1", ConsumerService: "processing-api", ScopeRef: "processing_vision_openai",
			})
			return err
		},
	},
	{
		id:   "project-secrets DELETE /api/v1/project-secrets/projects/{projectId}/environments/{envId}/secrets/{secretId}/bindings/{bindingId}",
		path: "/api/v1/project-secrets/projects/proj-1/environments/env-1/secrets/sec-1/bindings/bnd-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.ProjectSecrets.RevokeProjectSecretBinding(context.Background(), "proj-1", "env-1", "sec-1", "bnd-1", "co-1")
			return err
		},
	},

	// Processing API (8)
	{
		id:   "processing-api POST /api/v1/processing/environments/{environmentId}/jobs",
		path: "/api/v1/processing/environments/env-1/jobs",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.CreateAppProcessingJob(context.Background(), "env-1", AppProcessingCreateJobRequest{
				FileID: "file-1", OrganisationID: "org-1", Mode: AppProcessingModeAuto,
			})
			return err
		},
	},
	{
		id:   "processing-api GET /api/v1/processing/environments/{environmentId}/jobs",
		path: "/api/v1/processing/environments/env-1/jobs",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.ListAppProcessingJobsPage(context.Background(), "env-1", AppProcessingListJobsOptions{
				OrganisationID: "org-1", Limit: 25, Offset: 5,
			})
			return err
		},
	},
	{
		id:   "processing-api GET /api/v1/processing/environments/{environmentId}/jobs/{jobId}",
		path: "/api/v1/processing/environments/env-1/jobs/job-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.GetAppProcessingJob(context.Background(), "env-1", "job-1", "org-1")
			return err
		},
	},
	{
		id:   "processing-api GET /api/v1/processing/environments/{environmentId}/status",
		path: "/api/v1/processing/environments/env-1/status",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.GetAppProcessingStatus(context.Background(), "env-1")
			return err
		},
	},
	{
		id:   "processing-api POST /api/v1/processing/environments/{environmentId}/candidates/merge",
		path: "/api/v1/processing/environments/env-1/candidates/merge",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.MergeAppProcessingCandidates(context.Background(), "env-1", AppProcessingMergeCandidatesRequest{
				OrganisationID: "org-1", SourceResultUUIDs: []string{"r1", "r2"},
			})
			return err
		},
	},
	{
		id:   "processing-api GET /api/v1/processing/environments/{environmentId}/config",
		path: "/api/v1/processing/environments/env-1/config",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.GetAppProcessingConfig(context.Background(), "env-1")
			return err
		},
	},
	{
		id:   "processing-api PUT /api/v1/processing/environments/{environmentId}/config",
		path: "/api/v1/processing/environments/env-1/config",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.UpdateAppProcessingConfig(context.Background(), "env-1", AppProcessingUpdateConfigRequest{
				VisionOptedIn: true, MonthlyCapMicrosUSD: 25000000,
			})
			return err
		},
	},
	{
		id:   "processing-api GET /api/v1/processing/environments/{environmentId}/usage",
		path: "/api/v1/processing/environments/env-1/usage",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.GetAppProcessingUsage(context.Background(), "env-1", AppProcessingUsageOptions{
				Month: "2026-12", OrganisationID: "org-1",
			})
			return err
		},
	},

	// Admin environment runtime, dev helpers, approvals and sign-in reset (12)
	{
		id:   "admin-api POST /api/v1/admin/environments/{environmentId}/audit-events",
		path: "/api/v1/admin/environments/env-1/audit-events",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.RecordEnvironmentAuditEvents(context.Background(), "env-1", AppAuditEventBatch{
				Events: []AppAuditEvent{{
					EventID: "evt-1", Action: "task.created", ResourceType: "task",
					Outcome: AppAuditEventOutcomeSuccess, OccurredAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
				}},
			})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/environments/{environmentId}/usage",
		path: "/api/v1/admin/environments/env-1/usage",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.RecordEnvironmentUsage(context.Background(), "env-1", AppUsageBatch{
				Facts: []AppUsageFact{{
					Sequence: 1, Meter: "tasks", Unit: "count", Quantity: 1,
					OccurredAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
				}},
			})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/environments/{environmentId}/principal-authority",
		path: "/api/v1/admin/environments/env-1/principal-authority",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.CheckEnvironmentPrincipalAuthority(context.Background(), "env-1", AppPrincipalAuthorityRequest{
				OrganisationID: "org-1", PrincipalID: "user-1",
			})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/environments/{environmentId}/dev-sessions",
		path: "/api/v1/admin/environments/env-1/dev-sessions",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AuthProjects.CreateEnvironmentDevSession(context.Background(), "env-1", DevSessionCreateRequest{
				Label: "local", Services: []string{"files", "notifications"},
			}, AuthProjectRequestOptions{})
			return err
		},
	},
	{
		id:   "admin-api DELETE /api/v1/admin/environments/{environmentId}/dev-sessions/{clientId}",
		path: "/api/v1/admin/environments/env-1/dev-sessions/client-1",
		call: func(e *surfaceEnv) error {
			return e.client.Admin.AuthProjects.DeleteEnvironmentDevSession(context.Background(), "env-1", "client-1", AuthProjectRequestOptions{})
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/auth-projects/{projectId}/environments/{environmentId}/dev-sample-people",
		path: "/api/v1/admin/auth-projects/proj-1/environments/env-1/dev-sample-people",
		call: func(e *surfaceEnv) error {
			reset := true
			_, err := e.client.Admin.AuthProjects.SeedAuthProjectDevSamplePeople(context.Background(), "proj-1", "env-1", DevSamplePeopleRequest{
				Reset: &reset,
			}, AuthProjectRequestOptions{})
			return err
		},
	},
}
