package custd

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
)

const (
	workflowMaxBodyBytes     = 1 << 20
	workflowMaxOutputBytes   = 64 << 10
	workflowMaxPositionBytes = 4 << 10
	workflowMaxAnswerBytes   = 96 << 10
	workflowMaxAfterSeconds  = 24 * 60 * 60

	workflowCallTypeStep     = "step"
	workflowCallTypeTest     = "test"
	workflowCallTypeDecision = "review_decision"
)

// WorkflowStepCall is one step of a run that Custd asks your app to do.
type WorkflowStepCall struct {
	// RepeatKey is the same for every attempt at this step.
	RepeatKey string `json:"repeatKey"`
	Attempt   int64  `json:"attempt"`
	// NextSteps are the steps the answer may name as Next. "end" finishes the run.
	NextSteps       []string `json:"nextSteps"`
	RunUUID         string   `json:"runUuid"`
	WorkflowKey     string   `json:"workflowKey"`
	WorkflowVersion int64    `json:"workflowVersion"`
	StepKey         string   `json:"stepKey"`
	// Reference is your id for what the run is about, when the run was started with one.
	Reference string `json:"reference,omitempty"`
	// Input is what the run was started with.
	Input json.RawMessage `json:"input"`
	// PreviousOutput is the output of the last finished call.
	PreviousOutput json.RawMessage `json:"previousOutput,omitempty"`
	// Position is what this step last asked to be repeated with.
	Position json.RawMessage `json:"position,omitempty"`
}

// ReviewDecisionCall tells your app about a decision on one of its reviews.
type ReviewDecisionCall struct {
	// RepeatKey is the same for every attempt to tell you about this decision.
	RepeatKey       string `json:"repeatKey"`
	Attempt         int64  `json:"attempt"`
	EnvironmentUUID string `json:"environmentUuid"`
	TypeKey         string `json:"typeKey"`
	Fingerprint     string `json:"fingerprint"`
	// Reference is what the decision was given on. Empty once that review is erased.
	Reference string `json:"reference,omitempty"`
	// CoversMatching is true when it counts for everything with this type and fingerprint, whatever the reference.
	CoversMatching bool `json:"coversMatching"`
	// Decision never has Webhook. Ignore one whose Number is lower than what you already have for this review.
	Decision ReviewDecision `json:"decision"`
}

// WorkflowProgress is how far a step got. Leave Total nil while you do not know it.
type WorkflowProgress struct {
	Done    int64  `json:"done"`
	Total   *int64 `json:"total,omitempty"`
	Message string `json:"message,omitempty"`
}

// WorkflowStepRepeat asks for the same step again, for work done in batches or a result that is not ready.
type WorkflowStepRepeat struct {
	// Position is any JSON up to 4 KB. The next call receives it. Without one, the position before it stays.
	Position any `json:"position,omitempty"`
	// AfterSeconds waits this long first, at most a day.
	AfterSeconds int64 `json:"afterSeconds,omitempty"`
}

// WorkflowStepAnswer says that a step is done, or with Repeat that it must run again. Its zero value finishes a step
// that has one next step.
type WorkflowStepAnswer struct {
	// Output is any JSON up to 64 KB. The next step receives it as PreviousOutput.
	Output any `json:"output,omitempty"`
	// Next is one of the NextSteps of the call. Required when there are several.
	Next     string            `json:"next,omitempty"`
	Progress *WorkflowProgress `json:"progress,omitempty"`
	// Repeat asks for this step again. Leave Output and Next out with it.
	Repeat *WorkflowStepRepeat `json:"repeat,omitempty"`
}

// WorkflowRefusal is the error a step returns to stop the run at once. Custd shows Reason on the run, which then needs
// attention. After any other error Custd tries the step again.
type WorkflowRefusal struct {
	// Reason is at most 500 characters.
	Reason string
}

func (e *WorkflowRefusal) Error() string { return "custd: workflow step refused: " + e.Reason }

// WorkflowResultStore remembers what a finished step answered, so a call that Custd repeats does no work twice. Keep it
// in your app's database, in one table with the repeat key as its primary key. A result is needed until its run is
// finished.
type WorkflowResultStore interface {
	// Find returns the saved answer, and false when there is none.
	Find(ctx context.Context, repeatKey string) (answer string, found bool, err error)
	// Save keeps the answer, which is JSON text. When the key already has one, it keeps the first and returns no error.
	Save(ctx context.Context, repeatKey, answer string) error
}

