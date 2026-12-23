package custd

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestDatabaseExportBodyNamesOnlyAChosenSource(t *testing.T) {
	for name, test := range map[string]struct {
		request AppHostingDatabaseExportRequest
		want    string
	}{
		"live database": {want: ""},
		"native backup": {AppHostingDatabaseExportRequest{SourceID: "backup-1"}, `{"sourceId":"backup-1"}`},
	} {
		t.Run(name, func(t *testing.T) {
			client, doer := newSurfaceClient(t, http.StatusAccepted, `{}`)
			if _, err := client.AppHosting.RequestDatabaseExport(context.Background(), appHostingSurfaceEnv, test.request); err != nil {
				t.Fatal(err)
			}
			assertSentJSON(t, doer, test.want)
		})
	}
}

func TestOptionalRequestFieldsOnTheWire(t *testing.T) {
	ctx := context.Background()
	for name, test := range map[string]struct {
		call func(*CustdClient) error
		want string
	}{
		"campaign run for a saved segment": {func(c *CustdClient) error {
			_, err := c.Admin.CampaignEmail.StartRun(ctx, "acme", CampaignRunScheduleRequest{
				ID: "run-1", AudienceSegmentID: "segment-1", ScheduledAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
				Campaign: CampaignTestSelection{Values: map[string]string{}},
			})
			return err
		}, `{"audienceSegmentId":"segment-1","campaign":{"revision":"","values":{}},"id":"run-1","scheduledAt":"2026-01-02T03:04:05Z"}`},
		"measurement project company": {func(c *CustdClient) error {
			_, err := c.Admin.Measurement.Projects.Create(ctx, MeasurementProjectCreate{CompanySlug: "acme"})
			return err
		}, `{"companySlug":"acme","projectCode":"","name":"","kind":"","series":[],"target":{"targetCode":"","name":"","state":""}}`},
		"unnamed mobile error key": {func(c *CustdClient) error {
			_, err := c.Admin.Sites.CreateMobileErrorKey(ctx, "acme", "site-1", CreateMobileErrorKeyRequest{})
			return err
		}, `{}`},
		"cleanup plan without optional filters": {func(c *CustdClient) error {
			_, err := c.Admin.Ingest.CreateCleanupPlan(ctx, CleanupPlanCreateRequest{Mode: "generated-data", DryRun: true, Execute: new(false), ApprovedS3Prefixes: []string{"p/"}})
			return err
		}, `{"mode":"generated-data","dryRun":true,"execute":false,"approvedS3Prefixes":["p/"]}`},
		"prediction resume reason": {func(c *CustdClient) error {
			return c.Admin.Predictions.ResumeDefinition(ctx, "acme", "definition-1", PredictionPauseRequest{Reason: "data fixed"})
		}, `{"reason":"data fixed"}`},
		"prediction archive reason": {func(c *CustdClient) error {
			return c.Admin.Predictions.ArchiveDefinition(ctx, "acme", "definition-1", PredictionPauseRequest{Reason: "retired"})
		}, `{"reason":"retired"}`},
		"GitHub callback without an installation": {func(c *CustdClient) error {
			_, err := c.AppHosting.CompleteGitHub(ctx, appHostingSurfaceEnv, AppHostingGitHubCallbackRequest{State: "s", Code: "c"})
			return err
		}, `{"state":"s","code":"c"}`},
	} {
		t.Run(name, func(t *testing.T) {
			client, doer := newSurfaceClient(t, http.StatusOK, `{}`)
			if err := test.call(client); err != nil {
				t.Fatal(err)
			}
			assertSentJSON(t, doer, test.want)
		})
	}
}
