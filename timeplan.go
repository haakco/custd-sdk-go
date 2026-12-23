package custd

import "fmt"

// TimePlanRedistributionProportionalCurrent is the mode a definition uses when it names none.
const TimePlanRedistributionProportionalCurrent = "proportional_current"

// UnmarshalJSON reads a definition stored without a redistribution mode as proportional_current.
func (d *TimePlanDefinition) UnmarshalJSON(data []byte) error {
	type timePlanDefinitionAlias TimePlanDefinition
	decoded := timePlanDefinitionAlias{RedistributionMode: TimePlanRedistributionProportionalCurrent}
	if err := unmarshalResponse(data, &decoded); err != nil {
		return err
	}
	*d = TimePlanDefinition(decoded)
	return nil
}

// Validate checks the closed metadata contract before it crosses the HTTP boundary.
func (s *TimePlanAnnotationSchema) Validate() error {
	if s == nil {
		return nil
	}
	if len(s.AllowedTypes) > 4 || len(s.Fields) > 6 {
		return fmt.Errorf("custd: time-plan annotation schema has too many values")
	}
	seenTypes := make(map[TimePlanAnnotationType]struct{}, len(s.AllowedTypes))
	for _, value := range s.AllowedTypes {
		if value != TimePlanAnnotationNote && value != TimePlanAnnotationMarker &&
			value != TimePlanAnnotationDecision && value != TimePlanAnnotationAction {
			return fmt.Errorf("custd: time-plan annotation schema contains an unsupported type")
		}
		if _, exists := seenTypes[value]; exists {
			return fmt.Errorf("custd: time-plan annotation schema types must be unique")
		}
		seenTypes[value] = struct{}{}
	}
	seenFields := make(map[TimePlanAnnotationField]struct{}, len(s.Fields))
	for _, value := range s.Fields {
		if value != TimePlanAnnotationText && value != TimePlanAnnotationMarkerLabel &&
			value != TimePlanAnnotationDecisionStatus && value != TimePlanAnnotationAssigneeRef &&
			value != TimePlanAnnotationDueDate && value != TimePlanAnnotationActionStatus {
			return fmt.Errorf("custd: time-plan annotation schema contains an unsupported field")
		}
		if _, exists := seenFields[value]; exists {
			return fmt.Errorf("custd: time-plan annotation schema fields must be unique")
		}
		seenFields[value] = struct{}{}
	}
	return nil
}

// Validate checks the exactly-one trigger, bounds, and closed severity enum.
func (c *TimePlanThresholdCue) Validate() error {
	if c == nil {
		return fmt.Errorf("custd: time-plan threshold cue is required")
	}
	if (c.RemainingMS == nil) == (c.RemainingFractionBPS == nil) {
		return fmt.Errorf("custd: time-plan threshold cue must have one remaining threshold")
	}
	if c.RemainingMS != nil && (*c.RemainingMS < 0 || *c.RemainingMS > 2_419_200_000) {
		return fmt.Errorf("custd: time-plan remainingMs is out of range")
	}
	if c.RemainingFractionBPS != nil && (*c.RemainingFractionBPS < 0 || *c.RemainingFractionBPS > 10_000) {
		return fmt.Errorf("custd: time-plan remainingFractionBps is out of range")
	}
	if c.Severity != TimePlanThresholdInfo && c.Severity != TimePlanThresholdWarning &&
		c.Severity != TimePlanThresholdCritical {
		return fmt.Errorf("custd: time-plan threshold cue severity is invalid")
	}
	return nil
}

// Validate checks the typed definition metadata and every nested DTO.
func (d *TimePlanDefinition) Validate() error {
	if d == nil {
		return fmt.Errorf("custd: time-plan definition is required")
	}
	if d.AnnotationSchema != nil {
		if err := d.AnnotationSchema.Validate(); err != nil {
			return err
		}
	}
	if len(d.ThresholdCues) > 16 {
		return fmt.Errorf("custd: time-plan thresholdCues cannot contain more than 16 values")
	}
	seenTriggers := make(map[string]struct{}, len(d.ThresholdCues))
	for index := range d.ThresholdCues {
		cue := &d.ThresholdCues[index]
		if err := cue.Validate(); err != nil {
			return fmt.Errorf("custd: time-plan threshold cue %d: %w", index, err)
		}
		var trigger string
		switch {
		case cue.RemainingMS != nil:
			trigger = fmt.Sprintf("ms:%d", *cue.RemainingMS)
		case cue.RemainingFractionBPS != nil:
			trigger = fmt.Sprintf("bps:%d", *cue.RemainingFractionBPS)
		default:
			return fmt.Errorf("custd: time-plan threshold cue must have one remaining threshold")
		}
		if _, exists := seenTriggers[trigger]; exists {
			return fmt.Errorf("custd: time-plan thresholdCues must not contain duplicate triggers")
		}
		seenTriggers[trigger] = struct{}{}
	}
	for _, block := range d.Blocks {
		if block.Basis != "absolute" && block.Basis != "horizon_fraction" && block.Basis != "remainder_weight" {
			return fmt.Errorf("custd: time-plan block basis is invalid")
		}
	}
	return nil
}
