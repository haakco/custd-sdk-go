package custd

import (
	"context"
	"fmt"
	"net/http"
)

type MeasurementAdminClient struct {
	Projects *MeasurementProjectAdminClient
}

type MeasurementClient struct {
	Projects          *MeasurementProjectClient
	UncertaintyModels *UncertaintyModelClient
	Predictions       *PredictionClient
	client            *CustdClient
}

type MeasurementCSVImportResponse struct {
	ImportID string                         `json:"importId"`
	Accepted int                            `json:"accepted"`
	Rejected int                            `json:"rejected"`
	Results  []MeasurementObservationResult `json:"results"`
	// CompletedTargetUUID names the active target an accepted measurement
	// reached, which the import marked met.
	CompletedTargetUUID string `json:"completedTargetUuid,omitempty"`
}

func newMeasurementAdminClient(admin *AdminClient) *MeasurementAdminClient {
	return &MeasurementAdminClient{Projects: &MeasurementProjectAdminClient{admin: admin}}
}

func newMeasurementClient(client *CustdClient) *MeasurementClient {
	measurement := &MeasurementClient{client: client}
	measurement.Projects = &MeasurementProjectClient{measurement: measurement}
	measurement.UncertaintyModels = &UncertaintyModelClient{measurement: measurement}
	measurement.Predictions = &PredictionClient{measurement: measurement}
	return measurement
}

func (c *MeasurementProjectAdminClient) SubmitObservation(
	ctx context.Context,
	projectUuid string,
	observation MeasurementObservationInput,
) (*MeasurementObservationBulkResponse, error) {
	return c.SubmitObservations(ctx, projectUuid, MeasurementObservationBulkRequest{
		Rows: []MeasurementObservationInput{observation},
	})
}

func (c *MeasurementProjectAdminClient) SubmitObservations(
	ctx context.Context,
	projectUuid string,
	req MeasurementObservationBulkRequest,
) (*MeasurementObservationBulkResponse, error) {
	response, err := callFor[MeasurementObservationBulkResponse](ctx, c.admin.client, apiCall{
		surface: adminSurface, method: http.MethodPost, path: "/api/v1/admin/measurement/projects/{projectUuid}/observations:bulk",
		actingCompany: true,
		values:        []string{projectUuid}, body: req,
	})
	if err != nil {
		return nil, err
	}
	if err := validateMeasurementResults(response.Results, len(req.Rows)); err != nil {
		return nil, err
	}
	return response, nil
}

func (c *MeasurementProjectAdminClient) ImportCSVString(
	ctx context.Context,
	projectUuid string,
	csv string,
	expectedRows int,
) (*MeasurementCSVImportResponse, error) {
	response, err := callFor[MeasurementCSVImportResponse](ctx, c.admin.client, apiCall{
		surface: adminSurface, method: http.MethodPost, path: "/api/v1/admin/measurement/projects/{projectUuid}/observations:csv",
		actingCompany: true,
		values:        []string{projectUuid}, body: map[string]string{"csv": csv},
	})
	if err != nil {
		return nil, err
	}
	if err := validateMeasurementResults(response.Results, expectedRows); err != nil {
		return nil, err
	}
	return response, nil
}

func validateMeasurementResults(results []MeasurementObservationResult, submittedRows int) error {
	if len(results) != submittedRows {
		return fmt.Errorf(
			"custd: measurement result count %d does not match submitted row count %d",
			len(results), submittedRows,
		)
	}
	for i, result := range results {
		if result.Success && result.ObservationUUID == "" {
			return fmt.Errorf("custd: measurement result %d missing observationUuid", i)
		}
	}
	return nil
}
