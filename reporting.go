package custd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var preparedDataUUIDPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func newReportingClient(client *CustdClient) *ReportingClient {
	return &ReportingClient{client: client}
}

// QueryOutputDocument runs a query document the caller already holds against a ready prepared
// output. The document is sent verbatim, so fields this SDK does not model yet still reach the
// server, which validates it.
func (r *ReportingClient) QueryOutputDocument(
	ctx context.Context, outputUUID string, query json.RawMessage,
) (*PreparedDataQueryEnvelope, error) {
	if err := checkPreparedDataUUID("outputUuid", outputUUID); err != nil {
		return nil, err
	}
	return callFor[PreparedDataQueryEnvelope](ctx, r.client, apiCall{
		surface: reportingSurface, method: http.MethodPost, path: "/api/v1/reporting/outputs/{outputUuid}/query",
		values: []string{outputUUID}, body: query,
	})
}

func (r *SubjectInsightResponse) UnmarshalJSON(data []byte) error {
	type subjectInsightResponseAlias SubjectInsightResponse
	var decoded subjectInsightResponseAlias
	if err := unmarshalResponse(data, &decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if raw, ok := fields["data"]; !ok || string(raw) == "null" {
		return fmt.Errorf("custd: subject insight response missing data")
	}
	*r = SubjectInsightResponse(decoded)
	return nil
}

func (d *RenderedWidgetData) UnmarshalJSON(data []byte) error {
	type renderedWidgetAlias RenderedWidgetData
	var decoded renderedWidgetAlias
	if err := unmarshalResponse(data, &decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	// buckets may be null: the Go owner encodes an empty bucket list as null.
	if _, ok := fields["buckets"]; !ok {
		return fmt.Errorf("custd: rendered widget data missing buckets")
	}
	for _, field := range []string{"value", "queryDurationMs", "snapshotAgeMs", "eventLagP95Ms"} {
		if raw, ok := fields[field]; !ok || string(raw) == "null" {
			return fmt.Errorf("custd: rendered widget data missing %s", field)
		}
	}
	*d = RenderedWidgetData(decoded)
	return nil
}

func (b *RenderedWidgetBucket) UnmarshalJSON(data []byte) error {
	type renderedBucketAlias RenderedWidgetBucket
	var decoded renderedBucketAlias
	if err := unmarshalResponse(data, &decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for _, field := range []string{"date", "value", "source", "queryDurationMs"} {
		if raw, ok := fields[field]; !ok || string(raw) == "null" {
			return fmt.Errorf("custd: rendered widget bucket missing %s", field)
		}
	}
	*b = RenderedWidgetBucket(decoded)
	return nil
}

func (v *RenderedMetricValue) UnmarshalJSON(data []byte) error {
	type renderedValueAlias RenderedMetricValue
	var decoded renderedValueAlias
	if err := unmarshalResponse(data, &decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for _, field := range []string{"value", "unit", "sampleCount", "dataSufficiency", "complete"} {
		if raw, ok := fields[field]; !ok || string(raw) == "null" {
			return fmt.Errorf("custd: rendered metric value missing %s", field)
		}
	}
	*v = RenderedMetricValue(decoded)
	return nil
}

func (t *RenderedReportingTrust) UnmarshalJSON(data []byte) error {
	if err := rejectUnsafeReportingTrust(data); err != nil {
		return err
	}
	type trustAlias RenderedReportingTrust
	var decoded trustAlias
	if err := unmarshalResponse(data, &decoded); err != nil {
		return err
	}
	*t = RenderedReportingTrust(decoded)
	if err := validateRenderedReportingTrustFields(data); err != nil {
		return err
	}
	return nil
}

func validateRenderedReportingTrustFields(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for _, field := range []string{
		"status", "dataFreshness", "retryability", "nextAction", "rollupState", "coverage",
		"captureState", "consentState", "exportState",
	} {
		raw, ok := fields[field]
		if !ok || string(raw) == "null" {
			return fmt.Errorf("custd: rendered reporting trust missing %s", field)
		}
		if field == "nextAction" {
			var action ReportingNextActionHint
			if err := json.Unmarshal(raw, &action); err != nil || action.Action == "" {
				return fmt.Errorf("custd: rendered reporting trust missing %s", field)
			}
			continue
		}
		var value string
		if err := json.Unmarshal(raw, &value); err != nil || value == "" {
			return fmt.Errorf("custd: rendered reporting trust missing %s", field)
		}
	}
	return nil
}

func (m *ReportingQueryMetadata) UnmarshalJSON(data []byte) error {
	type metadataAlias ReportingQueryMetadata
	var decoded metadataAlias
	if err := unmarshalResponse(data, &decoded); err != nil {
		return err
	}
	*m = ReportingQueryMetadata(decoded)
	if err := validateReportingQueryMetadataFields(data); err != nil {
		return err
	}
	return nil
}

func validateReportingQueryMetadataFields(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	raw, ok := fields["resolvedTemplate"]
	if !ok || string(raw) == "null" {
		return fmt.Errorf("custd: reporting query metadata missing resolvedTemplate")
	}
	var resolvedTemplate string
	if err := json.Unmarshal(raw, &resolvedTemplate); err != nil || resolvedTemplate == "" {
		return fmt.Errorf("custd: reporting query metadata missing resolvedTemplate")
	}
	for _, field := range []string{
		"effectiveMaxRows", "returnedRows", "returnedBuckets", "coveredWindows",
	} {
		raw, ok := fields[field]
		if !ok || string(raw) == "null" {
			return fmt.Errorf("custd: reporting query metadata missing %s", field)
		}
		var value int
		if err := json.Unmarshal(raw, &value); err != nil {
			return fmt.Errorf("custd: reporting query metadata missing %s", field)
		}
	}
	return nil
}

func (s *ReportingSourceSummary) UnmarshalJSON(data []byte) error {
	type sourceAlias ReportingSourceSummary
	var decoded sourceAlias
	if err := unmarshalResponse(data, &decoded); err != nil {
		return err
	}
	*s = ReportingSourceSummary(decoded)
	if err := validateReportingSourceSummaryFields(data); err != nil {
		return err
	}
	return nil
}

func validateReportingSourceSummaryFields(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for _, field := range []string{"kind", "completeness"} {
		raw, ok := fields[field]
		if !ok || string(raw) == "null" {
			return fmt.Errorf("custd: reporting source summary missing %s", field)
		}
		var value string
		if err := json.Unmarshal(raw, &value); err != nil || value == "" {
			return fmt.Errorf("custd: reporting source summary missing %s", field)
		}
	}
	raw, ok := fields["count"]
	if !ok || string(raw) == "null" {
		return fmt.Errorf("custd: reporting source summary missing count")
	}
	var count int
	if err := json.Unmarshal(raw, &count); err != nil {
		return fmt.Errorf("custd: reporting source summary missing count")
	}
	return nil
}

func rejectUnsafeReportingTrust(data []byte) error {
	var raw any
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if containsUnsafeReportingTrustKey(raw) {
		return fmt.Errorf("custd: unsafe reporting trust diagnostics")
	}
	return nil
}

func containsUnsafeReportingTrustKey(value any) bool {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			if containsUnsafeReportingTrustKey(item) {
				return true
			}
		}
	case map[string]any:
		for key, child := range v {
			if forbiddenReportingTrustKeys[strings.ToLower(key)] || containsUnsafeReportingTrustKey(child) {
				return true
			}
		}
	}
	return false
}

var forbiddenReportingTrustKeys = map[string]bool{
	"rawpayload": true,
	"sql":        true,
	"token":      true,
	"secret":     true,
	"stack":      true,
	"email":      true,
	"ipaddress":  true,
	"hostname":   true,
	"orderid":    true,
	"carttoken":  true,
}

// Validate refuses what the service would refuse, before a request.
func (r SubjectInsightRequest) Validate() error {
	if !subjectInsightTemplatePattern.MatchString(r.Template) {
		return fmt.Errorf("custd: reporting subject insight template is invalid")
	}
	if strings.TrimSpace(r.Subject) == "" || len(r.Subject) > 512 {
		return fmt.Errorf("custd: reporting subject insight subject is required")
	}
	hasRange := r.RangeDays != nil
	hasFrom := r.From != nil
	hasTo := r.To != nil
	if hasRange == (hasFrom || hasTo) {
		return fmt.Errorf("custd: reporting subject insight requires rangeDays or from and to")
	}
	if hasRange && (*r.RangeDays < 1 || *r.RangeDays > 366) {
		return fmt.Errorf("custd: reporting subject insight rangeDays must be between 1 and 366")
	}
	if !hasRange && (!hasFrom || !hasTo) {
		return fmt.Errorf("custd: reporting subject insight from and to are required together")
	}
	if !hasRange && (!r.To.After(*r.From) || r.To.Sub(*r.From) > 366*24*time.Hour) {
		return fmt.Errorf("custd: reporting subject insight date range is invalid")
	}
	return nil
}

var subjectInsightTemplatePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,127}$`)

func checkPreparedDataUUID(name, value string) error {
	if !preparedDataUUIDPattern.MatchString(value) {
		return validationErrorf("custd: %s must be a UUID", name)
	}
	return nil
}