// MemoryWorkflowResultStore is for tests only: it forgets every result when the process stops, and other servers of your
// app cannot see it.
type MemoryWorkflowResultStore struct {
	mu      sync.Mutex
	answers map[string]string
}

// Find returns the saved answer, and false when there is none.
func (s *MemoryWorkflowResultStore) Find(_ context.Context, repeatKey string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	answer, found := s.answers[repeatKey]
	return answer, found, nil
}

// Save keeps the first answer for a key.
func (s *MemoryWorkflowResultStore) Save(_ context.Context, repeatKey, answer string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answers == nil {
		s.answers = map[string]string{}
	}
	if _, found := s.answers[repeatKey]; !found {
		s.answers[repeatKey] = answer
	}
	return nil
}

// WorkflowHandlerConfig configures NewWorkflowHandler.
type WorkflowHandlerConfig struct {
	// Secret is the environment's workflow signing secret.
	Secret string
	// PreviousSecret is the secret before it. Set it only while you replace one.
	PreviousSecret string
	// Results is required with Step.
	Results WorkflowResultStore
	// Step does the work of one call within 30 seconds. Use call.WorkflowKey and call.StepKey to choose what to do.
	Step func(ctx context.Context, call *WorkflowStepCall) (WorkflowStepAnswer, error)
	// Decision takes a decision about one of your app's reviews. The same one can come again, so make it safe to repeat.
	// Custd tries again after an error.
	Decision func(ctx context.Context, call *ReviewDecisionCall) error
	// OnError hears why your step, your decision function or the result store failed. Custd is told only that it failed.
	OnError func(ctx context.Context, err error)
}

// WorkflowRequest is one call from Custd.
type WorkflowRequest struct {
	// Signature is the X-Custd-Workflow-Signature header.
	Signature string
	// PreviousSignature is the X-Custd-Workflow-Signature-Previous header.
	PreviousSignature string
	// Body is the raw request body, before any JSON parsing.
	Body []byte
}

// WorkflowResponse is the answer to send. Body is JSON.
type WorkflowResponse struct {
	Status int
	Body   []byte
}

// WorkflowHandler answers the calls Custd makes to your app for its durable workflows and app reviews. It checks the signature, answers
// the test call that proves the address is yours, and answers a repeated call from the saved result.
//
// A step can still run twice when your app stops after the work and before the result is saved, or when an earlier
// attempt is still busy. Make the work itself safe to repeat, or use call.RepeatKey as its idempotency key.
type WorkflowHandler struct {
	config WorkflowHandlerConfig
}

// NewWorkflowHandler builds the handler. It is an http.Handler; mount it at the environment's call address.
func NewWorkflowHandler(config *WorkflowHandlerConfig) (*WorkflowHandler, error) {
	if config == nil || config.Secret == "" || config.Step == nil && config.Decision == nil {
		return nil, validationErrorf("custd: a workflow handler needs the signing secret, and a step or a decision function")
	}
	if config.Step != nil && config.Results == nil {
		return nil, validationErrorf("custd: a workflow handler with a step needs a result store")
	}
	return &WorkflowHandler{config: *config}, nil
}

