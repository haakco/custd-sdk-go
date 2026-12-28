package custdtest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	custd "github.com/haakco/custd-sdk-go/v3"
)

type fakeContractStep struct {
	Name           string `json:"name"`
	AdvanceSeconds int64  `json:"advanceSeconds"`
	SetJobStatus   *struct {
		Job    string `json:"job"`
		Status string `json:"status"`
	} `json:"setJobStatus"`
	Request struct {
		Method string          `json:"method"`
		Path   string          `json:"path"`
		Body   json.RawMessage `json:"body"`
	} `json:"request"`
	Response struct {
		Status  int               `json:"status"`
		Equals  map[string]any    `json:"equals"`
		Differs map[string]any    `json:"differs"`
		Absent  []string          `json:"absent"`
		Save    map[string]string `json:"save"`
	} `json:"response"`
}

func (s *fakeContractStep) check(t *testing.T, status int, answer map[string]any, fill func(string) string) {
	t.Helper()
	if status != s.Response.Status {
		t.Fatalf("status = %d, want %d: %v", status, s.Response.Status, answer)
	}
	want := func(value any) any {
		if text, ok := value.(string); ok {
			return fill(text)
		}
		return value
	}
	for field, value := range s.Response.Equals {
		if !reflect.DeepEqual(answer[field], want(value)) {
			t.Errorf("%s = %v, want %v", field, answer[field], want(value))
		}
	}
	for field, value := range s.Response.Differs {
		if answer[field] == nil || answer[field] == want(value) {
			t.Errorf("%s = %v, want another value", field, answer[field])
		}
	}
	for _, field := range s.Response.Absent {
		if _, present := answer[field]; present {
			t.Errorf("%s = %v, want it absent", field, answer[field])
		}
	}
}

func TestFakeDurableJobsContract(t *testing.T) {
	runFakeContract(t, "fake-durable-jobs.json")
}

func TestFakeCustomerWebhooksContract(t *testing.T) {
	runFakeContract(t, "fake-customer-webhooks.json")
}

func runFakeContract(t *testing.T, name string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "contract-fixtures", name))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		EnvironmentID string             `json:"environmentId"`
		StartUnix     int64              `json:"startUnix"`
		Steps         []fakeContractStep `json:"steps"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	now := time.Unix(fixture.StartUnix, 0)
	fake := NewFakeCustd(Options{EnvironmentID: fixture.EnvironmentID, Now: func() time.Time { return now }})
	saved := map[string]string{"environmentId": fixture.EnvironmentID}
	fill := func(text string) string {
		for name, value := range saved {
			text = strings.ReplaceAll(text, "{"+name+"}", value)
		}
		return text
	}
	for i := range fixture.Steps {
		step := &fixture.Steps[i]
		t.Run(step.Name, func(t *testing.T) {
			now = now.Add(time.Duration(step.AdvanceSeconds) * time.Second)
			if set := step.SetJobStatus; set != nil {
				if err := fake.SetJobStatus(fill(set.Job), set.Status); err != nil {
					t.Fatal(err)
				}
			}
			status, answer := callFake(t, fake, step.Request.Method, fill(step.Request.Path), step.Request.Body)
			step.check(t, status, answer, fill)
			for name, field := range step.Response.Save {
				saved[name], _ = answer[field].(string)
			}
		})
	}
}

func callFake(t *testing.T, fake *FakeCustd, method, path string, body []byte) (int, map[string]any) {
	t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), method, fake.Issuer()+path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	response, err := fake.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	var answer map[string]any
	if err := json.Unmarshal(raw, &answer); err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, answer
}

func TestSetJobStatusRefusesAnUnknownJob(t *testing.T) {
	if err := NewFakeCustd().SetJobStatus("missing", "running"); err == nil {
		t.Fatal("an unknown job was accepted")
	}
}

func TestJobsClientRotatesWithAnOverride(t *testing.T) {
	jobs := NewFakeCustd().Client().App.Jobs
	ctx := context.Background()
	first, err := jobs.RotateSigningSecret(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = jobs.RotateSigningSecret(ctx)
	var refused *custd.RequestError
	if !errors.As(err, &refused) || refused.Problem == nil ||
		refused.Problem.Code != custd.ProblemCodeSigningSecretRotationInProgress {
		t.Fatalf("a second rotation in the grace window = %v", err)
	}
	yes := true
	forced, err := jobs.RotateSigningSecret(ctx, custd.RotateSigningSecretRequest{Force: &yes})
	if err != nil || forced.PreviousSigningSecret != first.SigningSecret {
		t.Fatalf("forced rotation = %v, %v", forced, err)
	}
	revoked, err := jobs.RotateSigningSecret(ctx, custd.RotateSigningSecretRequest{RevokePrevious: &yes})
	if err != nil || revoked.PreviousSigningSecret != "" {
		t.Fatalf("revoking rotation = %v, %v", revoked, err)
	}
}
