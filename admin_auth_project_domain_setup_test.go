package custd

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"
)

func readSetupBinding(t *testing.T, name string) *AuthDomainBinding {
	t.Helper()
	var bindings map[string]json.RawMessage
	if err := json.Unmarshal(readContractFixture(t, "auth-domain-setup.json"), &bindings); err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	client, _ := newSurfaceClient(t, http.StatusOK, string(bindings[name]))
	binding, err := client.Admin.AuthProjects.GetEnvironmentAuthDomain(
		t.Context(), "project-1", "environment-1", AuthProjectRequestOptions{})
	if err != nil {
		t.Fatalf("GetEnvironmentAuthDomain: %v", err)
	}
	return binding
}

// TestAuthDomainSetupWaitingForASlot proves an accepted address without a slot reads as pending, with the
// step that waits and why.
func TestAuthDomainSetupWaitingForASlot(t *testing.T) {
	binding := readSetupBinding(t, "waitingForSlot")

	if binding.SlotRef != "" || binding.Status != AuthProjectDomainPending || binding.Lifecycle != AuthProjectDomainUnclaimed {
		t.Fatalf("binding = %+v", binding)
	}
	setup := binding.Setup
	if setup == nil || setup.State != AuthDomainSetupStateInProgress || !setup.Slow || setup.FinishedAt != nil {
		t.Fatalf("setup = %+v", setup)
	}
	want := []AuthDomainSetupStepName{
		AuthDomainSetupStepNameDirectory, AuthDomainSetupStepNameService,
		AuthDomainSetupStepNameAddress, AuthDomainSetupStepNameLoginPage,
	}
	for i, step := range setup.Steps {
		if step.Name != want[i] {
			t.Fatalf("step %d = %q, want %q", i, step.Name, want[i])
		}
	}
	first, second := setup.Steps[0], setup.Steps[1]
	if len(setup.Steps) != len(want) || first.State != AuthDomainSetupStepStateInProgress ||
		first.Reason != AuthDomainSetupStepReasonCapacityUnavailable || first.StartedAt == nil {
		t.Fatalf("steps = %+v", setup.Steps)
	}
	if second.State != AuthDomainSetupStepStateWaiting || second.Reason != "" || second.StartedAt != nil {
		t.Fatalf("second step = %+v", second)
	}
}

func TestAuthDomainSetupEnds(t *testing.T) {
	ready := readSetupBinding(t, "ready").Setup
	if ready.State != AuthDomainSetupStateReady || ready.FinishedAt == nil ||
		ready.FinishedAt.Format(time.RFC3339) != "2026-12-24T09:00:24Z" || ready.Steps[3].State != AuthDomainSetupStepStateDone {
		t.Fatalf("ready = %+v", ready)
	}
	failed := readSetupBinding(t, "failed").Setup
	if failed.State != AuthDomainSetupStateFailed || failed.Steps[2].State != AuthDomainSetupStepStateFailed ||
		failed.Steps[2].Reason != AuthDomainSetupStepReasonDNSRecordMissing {
		t.Fatalf("failed = %+v", failed)
	}
}

// TestAuthDomainSetUpAgain proves a returning environment tells whether people were restored, and that a
// removed address reads as retired.
func TestAuthDomainSetUpAgain(t *testing.T) {
	again := readSetupBinding(t, "setUpAgain").Setup
	if again.Users != AuthDomainSetupUsersRestored || again.Steps[0].Reason != AuthDomainSetupStepReasonPreviousServiceRestoring {
		t.Fatalf("setup = %+v", again)
	}
	if users := readSetupBinding(t, "ready").Setup.Users; users != AuthDomainSetupUsersEmpty {
		t.Fatalf("users = %q", users)
	}
	if users := readSetupBinding(t, "waitingForSlot").Setup.Users; users != "" {
		t.Fatalf("first address users = %q", users)
	}
	if removed := readSetupBinding(t, "removed"); removed.Status != AuthProjectDomainStatusRetired || removed.Setup != nil {
		t.Fatalf("removed = %+v", removed)
	}
}

