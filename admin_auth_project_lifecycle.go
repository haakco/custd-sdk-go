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

// AuthProjectLoginAddressHeldCode is the 409 an environment or project delete carries while an environment
// still has a login address. Nothing was deleted; remove the address first.
const AuthProjectLoginAddressHeldCode = "login_address_held"

// AuthProjectLinkedSiteChangedCode is the 409 a delete carries when a named Site is not one the client
// linked to what is being deleted. Read the deletion preview again.
const AuthProjectLinkedSiteChangedCode = "linked_site_changed"

// AuthProjectEnvironmentHoldsDirectoryStoreCode is the 409 an environment delete carries while the cleanup
// of an owned provider client is still observed. Offboard the environment to finish it.
const AuthProjectEnvironmentHoldsDirectoryStoreCode = "environment_holds_directory_store"

// AuthProjectHoldsDirectoryStoreCode is the 409 a project delete carries while the cleanup of an owned
// provider client is still observed for one of its environments. Offboard that environment to finish it.
const AuthProjectHoldsDirectoryStoreCode = "project_holds_directory_store"
