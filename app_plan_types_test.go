package custd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestAppItemPlanAndUpdateJSONRoundTrip(t *testing.T) {
	if AppItemKindPlan != "plan" {
		t.Fatalf("AppItemKindPlan = %q, want %q", AppItemKindPlan, "plan")
	}

	minDays := 3.0
	maxDays := 5.5
	deadline := "2026-12-11T00:00:00Z"
	startedAt := "2026-12-01T00:00:00Z"

	plan := AppItemPlan{
		Name:     "Launch",
		Revision: 2,
		Deadline: deadline,
		Parts: []AppPlanPart{
			{
				ItemUUID:      "11111111-2222-4333-8444-555555555555",
				Required:      false,
				Prerequisites: []string{},
			},
			{
				ItemUUID:          "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee",
				Required:          true,
				Prerequisites:     []string{"11111111-2222-4333-8444-555555555555"},
				Missing:           true,
				DurationMinDays:   &minDays,
				DurationMaxDays:   &maxDays,
				DurationStartedAt: startedAt,
			},
		},
	}

	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatalf("marshal AppItemPlan: %v", err)
	}

	var decodedMap map[string]any
	if err := json.Unmarshal(raw, &decodedMap); err != nil {
		t.Fatalf("unmarshal AppItemPlan map: %v", err)
	}
	if decodedMap["name"] != "Launch" || decodedMap["deadline"] != deadline {
		t.Fatalf("unexpected wire top-level fields: %v", decodedMap)
	}
	partsSlice, ok := decodedMap["parts"].([]any)
	if !ok || len(partsSlice) != 2 {
		t.Fatalf("unexpected wire parts: %v", decodedMap["parts"])
	}
	firstPart := partsSlice[0].(map[string]any)
	if _, exists := firstPart["missing"]; exists {
		t.Fatalf("expected missing=false to be omitted, got %v", firstPart)
	}
	if _, exists := firstPart["durationMinDays"]; exists {
		t.Fatalf("expected nil durationMinDays to be omitted, got %v", firstPart)
	}
	if _, exists := firstPart["durationStartedAt"]; exists {
		t.Fatalf("expected empty durationStartedAt to be omitted, got %v", firstPart)
	}
	secondPart := partsSlice[1].(map[string]any)
	if secondPart["durationMinDays"] != 3.0 || secondPart["durationMaxDays"] != 5.5 || secondPart["missing"] != true || secondPart["durationStartedAt"] != startedAt {
		t.Fatalf("unexpected waiting part wire payload: %v", secondPart)
	}

	var roundTripped AppItemPlan
	if err := json.Unmarshal(raw, &roundTripped); err != nil {
		t.Fatalf("unmarshal AppItemPlan: %v", err)
	}
	if !reflect.DeepEqual(roundTripped, plan) {
		t.Fatalf("round-trip AppItemPlan mismatch:\ngot:  %+v\nwant: %+v", roundTripped, plan)
	}

	// Explicit null duration bounds from JS decode cleanly to nil pointers / empty string.
	jsWire := `{"name":"Launch","revision":2,"deadline":"2026-12-11T00:00:00Z","parts":[` +
		`{"itemUuid":"11111111-2222-4333-8444-555555555555","required":false,"prerequisites":[],"missing":false,"durationMinDays":null,"durationMaxDays":null,"durationStartedAt":null}` +
		`]}`
	var fromJS AppItemPlan
	if err := json.Unmarshal([]byte(jsWire), &fromJS); err != nil {
		t.Fatalf("unmarshal JS wire AppItemPlan: %v", err)
	}
	if len(fromJS.Parts) != 1 || fromJS.Parts[0].DurationMinDays != nil || fromJS.Parts[0].DurationMaxDays != nil || fromJS.Parts[0].DurationStartedAt != "" || fromJS.Parts[0].Missing {
		t.Fatalf("unexpected decoded cleared part: %+v", fromJS.Parts)
	}

	updateMin := 2.0
	updateMax := 4.0
	update := AppPlanUpdate{
		ExpectedRevision: plan.Revision,
		Deadline:         &deadline,
		Parts: []AppPlanPartUpdate{
			{
				ItemUUID:      "11111111-2222-4333-8444-555555555555",
				Required:      false,
				Prerequisites: []string{},
				LinkToken:     "sssssssssssssssssssssssssssssssssssssssssss",
			},
			{
				ItemUUID:          "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee",
				Required:          true,
				Prerequisites:     []string{"11111111-2222-4333-8444-555555555555"},
				DurationMinDays:   &updateMin,
				DurationMaxDays:   &updateMax,
				DurationStartedAt: &startedAt,
			},
		},
	}

	updateRaw, err := json.Marshal(update)
	if err != nil {
		t.Fatalf("marshal AppPlanUpdate: %v", err)
	}
	var roundTrippedUpdate AppPlanUpdate
	if err := json.Unmarshal(updateRaw, &roundTrippedUpdate); err != nil {
		t.Fatalf("unmarshal AppPlanUpdate: %v", err)
	}
	if !reflect.DeepEqual(roundTrippedUpdate, update) {
		t.Fatalf("round-trip AppPlanUpdate mismatch:\ngot:  %+v\nwant: %+v", roundTrippedUpdate, update)
	}
}

