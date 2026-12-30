package custd

import (
	"context"
	mathrand "math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	// maxWaitingErrorReports bounds the memory that reports take while Custd is down.
	maxWaitingErrorReports = 10
	errorResendJitter      = 0.2
	maxErrorRetryAfter     = time.Minute
	// maxErrorRetryAfterDigits keeps the seconds within a time.Duration.
	maxErrorRetryAfterDigits = 9
)

// errorResendWaits is how long a report waits before each resend.
var errorResendWaits = [...]time.Duration{2 * time.Second, 10 * time.Second, 30 * time.Second}

// errorResendWait gives the wait before the next try, or false to give up. A status of 0 means that no answer came.
// random is from 0 to 1. contract-fixtures/error-resend.json holds the rule for every SDK.
func errorResendWait(resends, status int, retryAfter time.Duration, random float64) (time.Duration, bool) {
	isTemporary := status == 0 || status == http.StatusTooManyRequests || status >= http.StatusInternalServerError
	if !isTemporary || resends >= len(errorResendWaits) || retryAfter > maxErrorRetryAfter {
		return 0, false
	}
	wait := max(errorResendWaits[resends], retryAfter)
	return wait + time.Duration(float64(wait)*errorResendJitter*random), true
}

// parseErrorRetryAfter is 0 for a header that is not whole seconds.
func parseErrorRetryAfter(header string) time.Duration {
	header = strings.TrimSpace(header)
	if len(header) > maxErrorRetryAfterDigits && strings.Trim(header, "0123456789") == "" {
		return maxErrorRetryAfter + time.Second
	}
	seconds, err := strconv.ParseUint(header, 10, 32)
	if err != nil {
		return 0
	}
	return time.Duration(seconds) * time.Second
}

// scheduleResend takes over a report after its failed first try, and returns at once. It is false when the report is
// not sent again. The caller holds mu.
func (r *ErrorReporter) scheduleResend(event ErrorCaptureEvent, first ErrorCaptureResult) bool {
	if first.Status == 0 && first.Outcome != ErrorCaptureUnavailable {
		return false // It was not sent at all.
	}
	wait, isResent := errorResendWait(0, first.Status, first.retryAfter, mathrand.Float64())
	if !isResent || r.stats.Waiting >= maxWaitingErrorReports {
		return false
	}
	r.stats.Waiting++
	r.wg.Add(1)
	go r.resend(event, first, wait)
	return true
}

// resend tries a report again until Custd has it, refuses it, or no try is left. It counts only how that ended.
func (r *ErrorReporter) resend(event ErrorCaptureEvent, result ErrorCaptureResult, wait time.Duration) {
	defer r.wg.Done()
	for resends, isResent := 1, true; isResent; resends++ {
		notBefore := time.Now().Add(result.retryAfter)
		isClosing := r.waitToResend(wait)
		if isClosing && time.Now().Before(notBefore) {
			break // The server asked for no request yet, and a process that ends does not wait for that.
		}
		result = r.send(r.ctx, event)
		if isClosing {
			break
		}
		wait, isResent = errorResendWait(resends, result.Status, result.retryAfter, mathrand.Float64())
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stats.Waiting--
	r.count(result.Outcome)
}

// waitToResend is true when the reporter closes, so that the report gets one last try.
func (r *ErrorReporter) waitToResend(wait time.Duration) bool {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-timer.C:
		return false
	case <-r.closing:
		return true
	}
}

// send makes one try with a capture client of its own, so a long-running process has no limit of twenty errors.
func (r *ErrorReporter) send(ctx context.Context, event ErrorCaptureEvent) ErrorCaptureResult {
	client, err := NewErrorCaptureClient(r.config)
	if err != nil {
		return ErrorCaptureResult{Outcome: ErrorCaptureUnavailable}
	}
	return client.CaptureEvent(ctx, event)
}
