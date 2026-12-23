package custd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// RequireAccepted returns an error naming every rejected item. Callers should use
// this rather than inspecting counts, because a 200 response with a rejected item
// is not a durable append.
func (result *WorkflowTimingBatchResult) RequireAccepted() error {
	if result.Rejected == 0 {
		return nil
	}
	reasons := make([]string, 0, len(result.Results))
	for _, item := range result.Results {
		if !item.Accepted {
			reasons = append(reasons, fmt.Sprintf(
				"item %d (%s): %s", item.Index, item.IdempotencyKey, item.ErrorCode,
			))
		}
	}
	return fmt.Errorf(
		"custd: %d of %d observations were rejected: %s",
		result.Rejected, len(result.Results), strings.Join(reasons, "; "),
	)
}

// RejectedItems returns the items the server refused, so a caller can retry exactly
// those rather than the whole batch.
func (result *WorkflowTimingBatchResult) RejectedItems() []WorkflowTimingObservationResult {
	items := make([]WorkflowTimingObservationResult, 0, result.Rejected)
	for _, item := range result.Results {
		if !item.Accepted {
			items = append(items, item)
		}
	}
	return items
}

// Supported reports whether the expectation is backed by enough comparable
// history. Only a ready expectation may be presented as a forecast.
func (expectation WorkflowTimingExpectation) Supported() bool {
	return expectation.State == WorkflowTimingStateReady
}

// StepExpectation returns the expectation for one step key.
func (prediction WorkflowTimingPrediction) StepExpectation(stepKey string) (WorkflowTimingExpectation, bool) {
	for _, step := range prediction.Steps {
		if step.StepKey == stepKey {
			return step, true
		}
	}
	return WorkflowTimingExpectation{}, false
}

// Behind reports whether observed facts are not folded into the projection yet,
// which makes any duration read for the run not yet trustworthy.
func (status WorkflowTimingProjectionStatus) Behind() bool {
	return status.PendingFacts > 0
}

// WorkflowTimingIdempotency builds the deterministic identity of one observed
// fact. Deriving the key from the fact itself means a redelivery after an outage
// is a no-op rather than a second duration fact.
type WorkflowTimingIdempotency struct{}

// RunStarted is the identity of one run's start fact.
func (WorkflowTimingIdempotency) RunStarted(workflowKey, externalRunID string) string {
	return workflowTimingKey(workflowKey, externalRunID, "run_started")
}

// RunFinished is the identity of one run's finish fact.
func (WorkflowTimingIdempotency) RunFinished(workflowKey, externalRunID string) string {
	return workflowTimingKey(workflowKey, externalRunID, "run_finished")
}

// StepStarted is the identity of one step attempt's start fact.
func (WorkflowTimingIdempotency) StepStarted(workflowKey, externalRunID, stepKey string, attempt int) string {
	return workflowTimingStepKey(workflowKey, externalRunID, "step_started", stepKey, attempt)
}

// StepFinished is the identity of one step attempt's finish fact.
func (WorkflowTimingIdempotency) StepFinished(workflowKey, externalRunID, stepKey string, attempt int) string {
	return workflowTimingStepKey(workflowKey, externalRunID, "step_finished", stepKey, attempt)
}

func workflowTimingKey(workflowKey, externalRunID, kind string) string {
	return strings.Join([]string{"workflow-timing", workflowKey, externalRunID, kind}, ":")
}

func workflowTimingStepKey(workflowKey, externalRunID, kind, stepKey string, attempt int) string {
	return strings.Join([]string{
		"workflow-timing", workflowKey, externalRunID, kind, stepKey, strconv.Itoa(attempt),
	}, ":")
}

// AppendBatch splits an import into requests bounded by 10,000 facts and 1 MiB
// of JSON. Results retain their original input indexes. Each request commits
// independently; after a transport error, replay with the same idempotency keys.
// Call RequireAccepted to detect per-item rejections, including in later chunks.
func (c *WorkflowTimingAdminClient) AppendBatch(
	ctx context.Context, companySlug string, observations []WorkflowTimingObservation,
) (*WorkflowTimingBatchResult, error) {
	chunks, err := workflowTimingChunks(observations)
	if err != nil {
		return nil, err
	}
	out := &WorkflowTimingBatchResult{}
	offset := 0
	for _, chunk := range chunks {
		result, err := callFor[WorkflowTimingBatchResult](ctx, c.admin.client, apiCall{
			surface: adminSurface, method: http.MethodPost, path: "/api/v1/admin/workflow-timings/observations:batch",
			query: url.Values{companySlugQueryParameter: queryText(companySlug)},
			body:  WorkflowTimingObservationBatch{Observations: chunk},
		})
		if err == nil {
			err = validateWorkflowTimingBatchResult(result, len(chunk))
		}
		if err != nil {
			return out, fmt.Errorf("custd: workflow timing batch at input %d: %w; earlier chunks may have committed; replay with the same idempotency keys", offset, err)
		}
		for index := range result.Results {
			result.Results[index].Index += int64(offset)
		}
		out.Results = append(out.Results, result.Results...)
		out.Accepted += result.Accepted
		out.Rejected += result.Rejected
		out.Duplicates += result.Duplicates
		offset += len(chunk)
	}
	return out, nil
}

func workflowTimingChunks(observations []WorkflowTimingObservation) ([][]WorkflowTimingObservation, error) {
	if len(observations) == 0 {
		return nil, errors.New("custd: at least one workflow timing observation is required")
	}
	const maxFacts, maxBytes = 10000, 1 << 20
	const envelopeBytes = len(`{"observations":[]}`)
	var chunks [][]WorkflowTimingObservation
	start, size := 0, envelopeBytes
	for index := range observations {
		encoded, err := json.Marshal(observations[index])
		if err != nil {
			return nil, fmt.Errorf("custd: encode workflow timing observation %d: %w", index, err)
		}
		itemBytes := len(encoded) + 1 // Include a comma; the first item's spare byte is harmless.
		if envelopeBytes+itemBytes > maxBytes {
			return nil, fmt.Errorf("custd: workflow timing observation %d exceeds the 1 MiB request limit", index)
		}
		if size+itemBytes > maxBytes || index-start == maxFacts {
			chunks = append(chunks, observations[start:index])
			start, size = index, envelopeBytes
		}
		size += itemBytes
	}
	return append(chunks, observations[start:]), nil
}

func validateWorkflowTimingBatchResult(result *WorkflowTimingBatchResult, count int) error {
	var accepted, rejected, duplicates int64
	for index, item := range result.Results {
		if item.Index != int64(index) {
			return errors.New("workflow timing response has invalid item indexes")
		}
		if item.Accepted {
			accepted++
		} else {
			rejected++
		}
		if item.Duplicate {
			duplicates++
		}
	}
	if len(result.Results) != count || result.Accepted != accepted || result.Rejected != rejected || result.Duplicates != duplicates {
		return errors.New("workflow timing response does not account for every input")
	}
	return nil
}

// checkCorrection refuses a correction that does not name the fact it replaces.
func checkCorrection(observation WorkflowTimingObservation) error {
	return requireText("supersedesFactUuid", observation.SupersedesFactID)
}
