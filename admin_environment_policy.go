package custd

// Validate refuses an update that leaves autoCreateEnvironments unset: the server has no unchanged value for it.
func (r EnvironmentPolicyUpdateRequest) Validate() error {
	if r.AutoCreateEnvironments == nil {
		return validationErrorf("custd: environment policy update requires autoCreateEnvironments")
	}
	return nil
}
