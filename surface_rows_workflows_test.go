package custd

import (
	"context"
	"encoding/json"
	"io"
)

// workflowSurfaceRows are the durable workflow and app review calls.
var workflowSurfaceRows = []surfaceRow{
	{
		id:   "workflow-api GET /api/v1/workflows/environments",
		path: "/api/v1/workflows/environments",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Workflows.ListWorkflowEnvironments(context.Background())
			return err
		},
	},
	{
		id:   "workflow-api GET /api/v1/workflows/environments/{environmentUuid}/definitions",
		path: "/api/v1/workflows/environments/env-1/definitions",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Workflows.ListWorkflowDefinitions(context.Background(), "env-1")
			return err
		},
	},
	{
		id:   "workflow-api GET /api/v1/workflows/environments/{environmentUuid}/definitions/{workflowKey}",
		path: "/api/v1/workflows/environments/env-1/definitions/backup",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Workflows.GetWorkflowDefinition(context.Background(), "env-1", "backup")
			return err
		},
	},
	{
		id:   "workflow-api PUT /api/v1/workflows/environments/{environmentUuid}/definitions/{workflowKey}",
		path: "/api/v1/workflows/environments/env-1/definitions/backup",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Workflows.PublishWorkflowDefinition(context.Background(), "env-1", "backup", PublishWorkflowRequest{
				Name: "Backup", Steps: []WorkflowStep{{Key: "copy", Kind: WorkflowStepKindCall, Next: []string{"end"}}},
			})
			return err
		},
	},
	{
		id:   "workflow-api GET /api/v1/workflows/environments/{environmentUuid}/export",
		path: "/api/v1/workflows/environments/env-1/export",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Workflows.ExportWorkflowData(context.Background(), "env-1", "site-42", io.Discard)
			return err
		},
	},
	{
		id:   "workflow-api DELETE /api/v1/workflows/environments/{environmentUuid}/references/{reference}",
		path: "/api/v1/workflows/environments/env-1/references/site-42",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Workflows.EraseWorkflowReference(context.Background(), "env-1", "site-42")
			return err
		},
	},
	{
		id:   "workflow-api GET /api/v1/workflows/environments/{environmentUuid}/runs",
		path: "/api/v1/workflows/environments/env-1/runs",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Workflows.ListWorkflowRuns(context.Background(), "env-1", ListWorkflowRunsOptions{
				Cursor: "run-9", Limit: 10, Status: WorkflowRunStatusNeedsAttention, Reference: "site-42", WorkflowKey: "backup",
			})
			return err
		},
	},
	{
		id:   "workflow-api POST /api/v1/workflows/environments/{environmentUuid}/runs",
		path: "/api/v1/workflows/environments/env-1/runs",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Workflows.StartWorkflowRun(context.Background(), "env-1", StartWorkflowRunRequest{
				WorkflowKey: "backup", Input: json.RawMessage(`{"site":42}`), Reference: "site-42", UniqueKey: "backup-site-42",
			}, "start-1")
			return err
		},
	},
	{
		id:   "workflow-api GET /api/v1/workflows/environments/{environmentUuid}/runs/{runUuid}",
		path: "/api/v1/workflows/environments/env-1/runs/run-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Workflows.GetWorkflowRun(context.Background(), "env-1", "run-1")
			return err
		},
	},
	{
		id:   "workflow-api POST /api/v1/workflows/environments/{environmentUuid}/runs/{runUuid}/cancel",
		path: "/api/v1/workflows/environments/env-1/runs/run-1/cancel",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Workflows.CancelWorkflowRun(context.Background(), "env-1", "run-1")
			return err
		},
	},
	{
		id:   "workflow-api POST /api/v1/workflows/environments/{environmentUuid}/runs/{runUuid}/retry",
		path: "/api/v1/workflows/environments/env-1/runs/run-1/retry",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Workflows.RetryWorkflowRun(context.Background(), "env-1", "run-1")
			return err
		},
	},
	{
		id:   "workflow-api GET /api/v1/workflows/environments/{environmentUuid}/runs/{runUuid}/steps",
		path: "/api/v1/workflows/environments/env-1/runs/run-1/steps",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Workflows.ListWorkflowRunSteps(context.Background(), "env-1", "run-1", "4", 10)
			return err
		},
	},
	{
		id:   "workflow-api GET /api/v1/workflows/environments/{environmentUuid}/settings",
		path: "/api/v1/workflows/environments/env-1/settings",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Workflows.GetWorkflowSettings(context.Background(), "env-1")
			return err
		},
	},
	{
		id:   "workflow-api PUT /api/v1/workflows/environments/{environmentUuid}/settings",
		path: "/api/v1/workflows/environments/env-1/settings",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Workflows.PutWorkflowSettings(context.Background(), "env-1", PutWorkflowSettingsRequest{
				CallURL: "https://hub.example.com/custd", Enabled: true, MaxConcurrentCalls: new(int64(5)), RetentionDays: new(int64(7)),
			})
			return err
		},
	},
	{
		id:   "workflow-api POST /api/v1/workflows/environments/{environmentUuid}/settings/test",
		path: "/api/v1/workflows/environments/env-1/settings/test",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Workflows.TestWorkflowSettings(context.Background(), "env-1")
			return err
		},
	},
	{
		id:   "workflow-api GET /api/v1/workflows/environments/{environmentUuid}/signing-secret",
		path: "/api/v1/workflows/environments/env-1/signing-secret",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Workflows.GetWorkflowSigningSecret(context.Background(), "env-1")
			return err
		},
	},
	{
		id:   "workflow-api POST /api/v1/workflows/environments/{environmentUuid}/signing-secret/rotate",
		path: "/api/v1/workflows/environments/env-1/signing-secret/rotate",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Workflows.RotateWorkflowSigningSecret(context.Background(), "env-1", RotateWorkflowSecretRequest{RevokePrevious: new(true)})
			return err
		},
	},
	{
		id:   "workflow-api GET /api/v1/workflows/environments/{environmentUuid}/usage",
		path: "/api/v1/workflows/environments/env-1/usage",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Workflows.GetWorkflowUsage(context.Background(), "env-1", 7)
			return err
		},
	},
	{
		id:   "workflow-api GET /api/v1/workflows/runs",
		path: "/api/v1/workflows/runs",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Workflows.ListCompanyWorkflowRuns(context.Background(), ListCompanyWorkflowRunsOptions{
				Cursor: "run-9", Limit: 10, Status: WorkflowRunStatusRunning, Reference: "site-42", WorkflowKey: "backup", EnvironmentUUID: "env-1",
			})
			return err
		},
	},
	{
		id:   "workflow-api GET /api/v1/reviews",
		path: "/api/v1/reviews",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Reviews.ListCompanyReviews(context.Background(), ListCompanyReviewsOptions{
				Cursor: "review-9", Limit: 10, Status: ReviewStatusWaiting, TypeKey: "flagged-file", Reference: "site-42", Fingerprint: "sha256:9f2c",
				Answer: "safe", EnvironmentUUID: "env-1",
			})
			return err
		},
	},
	{
		id:   "workflow-api GET /api/v1/reviews/environments/{environmentUuid}/export",
		path: "/api/v1/reviews/environments/env-1/export",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Reviews.ExportReviews(context.Background(), "env-1", "site-42", io.Discard)
			return err
		},
	},
	{
		id:   "workflow-api GET /api/v1/reviews/environments/{environmentUuid}/items",
		path: "/api/v1/reviews/environments/env-1/items",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Reviews.ListReviews(context.Background(), "env-1", ListReviewsOptions{
				Cursor: "review-9", Limit: 10, Status: ReviewStatusDecided, TypeKey: "flagged-file", Reference: "site-42", Fingerprint: "sha256:9f2c",
				Answer: "safe",
			})
			return err
		},
	},
	{
		id:   "workflow-api POST /api/v1/reviews/environments/{environmentUuid}/items",
		path: "/api/v1/reviews/environments/env-1/items",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Reviews.CreateReview(context.Background(), "env-1", CreateReviewRequest{
				TypeKey: "flagged-file", Reference: "site-42", Fingerprint: "sha256:9f2c", Title: "wp-content/a.php",
				Evidence: []ReviewEvidence{{Name: "Changed lines", Text: "+ eval($x);"}},
			})
			return err
		},
	},
	{
		id:   "workflow-api GET /api/v1/reviews/environments/{environmentUuid}/items/{reviewUuid}",
		path: "/api/v1/reviews/environments/env-1/items/review-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Reviews.GetReview(context.Background(), "env-1", "review-1")
			return err
		},
	},
	{
		id:   "workflow-api GET /api/v1/reviews/environments/{environmentUuid}/items/{reviewUuid}/decisions",
		path: "/api/v1/reviews/environments/env-1/items/review-1/decisions",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Reviews.ListReviewDecisions(context.Background(), "env-1", "review-1", "decision-9", 10)
			return err
		},
	},
	{
		id:   "workflow-api POST /api/v1/reviews/environments/{environmentUuid}/items/{reviewUuid}/decisions",
		path: "/api/v1/reviews/environments/env-1/items/review-1/decisions",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Reviews.DecideReview(context.Background(), "env-1", "review-1", DecideReviewRequest{Answer: "safe", Reason: "A theme file."})
			return err
		},
	},
	{
		id:   "workflow-api DELETE /api/v1/reviews/environments/{environmentUuid}/references/{reference}",
		path: "/api/v1/reviews/environments/env-1/references/site-42",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Reviews.EraseReviewReference(context.Background(), "env-1", "site-42")
			return err
		},
	},
	{
		id:   "workflow-api GET /api/v1/reviews/environments/{environmentUuid}/types",
		path: "/api/v1/reviews/environments/env-1/types",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Reviews.ListReviewTypes(context.Background(), "env-1")
			return err
		},
	},
	{
		id:   "workflow-api GET /api/v1/reviews/environments/{environmentUuid}/types/{typeKey}",
		path: "/api/v1/reviews/environments/env-1/types/flagged-file",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Reviews.GetReviewType(context.Background(), "env-1", "flagged-file")
			return err
		},
	},
	{
		id:   "workflow-api PUT /api/v1/reviews/environments/{environmentUuid}/types/{typeKey}",
		path: "/api/v1/reviews/environments/env-1/types/flagged-file",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Reviews.DeclareReviewType(context.Background(), "env-1", "flagged-file", DeclareReviewTypeRequest{
				Name: "Flagged file", Answers: []ReviewAnswer{{Key: "safe", Name: "Safe"}}, CoversMatching: new(true),
			})
			return err
		},
	},
}