func TestAuthDomainWithoutSetupAndWithLaterValues(t *testing.T) {
	if setup := readSetupBinding(t, "withoutSetup").Setup; setup != nil {
		t.Fatalf("setup = %+v, want nil", setup)
	}
	later := readSetupBinding(t, "addedLater").Setup
	if later.State != "added-later" || later.Users != "added-later" || later.Steps[0].Name != "added-later" || later.Steps[0].Reason != "added-later" {
		t.Fatalf("setup = %+v", later)
	}
}

// TestAuthDomainLimitRefusalIsTyped proves a refused address reads as counts, and that other refusals
// carry none.
func TestAuthDomainLimitRefusalIsTyped(t *testing.T) {
	client, _ := newSurfaceClient(t, http.StatusConflict, string(readContractFixture(t, "auth-domain-limit-reached-problem.json")))

	_, err := client.Admin.AuthProjects.MintDomain(
		t.Context(), "project-1", "environment-1", MintAuthDomainRequest{Label: "acme"}, AuthProjectRequestOptions{})

	var requestErr *RequestError
	if !errors.As(err, &requestErr) || requestErr.Problem == nil {
		t.Fatalf("error = %#v, want RequestError with problem", err)
	}
	problem := requestErr.Problem
	if problem.Code != AuthProjectDomainLimitReachedCode || problem.Used == nil || *problem.Used != 12 ||
		problem.Limit == nil || *problem.Limit != 10 || problem.Retryability != RetryabilityNone {
		t.Fatalf("problem = %#v", problem)
	}
	other := parseProblem(readContractFixture(t, "machine-access-blocked-problem.json"))
	often := parseProblem(readContractFixture(t, "auth-domain-set-up-too-often-problem.json"))
	if often.Code != AuthProjectDomainSetUpTooOftenCode || often.RetryAt == nil ||
		!often.RetryAt.Equal(time.Date(2026, 12, 31, 9, 30, 0, 0, time.UTC)) || often.Limit != nil {
		t.Fatalf("too often = %#v", often)
	}
	if problem.RetryAt != nil || other.Used != nil || other.Limit != nil {
		t.Fatalf("other refusal has counts: %#v", other)
	}
	if zero := parseProblem([]byte(`{"title":"Conflict","used":0,"limit":0}`)); zero.Limit == nil || *zero.Limit != 0 {
		t.Fatalf("zero limit = %#v", zero)
	}
}

// TestReleaseNamesTheAddress proves a release sends the creation time with all its digits, since a cut value
// fits no address, and sends no body when it names none.
func TestReleaseNamesTheAddress(t *testing.T) {
	const createdAt = "2026-12-24T01:02:03.456789Z"
	client, doer := newSurfaceClient(t, http.StatusOK, `{"createdAt":"`+createdAt+`","status":"retired"}`)
	projects := client.Admin.AuthProjects

	released, err := projects.ReleaseEnvironmentAuthDomain(
		t.Context(), "project-1", "environment-1", AuthProjectRequestOptions{})
	if err != nil {
		t.Fatalf("release the current address: %v", err)
	}
	if _, err := projects.ReleaseEnvironmentAuthDomainAddress(t.Context(), "project-1", "environment-1",
		ReleaseAuthDomainRequest{CreatedAt: &released.CreatedAt}, AuthProjectRequestOptions{}); err != nil {
		t.Fatalf("release a named address: %v", err)
	}

	if body := doer.requests[0].Body; len(body) != 0 {
		t.Fatalf("body without an address = %s", body)
	}
	if got, want := string(doer.requests[1].Body), `{"createdAt":"`+createdAt+`"}`; got != want {
		t.Fatalf("body = %s, want %s", got, want)
	}
}
