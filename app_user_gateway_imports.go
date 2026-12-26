package custd

import (
	"context"
	"errors"
	"net/http"
	"time"
)

type gatewayImport struct {
	ImportDetail
	Headers []string             `json:"headers"`
	Schema  []AppUserImportField `json:"schema"`
	Rows    []RowRecord          `json:"rows"`
}

type gatewayCommitResult struct {
	ImportID      string     `json:"importId"`
	Status        string     `json:"status"`
	CommittedRows int64      `json:"committedRows"`
	SkippedRows   int64      `json:"skippedRows"`
	CommittedAt   *time.Time `json:"committedAt,omitempty"`
}

type gatewayUndoResult struct {
	ImportID   string     `json:"importId"`
	Status     string     `json:"status"`
	UndoneRows int64      `json:"undoneRows"`
	UndoneAt   *time.Time `json:"undoneAt,omitempty"`
}

func (g *AppUserGateway) importRoutes() []gatewayRoute {
	return []gatewayRoute{
		{method: http.MethodPost, path: "/csv-imports", imports: true, status: http.StatusCreated, run: g.createImport},
		{method: http.MethodGet, path: "/csv-imports/*", imports: true, status: http.StatusOK, run: g.getImport},
		{method: http.MethodPut, path: "/csv-imports/*/mapping", imports: true, status: http.StatusOK, run: g.mapImport},
		{method: http.MethodPatch, path: "/csv-imports/*/rows", imports: true, status: http.StatusOK, run: g.patchImport},
		{method: http.MethodPost, path: "/csv-imports/*/commit", imports: true, status: http.StatusOK, run: g.commitImport},
		{method: http.MethodPost, path: "/csv-imports/*/undo", imports: true, status: http.StatusOK, run: g.undoImport},
	}
}

func (g *AppUserGateway) importSchema() []FieldRule {
	var schema []FieldRule
	for _, field := range g.imports.Fields {
		schema = append(schema, field.FieldRule)
	}
	return schema
}

func (g *AppUserGateway) createImport(ctx context.Context, call *gatewayCall) (any, error) {
	var input struct {
		Filename   *string           `json:"filename"`
		CSVContent *string           `json:"csvContent"`
		Mapping    map[string]string `json:"mapping"`
	}
	if err := decodeGatewayBody(call.body, &input); err != nil {
		return nil, err
	}
	if input.Filename == nil || input.CSVContent == nil {
		return nil, invalidGatewayRequest()
	}
	previewLimit := int64(gatewayImportPreviewRows)
	return g.importView(g.app.Imports.Create(ctx, call.principal.OrganisationID, CreateCSVImportRequest{
		Filename: *input.Filename, CSVContent: *input.CSVContent, Mapping: input.Mapping,
		PreviewLimit: &previewLimit, Schema: g.importSchema(),
	}))
}

func (g *AppUserGateway) getImport(ctx context.Context, call *gatewayCall) (any, error) {
	limit, limitErr := gatewayNumber(call.query, "limit", gatewayImportPreviewRows)
	offset, offsetErr := gatewayNumber(call.query, "offset", 0)
	onlyErrors, onlyErrorsErr := gatewayBoolean(call.query, "onlyErrors")
	if err := errors.Join(limitErr, offsetErr, onlyErrorsErr); err != nil {
		return nil, err
	}
	return g.importView(g.app.Imports.Get(ctx, call.principal.OrganisationID, call.id, limit, offset, onlyErrors))
}

func (g *AppUserGateway) mapImport(ctx context.Context, call *gatewayCall) (any, error) {
	var input struct {
		Mapping map[string]string `json:"mapping"`
	}
	if err := decodeGatewayBody(call.body, &input); err != nil {
		return nil, err
	}
	if input.Mapping == nil {
		return nil, invalidGatewayRequest()
	}
	request := UpdateCSVMappingRequest{Mapping: input.Mapping, Schema: g.importSchema()}
	if _, err := g.app.Imports.UpdateMapping(ctx, call.principal.OrganisationID, call.id, request); err != nil {
		return nil, err
	}
	return g.readImport(ctx, call)
}

func (g *AppUserGateway) patchImport(ctx context.Context, call *gatewayCall) (any, error) {
	var input struct {
		Rows []struct {
			RowNumber *int64            `json:"rowNumber"`
			Values    map[string]string `json:"values"`
		} `json:"rows"`
	}
	if err := decodeGatewayBody(call.body, &input); err != nil {
		return nil, err
	}
	if input.Rows == nil {
		return nil, invalidGatewayRequest()
	}
	request := PatchCSVRowsRequest{}
	for _, row := range input.Rows {
		if row.RowNumber == nil || row.Values == nil {
			return nil, invalidGatewayRequest()
		}
		request.Rows = append(request.Rows, RowPatch{RowNumber: *row.RowNumber, Values: row.Values})
	}
	if _, err := g.app.Imports.PatchRows(ctx, call.principal.OrganisationID, call.id, request); err != nil {
		return nil, err
	}
	return g.readImport(ctx, call)
}

