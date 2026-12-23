package custd

// The problem codes the admission and lifecycle routes answer with. Each is stable, so a caller
// branches on the parsed problem instead of the detail text: errors.As(err, &requestErr) then
// requestErr.Problem.Code. A code this SDK does not name is still readable the same way.
const (
	// AuthProjectDomainCapacityExhaustedCode is the 409 an admit carries when every installed
	// realm slot is claimed by a live realm or quarantined by a retirement. Admitting again is a
	// no-op rather than a second attempt, so the operator frees capacity or raises it instead.
	AuthProjectDomainCapacityExhaustedCode = "auth_domain_capacity_exhausted"
	// AuthProjectDomainPausedCode is the 409 an admit or bind carries for a realm the operator
	// paused. Admission never clears the hold.
	AuthProjectDomainPausedCode = "auth_domain_paused"
	// AuthProjectDomainRetiringCode is the 409 a mutation carries while the realm is being retired.
	AuthProjectDomainRetiringCode = "auth_domain_retiring"
	// AuthProjectDomainRetiredCode is the terminal 409: a retired realm never binds or admits again.
	AuthProjectDomainRetiredCode = "auth_domain_retired"
	// AuthProjectDomainSlotUninstalledCode is the 409 an admit carries when the stored claim names
	// a realm slot this deployment no longer installs. The claim is not silently moved.
	AuthProjectDomainSlotUninstalledCode = "auth_domain_slot_uninstalled"
	// AuthProjectDomainNotBoundCode is the 404 a read or mutation carries when the environment
	// holds no reservation.
	AuthProjectDomainNotBoundCode = "auth_domain_not_bound"
	// AuthProjectDomainConflictCode is the 409 a bind or admit carries when the reservation
	// conflicts with another binding, or when the stored claim disagrees with the reservation row.
	AuthProjectDomainConflictCode = "auth_domain_conflict"
	// AuthProjectDomainBusyCode is the 409 an operation carries while reconciliation is already
	// running. Read the domain again once it finishes.
	AuthProjectDomainBusyCode = "auth_domain_busy"
	// AuthProjectDomainUnverifiedCode is the 422 a bind carries for a host no proven company domain of
	// the company covers. The problem names the company domain to prove first.
	AuthProjectDomainUnverifiedCode = "auth_domain_unverified"
	// AuthProjectDomainUnavailableCode is the 503 a deployment answers when it cannot provision
	// authentication domains at all.
	AuthProjectDomainUnavailableCode = "auth_domain_unavailable"
)
