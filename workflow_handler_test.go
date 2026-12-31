package custd

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

type workflowSignatureFixture struct {
	Secret     string  `json:"secret"`
	AgeSeconds int64   `json:"ageSeconds"`
	Body       *string `json:"body"`
}

type workflowStepFixture struct {
	Answer                WorkflowStepAnswer `json:"answer"`
	OutputTextLength      int                `json:"outputTextLength"`
	PositionTextLength    int                `json:"positionTextLength"`
	ProgressMessageLength int                `json:"progressMessageLength"`
	Refuse                string             `json:"refuse"`
	Fail                  string             `json:"fail"`
}

type workflowCallFixture struct {
	Body              string                    `json:"body"`
	BodyBytes         int                       `json:"bodyBytes"`
	Signature         json.RawMessage           `json:"signature"`
	PreviousSignature *workflowSignatureFixture `json:"previousSignature"`
	Step              workflowStepFixture       `json:"step"`
	Received          json.RawMessage           `json:"received"`
	Store             string                    `json:"store"`
	Response          struct {
		Status  int             `json:"status"`
		Body    json.RawMessage `json:"body"`
		Error   string          `json:"error"`
		Message string          `json:"message"`
	} `json:"response"`
	StepRuns      int    `json:"stepRuns"`
	DecisionRuns  int    `json:"decisionRuns"`
	DecisionFails string `json:"decisionFails"`
}

type workflowHandlerFixture struct {
	Headers struct {
		Signature         string `json:"signature"`
		PreviousSignature string `json:"previousSignature"`
	} `json:"headers"`
	Secret         string `json:"secret"`
	PreviousSecret string `json:"previousSecret"`
	Cases          []struct {
		Name           string                `json:"name"`
		PreviousSecret bool                  `json:"previousSecret"`
		Without        string                `json:"without"`
		Calls          []workflowCallFixture `json:"calls"`
	} `json:"cases"`
}

// workflowApp is the app behind the handler: its step, its results and what it saw.
type workflowApp struct {
	MemoryWorkflowResultStore
	call         *workflowCallFixture
	stepRuns     int
	decisionRuns int
	received     any
	errors       []error
}

func (a *workflowApp) Find(ctx context.Context, key string) (string, bool, error) {
	if a.call.Store == "cannot_read" {
		return "", false, errors.New("database is down")
	}
	return a.MemoryWorkflowResultStore.Find(ctx, key)
}

func (a *workflowApp) Save(ctx context.Context, key, answer string) error {
	if a.call.Store == "cannot_save" {
		return errors.New("database is down")
	}
	return a.MemoryWorkflowResultStore.Save(ctx, key, answer)
}

func (a *workflowApp) step(_ context.Context, call *WorkflowStepCall) (WorkflowStepAnswer, error) {
	a.stepRuns++
	a.received = call
	step := a.call.Step
	if step.Refuse != "" {
		return WorkflowStepAnswer{}, &WorkflowRefusal{Reason: step.Refuse}
	}
	if step.Fail != "" {
		return WorkflowStepAnswer{}, errors.New(step.Fail)
	}
	if step.OutputTextLength > 0 {
		step.Answer.Output = strings.Repeat("a", step.OutputTextLength)
	}
	if step.PositionTextLength > 0 {
		step.Answer.Repeat.Position = strings.Repeat("a", step.PositionTextLength)
	}
	if step.ProgressMessageLength > 0 {
		if step.Answer.Progress == nil {
			step.Answer.Progress = &WorkflowProgress{}
		}
		step.Answer.Progress.Message = strings.Repeat("a", step.ProgressMessageLength)
	}
	return step.Answer, nil
}

func (a *workflowApp) decision(_ context.Context, call *ReviewDecisionCall) error {
	a.decisionRuns++
	a.received = call
	if a.call.DecisionFails != "" {
		return errors.New(a.call.DecisionFails)
	}
	return nil
}

