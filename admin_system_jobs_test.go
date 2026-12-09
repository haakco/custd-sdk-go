package custd

import (
	"net/http"
	"testing"
	"time"
)

func TestSystemJobsStatusAndRetry(t *testing.T) {
	const baseURL = "https://example.invalid"
	doer := &captureDoer{
		status: http.StatusOK,
		body: `{
			"queueCounts":[{"queue":"notifications","kind":"mail","state":"available","count":2,"oldestWaitingAt":"2026-11-18T09:30:00Z"}],
			"recentFailures":[{"jobId":17,"queue":"notifications","kind":"mail","attempts":3,"maxAttempts":3,"failedAt":"2026-11-18T09:00:00Z"}],
			"outboxes":[{"name":"app_items","pending":1,"failed":0},
				{"name":"notification_deliveries","pending":2,"failed":0,
				 "oldestPendingAt":"2026-11-18T09:25:00Z","lastRetryReason":"authentication_rejected"}],
			"realtimeEvents":12
		}`,
		headers: map[string]string{requestIDHeader: "status-request"},
	}
	client := newAdminTestClient(t, doer, baseURL).Admin.System
	status, metadata, err := client.ListJobs(t.Context())
	if err != nil || metadata.RequestID != "status-request" {
		t.Fatalf("list jobs metadata = %+v, error = %v", metadata, err)
	}
	if len(status.QueueCounts) != 1 || status.QueueCounts[0].OldestWaitingAt == nil ||
		len(status.RecentFailures) != 1 || len(status.Outboxes) != 2 || status.RealtimeEvents != 12 {
		t.Fatalf("job status = %+v", status)
	}
	legacy, notification := status.Outboxes[0], status.Outboxes[1]
	wantPendingAt := time.Date(2026, time.November, 18, 9, 25, 0, 0, time.UTC)
	if legacy.OldestPendingAt != nil || legacy.LastRetryReason != "" ||
		notification.OldestPendingAt == nil || !notification.OldestPendingAt.Equal(wantPendingAt) ||
		notification.LastRetryReason != JobOutboxRetryAuthenticationRejected {
		t.Fatalf("unexpected outbox timing or retry category: %+v", status.Outboxes)
	}
	if request := doer.requests[0]; request.Method != http.MethodGet || request.URL != baseURL+"/api/v1/admin/jobs" {
		t.Fatalf("list jobs request = %s %s", request.Method, request.URL)
	}

	doer.status, doer.body = http.StatusAccepted, `{"jobId":17}`
	doer.headers[requestIDHeader] = "retry-request"
	receipt, metadata, err := client.RetryJob(t.Context(), status.RecentFailures[0].JobID)
	if err != nil || receipt.JobID != 17 || metadata.RequestID != "retry-request" {
		t.Fatalf("retry receipt = %+v, metadata = %+v, error = %v", receipt, metadata, err)
	}
	if request := doer.requests[1]; request.Method != http.MethodPost || request.URL != baseURL+"/api/v1/admin/jobs/17/retry" || len(request.Body) != 0 {
		t.Fatalf("retry job request = %s %s, body length %d", request.Method, request.URL, len(request.Body))
	}
}

func TestApproveDirectoryStoreEraseSendsReason(t *testing.T) {
	const baseURL = "https://example.invalid"
	doer := &captureDoer{
		status:  http.StatusOK,
		body:    `{"ref":"kratos-dir-3","state":"stopped","eraseAfter":"2026-12-12T00:00:00Z","approvedAt":"2026-12-09T12:00:00Z"}`,
		headers: map[string]string{requestIDHeader: "approve-request"},
	}
	approval, metadata, err := newAdminTestClient(t, doer, baseURL).Admin.System.
		ApproveDirectoryStoreErase(t.Context(), "kratos-dir-3", "environment retired")
	if err != nil || approval.State != "stopped" || metadata.RequestID != "approve-request" ||
		!approval.EraseAfter.Equal(time.Date(2026, time.December, 12, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("approval = %+v, metadata = %+v, error = %v", approval, metadata, err)
	}
	request := doer.requests[0]
	if request.Method != http.MethodPost ||
		request.URL != baseURL+"/api/v1/admin/auth-directory-stores/kratos-dir-3/erase-approval" ||
		string(request.Body) != `{"reason":"environment retired"}` {
		t.Fatalf("approve request = %s %s %s", request.Method, request.URL, request.Body)
	}
}
