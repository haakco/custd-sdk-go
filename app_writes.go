package custd

// An app's own running server sends Custd its audit events and usage with an
// app server credential. The app keeps its records; Custd keeps only names,
// ids, outcomes and quantities, which the tenant reads through the audit
// events read and the usage report.

// App audit outcomes. An app records what finished.
const (
	AppAuditOutcomeSuccess = "success"
	AppAuditOutcomeFailure = "failure"
	AppAuditOutcomeDenied  = "denied"
)

// Problem codes the app write routes answer with (409).
const (
	// ProblemCodeAppUsageMeterLimit refuses a usage batch that would register a meter past the
	// app's 32; nothing in the batch is stored.
	ProblemCodeAppUsageMeterLimit = "app_usage_meter_limit"
	// ProblemCodeAppServerCredentialLimit refuses a credential past the app's limit.
	ProblemCodeAppServerCredentialLimit = "app_server_credential_limit"
	// ProblemCodeAppAuditReplayChanged refuses a replayed audit event id with other content; the
	// batch is rolled back.
	ProblemCodeAppAuditReplayChanged = "app_audit_replay_changed"
)

// App principal authority reasons. Authorized is the only one that admits.
const (
	AppPrincipalAuthorized       = "authorized"
	AppPrincipalNotMember        = "not_member"
	AppPrincipalSuspended        = "suspended"
	AppPrincipalAppAccessRevoked = "app_access_revoked"
	AppPrincipalUnknown          = "unknown_principal"
)
