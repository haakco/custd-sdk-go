package custd

// AuthProjectHostingRemovalIncompleteCode is the problem code an environment or
// project delete carries when its hosted application was only partly removed.
// Nothing else was deleted, so repeating the same delete finishes the removal.
// Branch on it with errors.As(err, &requestErr) and requestErr.Problem.Code.
const AuthProjectHostingRemovalIncompleteCode = "hosting_removal_incomplete"

// AuthProjectEnvironmentDeletingCode is the problem code a 409 carries when a
// release write reaches an environment whose deletion has started. Repeat the
// delete to finish it; the environment accepts no further releases.
const AuthProjectEnvironmentDeletingCode = "environment_deleting"