func (g *AppUserGateway) readImport(ctx context.Context, call *gatewayCall) (any, error) {
	return g.importView(g.app.Imports.Get(ctx, call.principal.OrganisationID, call.id, gatewayImportPreviewRows, 0, false))
}

// importView adds the app's labels and never leaves a list null for the import screen.
func (g *AppUserGateway) importView(detail *ImportDetail, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	labels := map[string]string{}
	for _, field := range g.imports.Fields {
		labels[field.Name] = field.Label
	}
	view := gatewayImport{
		ImportDetail: *detail, Headers: append([]string{}, detail.Headers...),
		Schema: []AppUserImportField{}, Rows: append([]RowRecord{}, detail.Rows...),
	}
	for _, rule := range detail.Schema {
		view.Schema = append(view.Schema, AppUserImportField{FieldRule: rule, Label: labels[rule.Name]})
	}
	for i := range view.Rows {
		view.Rows[i].Errors = append([]CellError{}, view.Rows[i].Errors...)
	}
	return view, nil
}

func (g *AppUserGateway) commitImport(ctx context.Context, call *gatewayCall) (any, error) {
	var input struct {
		SkipInvalid bool `json:"skipInvalid"`
	}
	if err := decodeGatewayBody(call.body, &input); err != nil {
		return nil, err
	}
	var result any
	committed, err := g.app.Imports.Commit(ctx, call.principal.OrganisationID, call.id, CommitCSVImportRequest{SkipInvalid: &input.SkipInvalid})
	result = committed
	if err != nil {
		detail, finishedErr := g.finishedImport(ctx, call, err, gatewayImportCommitted)
		if finishedErr != nil {
			return nil, finishedErr
		}
		result = gatewayCommitResult{
			ImportID: call.id, Status: detail.Status, CommittedRows: detail.ValidRows,
			SkippedRows: detail.ErrorRows, CommittedAt: detail.CommittedAt,
		}
	}
	return result, g.handOverRows(ctx, call)
}

func (g *AppUserGateway) undoImport(ctx context.Context, call *gatewayCall) (any, error) {
	var result any
	undone, err := g.app.Imports.Undo(ctx, call.principal.OrganisationID, call.id)
	result = undone
	if err != nil {
		detail, finishedErr := g.finishedImport(ctx, call, err, gatewayImportUndone)
		if finishedErr != nil {
			return nil, finishedErr
		}
		result = gatewayUndoResult{
			ImportID: call.id, Status: detail.Status, UndoneRows: detail.ValidRows, UndoneAt: detail.UndoneAt,
		}
	}
	if g.imports.OnUndone != nil && g.imports.OnUndone(ctx, call.principal, call.id) != nil {
		return nil, refuseGateway(http.StatusInternalServerError, gatewayImportHandlerFailed)
	}
	return result, nil
}

// finishedImport returns the import when Custd already moved it to status, so
// a failed handover can be retried. Otherwise it returns cause.
func (g *AppUserGateway) finishedImport(ctx context.Context, call *gatewayCall, cause error, status string) (*ImportDetail, error) {
	var requestErr *RequestError
	if !errors.As(cause, &requestErr) || gatewayProblemCode(requestErr) != gatewayInvalidImportState {
		return nil, cause
	}
	detail, err := g.app.Imports.Get(ctx, call.principal.OrganisationID, call.id, 1, 0, false)
	if err != nil {
		return nil, err
	}
	if detail.Status != status {
		return nil, cause
	}
	return detail, nil
}

func (g *AppUserGateway) handOverRows(ctx context.Context, call *gatewayCall) error {
	if g.imports.OnCommitted == nil {
		return nil
	}
	for offset := int64(0); ; offset += gatewayImportBatchRows {
		page, err := g.app.Imports.Get(ctx, call.principal.OrganisationID, call.id, gatewayImportBatchRows, offset, false)
		if err != nil {
			return err
		}
		rows := validGatewayRows(page.Rows)
		if len(rows) > 0 && g.imports.OnCommitted(ctx, call.principal, call.id, rows) != nil {
			return refuseGateway(http.StatusInternalServerError, gatewayImportHandlerFailed)
		}
		if len(page.Rows) < gatewayImportBatchRows {
			return nil
		}
	}
}

func validGatewayRows(rows []RowRecord) []AppUserImportedRow {
	var valid []AppUserImportedRow
	for i := range rows {
		if rows[i].Valid {
			valid = append(valid, AppUserImportedRow{RowNumber: rows[i].RowNumber, Values: rows[i].Mapped})
		}
	}
	return valid
}