func TestAppPlanForecastJSONRoundTrip(t *testing.T) {
	deadlineProb := 0.84
	missFrac := 0.05
	partMissFrac := 0.02
	lowerTime := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	upperTime := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)

	forecast := AppPlanForecast{
		Revision:            2,
		AsOf:                "2026-12-02T00:00:00Z",
		Horizon:             "2027-01-01T00:00:00Z",
		Model:               "plan_monte_carlo",
		RequiredParts:       2,
		CompletedParts:      1,
		CanceledParts:       1,
		MissingParts:        []string{},
		DeadlineProbability: &deadlineProb,
		Median:              "2026-12-11T12:00:00Z",
		PreviousMedian:      "2026-12-12T00:00:00Z",
		Lower:               "2026-12-10T00:00:00Z",
		Upper:               "2026-12-13T00:00:00Z",
		HorizonMissFraction: &missFrac,
		ObservedProgress: []AppPlanProgressPoint{
			{At: "2026-12-01T09:00:00Z", Completed: 1},
		},
		ProjectedProgress: []AppPlanProgressBand{
			{At: "2026-12-11T12:00:00Z", Lower: 1.0, Median: 2.0, Upper: 2.0},
		},
		Parts: []AppPlanPartForecast{
			{
				ItemUUID:             "11111111-2222-4333-8444-555555555555",
				Required:             true,
				CriticalPathFraction: 0,
				CompletedAt:          "2026-12-01T09:00:00Z",
			},
			{
				ItemUUID:             "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee",
				Required:             true,
				CriticalPathFraction: 0.75,
				CompletionMedian:     "2026-12-11T12:00:00Z",
				CompletionInterval: &AppForecastInterval{
					Confidence: 0.9,
					Lower:      lowerTime,
					Upper:      upperTime,
				},
				HorizonMissFraction: &partMissFrac,
			},
		},
	}

	raw, err := json.Marshal(forecast)
	if err != nil {
		t.Fatalf("marshal AppPlanForecast: %v", err)
	}

	var wire map[string]any
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatalf("unmarshal AppPlanForecast map: %v", err)
	}
	for _, key := range []string{
		"revision", "asOf", "horizon", "model", "requiredParts", "completedParts",
		"canceledParts", "missingParts", "deadlineProbability", "median",
		"previousMedian", "lower", "upper", "horizonMissFraction",
		"observedProgress", "projectedProgress", "parts",
	} {
		if _, ok := wire[key]; !ok {
			t.Fatalf("expected wire key %q in AppPlanForecast JSON: %s", key, string(raw))
		}
	}

	var roundTripped AppPlanForecast
	if err := json.Unmarshal(raw, &roundTripped); err != nil {
		t.Fatalf("unmarshal AppPlanForecast: %v", err)
	}
	if !reflect.DeepEqual(roundTripped, forecast) {
		t.Fatalf("round-trip AppPlanForecast mismatch:\ngot:  %+v\nwant: %+v", roundTripped, forecast)
	}

	// Ensure AppPlan (billing/entitlements) and AppItemPlan coexist in package custd.
	var _ AppPlan
	var _ AppItemPlan
}

func TestAppPlanUpdateRedactionAndEmptyLists(t *testing.T) {
	secret := "sssssssssssssssssssssssssssssssssssssssssss"
	part := AppPlanPartUpdate{
		ItemUUID:  "11111111-2222-4333-8444-555555555555",
		Required:  true,
		LinkToken: secret,
	}
	update := AppPlanUpdate{
		ExpectedRevision: 2,
		Parts:            []AppPlanPartUpdate{part},
	}

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logBuf, nil))
	logger.Info("plan update", "part", part, "update", update)

	for name, rendered := range map[string]string{
		"part %v":     fmt.Sprintf("%v", part),
		"part %+v":    fmt.Sprintf("%+v", part),
		"part %#v":    fmt.Sprintf("%#v", part),
		"update %v":   fmt.Sprintf("%v", update),
		"update %+v":  fmt.Sprintf("%+v", update),
		"update %#v":  fmt.Sprintf("%#v", update),
		"slog output": logBuf.String(),
	} {
		if strings.Contains(rendered, secret) {
			t.Fatalf("%s leaked LinkToken: %s", name, rendered)
		}
		if !strings.Contains(rendered, hiddenSecret) {
			t.Fatalf("%s missing %s marker: %s", name, hiddenSecret, rendered)
		}
	}

	// Nil Parts marshals as [] rather than null.
	emptyUpdateRaw, err := json.Marshal(AppPlanUpdate{ExpectedRevision: 2})
	if err != nil {
		t.Fatalf("marshal empty AppPlanUpdate: %v", err)
	}
	if string(emptyUpdateRaw) != `{"expectedRevision":2,"parts":[]}` {
		t.Fatalf("empty AppPlanUpdate JSON = %s, want {\"expectedRevision\":2,\"parts\":[]}", string(emptyUpdateRaw))
	}

	// Nil Prerequisites inside AppPlanPartUpdate marshals as [] rather than null.
	partRaw, err := json.Marshal(update)
	if err != nil {
		t.Fatalf("marshal AppPlanUpdate with nil prerequisites: %v", err)
	}
	if !strings.Contains(string(partRaw), `"prerequisites":[]`) {
		t.Fatalf("AppPlanPartUpdate nil Prerequisites JSON = %s, want \"prerequisites\":[]", string(partRaw))
	}
}
