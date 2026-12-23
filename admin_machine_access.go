package custd

const (
	// ProblemCodeMachineAccessBlocked is the problem code of a request a machine access setting
	// refused; Problem.MachineAccess says which.
	ProblemCodeMachineAccessBlocked = "machine_access_blocked"
	// ProblemCodeMachineAccessUnavailable is the problem code when the policy could not be read.
	// It is a bounded retry, not a setting to change.
	ProblemCodeMachineAccessUnavailable = "machine_access_unavailable"
)
