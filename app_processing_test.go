package custd

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestAppProcessingRoutesFollowWireContract(t *testing.T) {
	ctx := t.Context()

	t.Run("create job", func(t *testing.T) {
		doer := newCaptureDoer(http.StatusAccepted, `{"jobId":"job-1","environmentId":"env-1","status":"queued","organisationId":"org-1","fileId":"file-1"}`)
		client := newAdminTestClient(t, doer, "http://localhost:8080")
		job, err := client.Admin.AuthProjects.CreateAppProcessingJob(ctx, "env-1", AppProcessingCreateJobRequest{
			FileID: "file-1", OrganisationID: "org-1", Mode: AppProcessingModeAuto,
		})
		if err != nil {
			t.Fatalf("CreateAppProcessingJob: %v", err)
		}
		if job.JobID != "job-1" || job.Status != "queued" {
			t.Fatalf("job = %+v", job)
		}
		req := doer.requests[0]
		if req.Method != http.MethodPost || req.URL != "http://localhost:8080/api/v1/processing/environments/env-1/jobs" {
			t.Fatalf("request = %s %s", req.Method, req.URL)
		}
		var sent AppProcessingCreateJobRequest
		if err := json.Unmarshal(req.Body, &sent); err != nil {
			t.Fatalf("unmarshal sent: %v", err)
		}
		if sent.FileID != "file-1" || sent.OrganisationID != "org-1" || sent.Mode != AppProcessingModeAuto {
			t.Fatalf("sent = %+v", sent)
		}
	})

	t.Run("list get status and merge", func(t *testing.T) {
		const orgID = "01950000-0000-7000-8000-000000000001"
		doer := newCaptureDoer(http.StatusOK, `{"jobs":[{"jobId":"job-1"}]}`)
		client := newAdminTestClient(t, doer, "http://localhost:8080")
		list, err := client.Admin.AuthProjects.ListAppProcessingJobs(ctx, "env-1", orgID)
		if err != nil || len(list.Jobs) != 1 {
			t.Fatalf("ListAppProcessingJobs = (%+v, %v)", list, err)
		}
		if doer.requests[0].URL != "http://localhost:8080/api/v1/processing/environments/env-1/jobs?organisationId="+orgID {
			t.Fatalf("list url = %s", doer.requests[0].URL)
		}

		doer2 := newCaptureDoer(http.StatusOK, `{"jobId":"job-1"}`)
		client2 := newAdminTestClient(t, doer2, "http://localhost:8080")
		if _, err := client2.Admin.AuthProjects.GetAppProcessingJob(ctx, "env-1", "job-1", orgID); err != nil {
			t.Fatalf("GetAppProcessingJob: %v", err)
		}
		if doer2.requests[0].URL != "http://localhost:8080/api/v1/processing/environments/env-1/jobs/job-1?organisationId="+orgID {
			t.Fatalf("get url = %s", doer2.requests[0].URL)
		}

		doer3 := newCaptureDoer(http.StatusOK, `{"status":"ready","environmentId":"env-1","workerCount":2}`)
		client3 := newAdminTestClient(t, doer3, "http://localhost:8080")
		st, err := client3.Admin.AuthProjects.GetAppProcessingStatus(ctx, "env-1")
		if err != nil || st.WorkerCount != 2 {
			t.Fatalf("GetAppProcessingStatus = (%+v, %v)", st, err)
		}

		doer4 := newCaptureDoer(http.StatusCreated, `{"jobId":"merged-1","status":"completed"}`)
		client4 := newAdminTestClient(t, doer4, "http://localhost:8080")
		merged, err := client4.Admin.AuthProjects.MergeAppProcessingCandidates(ctx, "env-1", AppProcessingMergeCandidatesRequest{
			OrganisationID: orgID, SourceResultUUIDs: []string{"r1", "r2"},
		})
		if err != nil || merged.JobID != "merged-1" || doer4.requests[0].Method != http.MethodPost {
			t.Fatalf("MergeAppProcessingCandidates = (%+v, %v)", merged, err)
		}
	})
}
