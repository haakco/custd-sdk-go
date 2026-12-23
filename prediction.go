package custd

// Validate refuses a version without a definition, which the server would store as null.
func (r PredictionVersionPublishRequest) Validate() error {
	if len(r.Definition) == 0 {
		return validationErrorf("custd: prediction version publish requires definition")
	}
	return nil
}

// Validate refuses a signal source without a configuration, which the server would store as null.
func (r PredictionSignalSourceCreateRequest) Validate() error {
	if r.Configuration == nil {
		return validationErrorf("custd: prediction signal source requires configuration")
	}
	return nil
}
