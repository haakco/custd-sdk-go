package custd

import "strings"

// authProjectOwningUserHeader names the platform user a machine credential acts
// for (services/admin-api/cmd/api/admin_auth_project.go:76). Custd validates the
// named user as a live member of the machine caller's own company, so a machine
// caller must send it; a human administrator's token subject is the actor and
// leaves it unset.
const authProjectOwningUserHeader = "X-Custd-Owning-User-UUID"

// AuthProjectRequestOptions carries what every project-auth control-plane call
// needs beyond its typed request body.
//
// OwningUserUUID is sent as X-Custd-Owning-User-UUID. A machine credential must
// name the platform user it acts for or Custd refuses the call with 403; a human
// administrator leaves it empty.
//
// IdempotencyKey is sent as Idempotency-Key on the operations Custd makes
// retry-safe (create project, revoke one session, revoke all sessions). Custd
// requires it on those routes, so the SDK rejects an empty key before sending.
type AuthProjectRequestOptions struct {
	OwningUserUUID string
	IdempotencyKey string
}

// headers leaves out a blank owning user, because a human administrator's own token subject is the actor.
func (o AuthProjectRequestOptions) headers() map[string]string {
	return map[string]string{
		authProjectOwningUserHeader: strings.TrimSpace(o.OwningUserUUID),
		idempotencyKeyHeader:        strings.TrimSpace(o.IdempotencyKey),
	}
}
