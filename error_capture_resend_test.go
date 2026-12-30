package custd

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type errorResendRule struct {
	Jitter     float64
	MaxWaiting int
	Cases      []struct {
		Name        string
		Resends     int
		Status      *int
		RetryAfter  *string
		WaitSeconds *float64
	}
}

func readErrorResendRule(t *testing.T) errorResendRule {
	t.Helper()
	content, err := os.ReadFile("../contract-fixtures/error-resend.json")
	if err != nil {
		t.Fatal(err)
	}
	var rule errorResendRule
	if err := json.Unmarshal(content, &rule); err != nil {
		t.Fatal(err)
	}
	return rule
}

func TestWhenAnErrorReportIsSentAgain(t *testing.T) {
	rule := readErrorResendRule(t)
	if len(rule.Cases) == 0 || rule.Jitter != errorResendJitter || rule.MaxWaiting != maxWaitingErrorReports {
		t.Fatalf("%+v", rule)
	}
	for _, tc := range rule.Cases {
		status, retryAfter := 0, ""
		if tc.Status != nil {
			status = *tc.Status
		}
		if tc.RetryAfter != nil {
			retryAfter = *tc.RetryAfter
		}
		for _, random := range []float64{0, 1} {
			wait, isResent := errorResendWait(tc.Resends, status, parseErrorRetryAfter(retryAfter), random)
			if isResent != (tc.WaitSeconds != nil) {
				t.Errorf("%s: resent %v", tc.Name, isResent)
			}
			if isResent && wait != time.Duration(*tc.WaitSeconds*(1+rule.Jitter*random)*float64(time.Second)) {
				t.Errorf("%s: wait %v", tc.Name, wait)
			}
		}
	}
	if parseErrorRetryAfter("99999999999999999999") <= maxErrorRetryAfter {
		t.Error("a very long Retry-After was ignored")
	}
}

type errorAnswers struct {
	answers []int
	header  http.Header
	bodies  []string
}

// RoundTrip gives the next answer, and the last one again after that. 0 is no answer.
func (a *errorAnswers) RoundTrip(request *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(request.Body)
	if err != nil {
		return nil, err
	}
	status := a.answers[min(len(a.bodies), len(a.answers)-1)]
	a.bodies = append(a.bodies, string(body))
	if status == 0 {
		return nil, errors.New("no answer")
	}
	return &http.Response{StatusCode: status, Header: a.header, Body: http.NoBody}, nil
}

func newResendReporter(t *testing.T, answers *errorAnswers) *ErrorReporter {
	t.Helper()
	reporter, err := NewErrorReporter(ErrorCaptureConfig{
		BaseURL: "https://errors.example.test", WriteKey: "site_pk_" + strings.Repeat("r", 48), Environment: "test",
		HTTPClient: &http.Client{Transport: answers},
	})
	if err != nil {
		t.Fatal(err)
	}
	return reporter
}

func TestErrorReporterSendsTheSameReportAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		answers := &errorAnswers{answers: []int{503, 0, 200}}
		reporter := newResendReporter(t, answers)
		event := reporter.config.snapshot(CaptureExceptionRequest{Error: errors.New("x")})
		result := reporter.CaptureEvent(t.Context(), event)
		if result.Status != 503 || !result.WillResend || reporter.Stats().Waiting != 1 {
			t.Fatal(result, reporter.Stats())
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if len(answers.bodies) != 3 || answers.bodies[0] != answers.bodies[1] || answers.bodies[0] != answers.bodies[2] {
			t.Fatal(answers.bodies)
		}
		if stats := reporter.Stats(); stats != (ErrorReporterStats{Accepted: 1}) {
			t.Fatal(stats)
		}
	})
}

func TestErrorReporterHoldsABoundedNumberOfReports(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		answers := &errorAnswers{answers: []int{0}}
		reporter := newResendReporter(t, answers)
		for range maxWaitingErrorReports + 1 {
			reporter.Report(context.Background(), CaptureExceptionRequest{Error: errors.New("x")})
			synctest.Wait()
		}
		if stats := reporter.Stats(); stats != (ErrorReporterStats{Unavailable: 1, Waiting: maxWaitingErrorReports}) {
			t.Fatal(stats)
		}
		time.Sleep(5 * time.Minute)
		synctest.Wait()
		if stats := reporter.Stats(); stats != (ErrorReporterStats{Unavailable: 1 + maxWaitingErrorReports}) {
			t.Fatal(stats)
		}
		if want := 1 + maxWaitingErrorReports*(1+len(errorResendWaits)); len(answers.bodies) != want {
			t.Fatal(len(answers.bodies), want)
		}
	})
}

func TestErrorReporterTriesOnceMoreWhenItCloses(t *testing.T) {
	for name, tc := range map[string]struct {
		retryAfter string
		requests   int
	}{"at once": {"", 2}, "not before the server allows it": {"30", 1}} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				answers := &errorAnswers{answers: []int{503}, header: http.Header{"Retry-After": {tc.retryAfter}}}
				reporter := newResendReporter(t, answers)
				reporter.Report(context.Background(), CaptureExceptionRequest{Error: errors.New("x")})
				synctest.Wait()
				start := time.Now()
				if err := reporter.Close(t.Context()); err != nil || time.Since(start) != 0 {
					t.Fatal(err, time.Since(start))
				}
				if stats := reporter.Stats(); len(answers.bodies) != tc.requests || stats.Rejected != 1 || stats.Waiting != 0 {
					t.Fatal(len(answers.bodies), stats)
				}
			})
		})
	}
}
