package custd

import (
	"encoding/json"
	"fmt"
	"log/slog"
)

// AppItemKindPlan is the app item kind for finish-to-start dependency plans.
const AppItemKindPlan AppItemKind = "plan"

// AppForecastInterval aliases MeasurementForecastInterval for plan part completion intervals.
type AppForecastInterval = MeasurementForecastInterval

// AppPlanPart is one part in an app item plan's finish-to-start dependency graph.
type AppPlanPart struct {
	ItemUUID      string   `json:"itemUuid"`
	Required      bool     `json:"required"`
	Prerequisites []string `json:"prerequisites"`
	// Missing is true when the referenced item has expired or been deleted.
	Missing bool `json:"missing,omitempty"`
	// DurationMinDays is the minimum days the part takes once its prerequisites finish (for waiting parts).
	DurationMinDays *float64 `json:"durationMinDays,omitempty"`
	// DurationMaxDays is the maximum days the part takes once its prerequisites finish (for waiting parts).
	DurationMaxDays *float64 `json:"durationMaxDays,omitempty"`
	// DurationStartedAt is the RFC 3339 UTC timestamp when a duration-only part (with no prerequisites) started waiting.
	DurationStartedAt string `json:"durationStartedAt,omitempty"`
}

// AppItemPlan is the plan payload of a plan app item (mirrors AppPlan in sdk-js/src/app-items.ts;
// named AppItemPlan here because AppPlan is the environment entitlements/billing plan).
type AppItemPlan struct {
	Name     string        `json:"name,omitempty"`
	Revision int64         `json:"revision"`
	Deadline string        `json:"deadline,omitempty"`
	Parts    []AppPlanPart `json:"parts"`
}

// AppPlanProgressPoint is one observed completion count on a plan forecast timeline.
type AppPlanProgressPoint struct {
	At        string `json:"at"`
	Completed int    `json:"completed"`
}

// AppPlanProgressBand is one projected completion band on a plan forecast timeline.
type AppPlanProgressBand struct {
	At     string  `json:"at"`
	Lower  float64 `json:"lower"`
	Median float64 `json:"median"`
	Upper  float64 `json:"upper"`
}

// AppPlanPartForecast reports per-part completion and critical-path statistics within a plan forecast.
type AppPlanPartForecast struct {
	ItemUUID             string               `json:"itemUuid"`
	Required             bool                 `json:"required"`
	CriticalPathFraction float64              `json:"criticalPathFraction"`
	CompletedAt          string               `json:"completedAt,omitempty"`
	CompletionMedian     string               `json:"completionMedian,omitempty"`
	CompletionInterval   *AppForecastInterval `json:"completionInterval,omitempty"`
	HorizonMissFraction  *float64             `json:"horizonMissFraction,omitempty"`
}

// AppPlanForecast is the completion forecast of an app item plan.
type AppPlanForecast struct {
	Revision            int64    `json:"revision"`
	AsOf                string   `json:"asOf"`
	Horizon             string   `json:"horizon"`
	Model               string   `json:"model"`
	RequiredParts       int      `json:"requiredParts"`
	CompletedParts      int      `json:"completedParts"`
	CanceledParts       int      `json:"canceledParts"`
	MissingParts        []string `json:"missingParts"`
	DeadlineProbability *float64 `json:"deadlineProbability,omitempty"`
	Median              string   `json:"median,omitempty"`
	// PreviousMedian is the median of the immediately preceding stored forecast, when available.
	PreviousMedian      string                 `json:"previousMedian,omitempty"`
	Lower               string                 `json:"lower,omitempty"`
	Upper               string                 `json:"upper,omitempty"`
	HorizonMissFraction *float64               `json:"horizonMissFraction,omitempty"`
	ObservedProgress    []AppPlanProgressPoint `json:"observedProgress,omitempty"`
	ProjectedProgress   []AppPlanProgressBand  `json:"projectedProgress,omitempty"`
	Parts               []AppPlanPartForecast  `json:"parts,omitempty"`
}

// AppPlanPartUpdate is one part inside AppPlanUpdate.
type AppPlanPartUpdate struct {
	ItemUUID      string   `json:"itemUuid"`
	Required      bool     `json:"required"`
	Prerequisites []string `json:"prerequisites"`
	// Missing is true when the referenced item has expired or been deleted.
	Missing bool `json:"missing,omitempty"`
	// LinkToken is needed only when adding a part that the signed-in caller does not own.
	LinkToken string `json:"linkToken,omitempty"`
	// DurationMinDays is the minimum days the part takes once its prerequisites finish (for waiting parts).
	DurationMinDays *float64 `json:"durationMinDays,omitempty"`
	// DurationMaxDays is the maximum days the part takes once its prerequisites finish (for waiting parts).
	DurationMaxDays *float64 `json:"durationMaxDays,omitempty"`
	// DurationStartedAt is the RFC 3339 UTC timestamp when a duration-only part (with no prerequisites) started waiting.
	DurationStartedAt *string `json:"durationStartedAt,omitempty"`
}

// String hides the secrets the value holds.
func (v AppPlanPartUpdate) String() string {
	type plain AppPlanPartUpdate
	if v.LinkToken != "" {
		v.LinkToken = hiddenSecret
	}
	return fmt.Sprintf("%+v", plain(v))
}

// GoString hides the secrets the value holds.
func (v AppPlanPartUpdate) GoString() string { return v.String() }

// LogValue hides the secrets the value holds.
func (v AppPlanPartUpdate) LogValue() slog.Value { return slog.StringValue(v.String()) }

// MarshalJSON sends a list that is not set as an empty one.
func (v AppPlanPartUpdate) MarshalJSON() ([]byte, error) {
	type plain AppPlanPartUpdate
	if v.Prerequisites == nil {
		v.Prerequisites = []string{}
	}
	return json.Marshal(plain(v))
}

// AppPlanUpdate updates an app item plan's deadline and parts with optimistic concurrency.
type AppPlanUpdate struct {
	ExpectedRevision int64               `json:"expectedRevision"`
	Deadline         *string             `json:"deadline,omitempty"`
	Parts            []AppPlanPartUpdate `json:"parts"`
}

// String hides the secrets the value holds.
func (v AppPlanUpdate) String() string {
	type plain AppPlanUpdate
	return fmt.Sprintf("%+v", plain(v))
}

// GoString hides the secrets the value holds.
func (v AppPlanUpdate) GoString() string { return v.String() }

// LogValue hides the secrets the value holds.
func (v AppPlanUpdate) LogValue() slog.Value { return slog.StringValue(v.String()) }

// MarshalJSON sends a list that is not set as an empty one.
func (v AppPlanUpdate) MarshalJSON() ([]byte, error) {
	type plain AppPlanUpdate
	if v.Parts == nil {
		v.Parts = []AppPlanPartUpdate{}
	}
	return json.Marshal(plain(v))
}