func TestWorkflowHandlerMatchesTheSharedContract(t *testing.T) {
	var fixture workflowHandlerFixture
	if err := json.Unmarshal(readContractFixture(t, "workflow-handler.json"), &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Headers.Signature != WorkflowSignatureHeader || fixture.Headers.PreviousSignature != WorkflowSignaturePreviousHeader {
		t.Fatalf("headers = %+v", fixture.Headers)
	}
	for _, test := range fixture.Cases {
		t.Run(test.Name, func(t *testing.T) {
			app := &workflowApp{}
			config := &WorkflowHandlerConfig{Secret: fixture.Secret, Results: app, Step: app.step, Decision: app.decision}
			config.OnError = func(_ context.Context, err error) { app.errors = append(app.errors, err) }
			if test.PreviousSecret {
				config.PreviousSecret = fixture.PreviousSecret
			}
			switch test.Without {
			case "step":
				config.Step = nil
			case "decision":
				config.Decision = nil
			}
			handler, err := NewWorkflowHandler(config)
			if err != nil {
				t.Fatal(err)
			}
			for i := range test.Calls {
				app.call, app.errors = &test.Calls[i], nil
				checkWorkflowCall(t, app, handler, map[string]string{"current": fixture.Secret, "previous": fixture.PreviousSecret})
			}
		})
	}
}

func checkWorkflowCall(t *testing.T, app *workflowApp, handler http.Handler, secrets map[string]string) {
	t.Helper()
	body := app.call.Body + strings.Repeat(" ", app.call.BodyBytes)
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/custd/workflows", strings.NewReader(body))
	signature := &workflowSignatureFixture{Secret: "current"}
	if app.call.Signature != nil {
		signature = nil
		if err := json.Unmarshal(app.call.Signature, &signature); err != nil {
			t.Fatal(err)
		}
	}
	setWorkflowSignature(request, WorkflowSignatureHeader, signature, secrets, body)
	setWorkflowSignature(request, WorkflowSignaturePreviousHeader, app.call.PreviousSignature, secrets, body)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	want := &app.call.Response
	if recorder.Code != want.Status || app.stepRuns != app.call.StepRuns {
		t.Fatalf("status = %d, step runs = %d, want %d and %d: %s", recorder.Code, app.stepRuns, want.Status, app.call.StepRuns, recorder.Body)
	}
	if app.decisionRuns != app.call.DecisionRuns {
		t.Fatalf("decision runs = %d, want %d", app.decisionRuns, app.call.DecisionRuns)
	}
	checkWorkflowBody(t, app, recorder.Body.Bytes())
	if hears := len(app.errors) == 1; hears != (want.Status == http.StatusInternalServerError) {
		t.Fatalf("OnError heard %v", app.errors)
	}
}

func setWorkflowSignature(r *http.Request, header string, by *workflowSignatureFixture, secrets map[string]string, body string) {
	if by == nil {
		return
	}
	secret, known := secrets[by.Secret]
	if !known {
		secret = by.Secret
	}
	if by.Body != nil {
		body = *by.Body
	}
	signedAt := strconv.FormatInt(time.Now().Unix()-by.AgeSeconds, 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signedAt + "." + body))
	r.Header.Set(header, "t="+signedAt+",v1="+hex.EncodeToString(mac.Sum(nil)))
}

func checkWorkflowBody(t *testing.T, app *workflowApp, body []byte) {
	t.Helper()
	want := app.call.Response
	if want.Body != nil && !sameJSON(string(body), string(want.Body)) {
		t.Fatalf("body = %s, want %s", body, want.Body)
	}
	if want.Error != "" {
		var problem struct{ Error, Message string }
		if err := json.Unmarshal(body, &problem); err != nil || problem.Error != want.Error || want.Message != "" && problem.Message != want.Message {
			t.Fatalf("body = %s, want %s %q", body, want.Error, want.Message)
		}
	}
	if hidden := app.call.Step.Fail + app.call.DecisionFails; hidden != "" && bytes.Contains(body, []byte(hidden)) {
		t.Fatalf("body shows the failure: %s", body)
	}
	if app.call.Received != nil {
		received, err := json.Marshal(app.received)
		if err != nil {
			t.Fatal(err)
		}
		if !sameJSON(string(received), string(app.call.Received)) {
			t.Fatalf("step received %s, want %s", received, app.call.Received)
		}
	}
}

func TestNewWorkflowHandlerNeedsItsParts(t *testing.T) {
	app := &workflowApp{}
	for _, config := range []*WorkflowHandlerConfig{
		nil, {Secret: "s"}, {Secret: "s", Step: app.step}, {Decision: app.decision},
	} {
		if _, err := NewWorkflowHandler(config); err == nil {
			t.Fatalf("a handler was built from %+v", config)
		}
	}
}

func TestWorkflowHandlerHandlesNilRequestsAndExplicitZeroTotal(t *testing.T) {
	zero := int64(0)
	handler, err := NewWorkflowHandler(&WorkflowHandlerConfig{
		Secret:  "wfsec_test",
		Results: &MemoryWorkflowResultStore{},
		Step: func(_ context.Context, _ *WorkflowStepCall) (WorkflowStepAnswer, error) {
			return WorkflowStepAnswer{Progress: &WorkflowProgress{Done: 0, Total: &zero}}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	if res := handler.Handle(t.Context(), nil); res.Status != http.StatusBadRequest {
		t.Fatalf("Handle(nil) status = %d, want 400", res.Status)
	}

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/custd/workflows", nil)
	req.Body = nil
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("ServeHTTP(nil body) status = %d, want 401", rec.Code)
	}

	body := `{"type":"step","repeatKey":"run-1:1","attempt":1,"nextSteps":["end"],"runUuid":"run-1","workflowKey":"wf","workflowVersion":1,"stepKey":"s1","input":{}}`
	signedReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/custd/workflows", strings.NewReader(body))
	setWorkflowSignature(signedReq, WorkflowSignatureHeader, &workflowSignatureFixture{Secret: "wfsec_test"}, map[string]string{}, body)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, signedReq)
	if rec.Code != http.StatusOK || !sameJSON(rec.Body.String(), `{"progress":{"done":0,"total":0}}`) {
		t.Fatalf("explicit zero total = %d %s", rec.Code, rec.Body.String())
	}
}
