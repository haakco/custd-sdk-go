package custd

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Problem is the RFC 9457 problem detail the ingest API returns for error
// responses (and for failed per-event results inside a batch). Optional fields
// are omitempty on the server side and may be absent.
//
// Lifecycle endpoints (tenant-storage, subject-exports, privacy/erasures,
// retention, offboarding) use a flatter {error, code, safe_next_action}
// envelope. parseProblem normalizes that shape into Problem so
// callers can branch on Code and SafeNextAction the same way they do for
// ingest problems.
type Problem struct {
	Type     string            `json:"type,omitempty"`
	Title    string            `json:"title,omitempty"`
	Status   int               `json:"status,omitempty"`
	Detail   string            `json:"detail,omitempty"`
	Code     string            `json:"code,omitempty"`
	Instance string            `json:"instance,omitempty"`
	TraceID  string            `json:"traceId,omitempty"`
	Fields   map[string]string `json:"fields,omitempty"`
	// SafeNextAction is the server's recommended next step for retryable
	// destructive flows (e.g. retry_erasure). Empty when the server does
	// not provide one.
	SafeNextAction string `json:"safeNextAction,omitempty"`
	// RequestID is the server-side request identifier the flat error
	// envelope carries. Useful for operator lookup; never echo into
	// per-subject logs.
	RequestID    string         `json:"requestId,omitempty"`
	Retryability Retryability   `json:"retryability,omitempty"`
	NextAction   map[string]any `json:"nextAction,omitempty"`
	// MachineAccess names the setting that refused the request when Code is
	// ProblemCodeMachineAccessBlocked; nil otherwise.
	MachineAccess *MachineAccessBlock `json:"machineAccess,omitempty"`
	// Used and Limit are how many are in use and allowed when a counted limit refused the request, as
	// AuthProjectDomainLimitReachedCode does; nil otherwise. Zero is a real count.
	Used  *int64 `json:"used,omitempty"`
	Limit *int64 `json:"limit,omitempty"`
	// RetryAt is when the same request is possible again, on a refusal that ends by itself, as
	// AuthProjectDomainSetUpTooOftenCode does; nil otherwise.
	RetryAt *time.Time `json:"retryAt,omitempty"`
	// NothingChanged is true when the refused request certainly changed nothing. A 5xx without it is unclear.
	NothingChanged bool `json:"nothingChanged,omitempty"`
}

// Error renders the problem as a human-readable message. It leads with the
// detail (or title) and appends the status, code, and field errors when present
// so a logged error is diagnosable without re-fetching the body.
func (p *Problem) Error() string {
	msg := p.Detail
	if msg == "" {
		msg = p.Title
	}
	if msg == "" {
		msg = "request failed"
	}
	parts := []string{msg}
	if p.Status != 0 {
		parts = append(parts, fmt.Sprintf("status %d", p.Status))
	}
	if p.Code != "" {
		parts = append(parts, "code "+p.Code)
	}
	if p.SafeNextAction != "" {
		parts = append(parts, "safeNextAction="+p.SafeNextAction)
	}
	if len(p.Fields) > 0 {
		parts = append(parts, "fields: "+formatFields(p.Fields))
	}
	return "custd: " + strings.Join(parts, "; ")
}

func formatFields(fields map[string]string) string {
	parts := make([]string, 0, len(fields))
	for name, msg := range fields {
		parts = append(parts, name+"="+msg)
	}
	// Stable ordering keeps error strings deterministic for tests and logs.
	sort.Strings(parts)
	return strings.Join(parts, ", ")
}

// flatErrorEnvelope is the lifecycle endpoints' non-RFC error shape. It is
// parsed leniently: only the {error, message} pair is required.
type flatErrorEnvelope struct {
	Error               string `json:"error"`
	Code                string `json:"code"`
	Message             string `json:"message"`
	SafeNextAction      string `json:"safe_next_action"`
	SafeNextActionCamel string `json:"safeNextAction"`
	RequestID           string `json:"requestId"`
}

// parseProblem decodes an RFC 9457 problem+json body, or a flat
// {error, code, safe_next_action} envelope. It returns nil when the body
// is empty or cannot be decoded as either, so callers can fall back to a
// status-only error.
func parseProblem(body []byte) *Problem {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return nil
	}
	var p Problem
	if err := json.Unmarshal([]byte(trimmed), &p); err == nil {
		if p.Type != "" || p.Title != "" || p.Detail != "" || p.Status != 0 {
			return &p
		}
	}
	var flat flatErrorEnvelope
	if err := json.Unmarshal([]byte(trimmed), &flat); err != nil {
		return nil
	}
	if flat.Error == "" && flat.Message == "" && flat.Code == "" {
		return nil
	}
	safeNextAction := flat.SafeNextAction
	if safeNextAction == "" {
		safeNextAction = flat.SafeNextActionCamel
	}
	detail := flat.Error
	if detail == "" {
		detail = flat.Message
	}
	code := flat.Code
	if code == "" {
		code = flat.Error
	}
	return &Problem{
		Detail:         detail,
		Code:           code,
		SafeNextAction: safeNextAction,
		RequestID:      flat.RequestID,
	}
}
