package custd

// The problem codes the sign-in domain routes answer with. Each is stable, so a caller
// branches on the parsed problem instead of the detail text: errors.As(err, &requestErr) then
// requestErr.Problem.Code. A code this SDK does not name is still readable the same way.
const (
	// AuthProjectDomainCapacityExhaustedCode is the 409 an older Custd answered when it had no free slot.
	// Custd now accepts the address and it waits for a slot, so a current Custd never sends this code.
	AuthProjectDomainCapacityExhaustedCode = "auth_domain_capacity_exhausted"
	// AuthProjectDomainLimitReachedCode is the 409 a bind or mint carries when the company holds as many
	// login addresses as it may. Problem.Used and Problem.Limit hold the counts. Retrying does not help
	// until an address is released or the limit is raised.
	AuthProjectDomainLimitReachedCode = "auth_domain_limit_reached"
	// AuthProjectDomainSetUpTooOftenCode is the 409 a bind or mint carries when a name, or the company's
	// names together, was removed and set up again too often this week. Problem.RetryAt says when it is
	// possible again.
	AuthProjectDomainSetUpTooOftenCode = "auth_domain_set_up_too_often"
	// AuthProjectDomainPausedCode is the 409 an admit or bind carries for a realm the operator
	// paused. Admission never clears the hold.
	AuthProjectDomainPausedCode = "auth_domain_paused"
	// AuthProjectDomainRetiringCode is the 409 a mutation carries while the realm is being retired.
	AuthProjectDomainRetiringCode = "auth_domain_retiring"
	// AuthProjectDomainRetiredCode is the 409 for an environment whose address was removed. Bind or mint
	// one to turn sign-in on again.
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
	// AuthProjectDomainImageOverrideActiveCode is the 409 a new incident image override carries while
	// the realm already holds one.
	AuthProjectDomainImageOverrideActiveCode = "auth_domain_image_override_active"
	// AuthProjectDomainImageOverrideSpentCode is the 409 an override carries until the realm serves a
	// forward release after its last one.
	AuthProjectDomainImageOverrideSpentCode = "auth_domain_image_override_spent"
	// AuthProjectDomainImageOverrideNotFoundCode is the 404 a clear carries when the realm holds none.
	AuthProjectDomainImageOverrideNotFoundCode = "auth_domain_image_override_not_found"
	// AuthProjectDomainImageOverrideInvalidCode is the 422 for an override that does not name one
	// component, one exact image and an expiry within 24 hours.
	AuthProjectDomainImageOverrideInvalidCode = "auth_domain_image_override_invalid"
)
