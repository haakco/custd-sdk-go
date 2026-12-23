package custd

// The definition-math proof is produced by the server from its own allocator
// implementation. The expected vector values and the fixture vocabulary stay
// on the server: only the observed results cross this boundary.
const (
	TimePlanDefinitionMathProofSchemaVersion            = "time-plan.definition-math-proof.v1"
	TimePlanDefinitionMathProofSource                   = "admin-api.timeplans"
	TimePlanDefinitionMathProofConformanceSchemaVersion = "time-plan.conformance.v1"
	TimePlanDefinitionMathProofAllocatorVersion         = "largest-remainder.v1"
)