// ServeHTTP answers one call from Custd.
func (h *WorkflowHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body []byte
	var err error
	if r.Body != nil {
		body, err = io.ReadAll(io.LimitReader(r.Body, workflowMaxBodyBytes+1))
	}
	response := workflowFailure(errWorkflowRequest)
	if err == nil {
		response = h.Handle(r.Context(), &WorkflowRequest{
			Signature: r.Header.Get(WorkflowSignatureHeader), PreviousSignature: r.Header.Get(WorkflowSignaturePreviousHeader),
			Body: body,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(response.Status)
	_, _ = w.Write(response.Body)
}

// Handle answers one call. A failure is a response with {"error", "message"}.
func (h *WorkflowHandler) Handle(ctx context.Context, request *WorkflowRequest) WorkflowResponse {
	body, err := h.answer(ctx, request)
	if err != nil {
		return h.fail(ctx, err)
	}
	return WorkflowResponse{Status: http.StatusOK, Body: body}
}

// workflowError is a failure Custd is told about. cause is only for the app.
type workflowError struct {
	status  int
	code    string
	message string
	cause   error
}

func (e *workflowError) Error() string { return "custd: workflow call: " + e.message }

func (e *workflowError) Unwrap() error { return e.cause }

var (
	errWorkflowSignature  = &workflowError{status: http.StatusUnauthorized, code: "invalid_signature", message: "The signature is not valid."}
	errWorkflowBodySize   = &workflowError{status: http.StatusRequestEntityTooLarge, code: "body_too_large", message: "The request is too large."}
	errWorkflowRequest    = &workflowError{status: http.StatusBadRequest, code: "invalid_request", message: "The request is not a workflow call."}
	errWorkflowNotHandled = &workflowError{status: http.StatusNotImplemented, code: "not_handled", message: "The app does not take this kind of call."}
)

func invalidWorkflowAnswer(message string, cause error) error {
	return &workflowError{status: http.StatusInternalServerError, code: "invalid_answer", message: message, cause: cause}
}

func workflowStoreFailed(cause error) error {
	return &workflowError{
		status: http.StatusInternalServerError, code: "result_store_failed", message: "The app could not reach its saved results.", cause: cause,
	}
}

func (h *WorkflowHandler) fail(ctx context.Context, err error) WorkflowResponse {
	failure, ok := errors.AsType[*workflowError](err)
	if !ok {
		if refusal, refused := errors.AsType[*WorkflowRefusal](err); refused {
			body, _ := json.Marshal(map[string]string{"reason": refusal.Reason})
			return WorkflowResponse{Status: http.StatusUnprocessableEntity, Body: body}
		}
		failure = &workflowError{status: http.StatusInternalServerError, code: "step_failed", message: "The step failed."}
	}
	if failure.status == http.StatusInternalServerError && h.config.OnError != nil {
		h.config.OnError(ctx, err)
	}
	return workflowFailure(failure)
}

func workflowFailure(failure *workflowError) WorkflowResponse {
	body, _ := json.Marshal(map[string]string{"error": failure.code, "message": failure.message})
	return WorkflowResponse{Status: failure.status, Body: body}
}

func (h *WorkflowHandler) answer(ctx context.Context, request *WorkflowRequest) ([]byte, error) {
	if request == nil {
		return nil, errWorkflowRequest
	}
	if len(request.Body) > workflowMaxBodyBytes {
		return nil, errWorkflowBodySize
	}
	if !VerifySignature(SignatureInput{
		Secret: h.config.Secret, PreviousSecret: h.config.PreviousSecret,
		Header: request.Signature, PreviousHeader: request.PreviousSignature, Body: request.Body,
	}) {
		return nil, errWorkflowSignature
	}
	var call struct {
		Type      string `json:"type"`
		Challenge string `json:"challenge"`
	}
	if err := json.Unmarshal(request.Body, &call); err != nil {
		return nil, errWorkflowRequest
	}
	switch call.Type {
	case workflowCallTypeTest:
		return h.prove(call.Challenge)
	case workflowCallTypeStep:
		return h.step(ctx, request.Body)
	case workflowCallTypeDecision:
		return h.decision(ctx, request.Body)
	default:
		return nil, errWorkflowRequest
	}
}

func (h *WorkflowHandler) prove(challenge string) ([]byte, error) {
	if challenge == "" {
		return nil, errWorkflowRequest
	}
	mac := hmac.New(sha256.New, []byte(h.config.Secret))
	mac.Write([]byte(challenge))
	return json.Marshal(map[string]string{"proof": hex.EncodeToString(mac.Sum(nil))})
}

func (h *WorkflowHandler) step(ctx context.Context, body []byte) ([]byte, error) {
	var call WorkflowStepCall
	if err := json.Unmarshal(body, &call); err != nil ||
		call.RepeatKey == "" || len(call.NextSteps) == 0 || slices.Contains(call.NextSteps, "") ||
		call.RunUUID == "" || call.WorkflowKey == "" || call.StepKey == "" {
		return nil, errWorkflowRequest
	}
	if h.config.Step == nil {
		return nil, errWorkflowNotHandled
	}
	return h.once(ctx, &call)
}

func (h *WorkflowHandler) decision(ctx context.Context, body []byte) ([]byte, error) {
	var call ReviewDecisionCall
	if err := json.Unmarshal(body, &call); err != nil ||
		call.RepeatKey == "" || call.EnvironmentUUID == "" || call.TypeKey == "" || call.Fingerprint == "" ||
		call.Decision.DecisionUUID == "" || call.Decision.Answer == "" || call.Decision.DecidedAt.IsZero() ||
		call.Decision.ReviewUUID == "" || call.Decision.DecidedBy.Kind == "" || call.Decision.DecidedBy.ID == "" {
		return nil, errWorkflowRequest
	}
	if h.config.Decision == nil {
		return nil, errWorkflowNotHandled
	}
	if err := h.config.Decision(ctx, &call); err != nil {
		return nil, &workflowError{
			status: http.StatusInternalServerError, code: "decision_failed", message: "The app did not take the decision.", cause: err,
		}
	}
	return []byte("{}"), nil
}

// once answers from the saved result, or runs the step and saves its answer first.
func (h *WorkflowHandler) once(ctx context.Context, call *WorkflowStepCall) ([]byte, error) {
	saved, found, err := h.config.Results.Find(ctx, call.RepeatKey)
	if err != nil {
		return nil, workflowStoreFailed(err)
	}
	if found {
		return []byte(saved), nil
	}
	answer, err := h.config.Step(ctx, call)
	if err != nil {
		return nil, err
	}
	body, err := encodeWorkflowAnswer(&answer, call.NextSteps)
	if err != nil {
		return nil, err
	}
	// The work is done, so a caller that hung up must not stop its result from being saved.
	if err := h.config.Results.Save(context.WithoutCancel(ctx), call.RepeatKey, string(body)); err != nil {
		return nil, workflowStoreFailed(err)
	}
	return body, nil
}

// workflowAnswerBody is a WorkflowStepAnswer whose values are encoded.
type workflowAnswerBody struct {
	Output   json.RawMessage     `json:"output,omitempty"`
	Next     string              `json:"next,omitempty"`
	Progress *WorkflowProgress   `json:"progress,omitempty"`
	Repeat   *workflowRepeatBody `json:"repeat,omitempty"`
}

type workflowRepeatBody struct {
	Position     json.RawMessage `json:"position,omitempty"`
	AfterSeconds int64           `json:"afterSeconds,omitempty"`
}

// encodeWorkflowAnswer refuses an answer Custd would refuse: once saved, every retry would get it again.
func encodeWorkflowAnswer(answer *WorkflowStepAnswer, nextSteps []string) ([]byte, error) {
	if progress := answer.Progress; progress != nil && (progress.Done < 0 || (progress.Total != nil && *progress.Total < 0)) {
		return nil, invalidWorkflowAnswer("progress counts cannot be negative", nil)
	}
	output, err := workflowJSON(answer.Output, workflowMaxOutputBytes, "the output is larger than 64 KB; store the data and send its id")
	if err != nil {
		return nil, err
	}
	body := workflowAnswerBody{Output: output, Next: answer.Next, Progress: answer.Progress}
	if answer.Repeat != nil {
		if body.Repeat, err = encodeWorkflowRepeat(&body, answer.Repeat); err != nil {
			return nil, err
		}
	} else if err := checkWorkflowNext(answer.Next, nextSteps); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return nil, invalidWorkflowAnswer("the answer cannot be written as JSON", err)
	}
	if len(encoded) > workflowMaxAnswerBytes {
		return nil, invalidWorkflowAnswer("the answer is larger than 96 KB", nil)
	}
	return encoded, nil
}

// checkWorkflowNext lets an answer leave the next step out only when there is one.
func checkWorkflowNext(next string, nextSteps []string) error {
	if next == "" && len(nextSteps) == 1 || slices.Contains(nextSteps, next) {
		return nil
	}
	return invalidWorkflowAnswer("next must be one of: "+strings.Join(nextSteps, ", "), nil)
}

func encodeWorkflowRepeat(answer *workflowAnswerBody, repeat *WorkflowStepRepeat) (*workflowRepeatBody, error) {
	if answer.Next != "" || answer.Output != nil {
		return nil, invalidWorkflowAnswer("an answer with repeat has no next and no output", nil)
	}
	if repeat.AfterSeconds < 0 || repeat.AfterSeconds > workflowMaxAfterSeconds {
		return nil, invalidWorkflowAnswer(fmt.Sprintf("afterSeconds must be 0 to %d", workflowMaxAfterSeconds), nil)
	}
	position, err := workflowJSON(repeat.Position, workflowMaxPositionBytes, "the position is larger than 4 KB")
	return &workflowRepeatBody{Position: position, AfterSeconds: repeat.AfterSeconds}, err
}

// workflowJSON encodes a value of the app and refuses one that is too large. A null is no value.
func workflowJSON(value any, maxBytes int, tooLarge string) (json.RawMessage, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, invalidWorkflowAnswer("the answer cannot be written as JSON", err)
	}
	if len(encoded) > maxBytes {
		return nil, invalidWorkflowAnswer(tooLarge, nil)
	}
	if string(encoded) == "null" {
		encoded = nil
	}
	return encoded, nil
}
