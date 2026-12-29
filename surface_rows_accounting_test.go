package custd

import "context"

var (
	accountingAmountColumn = int64(1)
	accountingMapping      = StatementMapping{Delimiter: ",", Columns: []string{"Date", "Amount"}, HasHeader: true, Day: StatementDayColumn{Column: 0, Format: "YYYY-MM-DD"}, Money: StatementMoneyColumns{Style: "signed", DecimalMark: ".", Amount: &accountingAmountColumn}}
	accountingInvoice      = SentReceivableInvoice{Reference: "inv-1", Number: "INV-1", ClientName: "Example Client", Currency: "ZAR", Owed: "100.00", Revision: 1}
)

// accountingSurfaceRows are the bank receipts operations.
var accountingSurfaceRows = []surfaceRow{
	{
		id:   "accounting-api GET /api/v1/accounting/bank-lines",
		path: "/api/v1/accounting/bank-lines",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.ListBankLines(context.Background(), "open", "account-1", "line-0", 10)
			return err
		},
	},
	{
		id:   "accounting-api GET /api/v1/accounting/bank-lines/{lineUuid}",
		path: "/api/v1/accounting/bank-lines/line-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.GetBankLine(context.Background(), "line-1")
			return err
		},
	},
	{
		id:   "accounting-api POST /api/v1/accounting/bank-lines/{lineUuid}/approve",
		path: "/api/v1/accounting/bank-lines/line-1/approve",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.ApproveBankLine(context.Background(), "line-1", ApproveBankLineRequest{ExpectedRemaining: "100.00", Matches: []ApprovedMatch{{InvoiceUUID: "invoice-1", Amount: "100.00", ExpectedOpen: "100.00"}}})
			return err
		},
	},
	{
		id:   "accounting-api POST /api/v1/accounting/bank-lines/{lineUuid}/ignore",
		path: "/api/v1/accounting/bank-lines/line-1/ignore",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.IgnoreBankLine(context.Background(), "line-1", IgnoreBankLineRequest{Reason: "Interest"})
			return err
		},
	},
	{
		id:   "accounting-api GET /api/v1/accounting/choices",
		path: "/api/v1/accounting/choices",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.GetAccountingChoices(context.Background())
			return err
		},
	},
	{
		id:   "accounting-api POST /api/v1/accounting/environments/{environmentUuid}/invoices",
		path: "/api/v1/accounting/environments/env-1/invoices",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.SendReceivableInvoices(context.Background(), "env-1", SendReceivableInvoicesRequest{SourceSystem: "billing", Invoices: []SentReceivableInvoice{accountingInvoice}})
			return err
		},
	},
	{
		id:   "accounting-api GET /api/v1/accounting/environments/{environmentUuid}/matches",
		path: "/api/v1/accounting/environments/env-1/matches",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.CollectReceivableMatches(context.Background(), "env-1")
			return err
		},
	},
	{
		id:   "accounting-api POST /api/v1/accounting/environments/{environmentUuid}/matches/{matchUuid}/result",
		path: "/api/v1/accounting/environments/env-1/matches/match-1/result",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.ReportReceivableMatchResult(context.Background(), "env-1", "match-1", ReportReceivableMatchResultRequest{Result: "recorded", PaymentReference: "match-1", Invoice: &accountingInvoice})
			return err
		},
	},
	{
		id:   "accounting-api GET /api/v1/accounting/environments/{environmentUuid}/match-undos",
		path: "/api/v1/accounting/environments/env-1/match-undos",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.CollectMatchUndos(context.Background(), "env-1")
			return err
		},
	},
	{
		id:   "accounting-api POST /api/v1/accounting/environments/{environmentUuid}/matches/{matchUuid}/undo-result",
		path: "/api/v1/accounting/environments/env-1/matches/match-1/undo-result",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.ReportMatchUndo(context.Background(), "env-1", "match-1", ReportMatchUndoRequest{Result: ReportedUndoResultUndone, Invoice: &accountingInvoice})
			return err
		},
	},
	{
		id:   "accounting-api POST /api/v1/accounting/matches/{matchUuid}/undo",
		path: "/api/v1/accounting/matches/match-1/undo",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.UndoReceivableMatch(context.Background(), "match-1", UndoReceivableMatchRequest{Reason: "Wrong client", MoveTo: &MoveMatchTarget{InvoiceUUID: "invoice-2", ExpectedOpen: "100.00"}})
			return err
		},
	},
	{
		id:   "accounting-api GET /api/v1/accounting/invoices",
		path: "/api/v1/accounting/invoices",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.ListReceivableInvoices(context.Background(), "INV-1")
			return err
		},
	},
	{
		id:   "accounting-api GET /api/v1/accounting/legal-entities",
		path: "/api/v1/accounting/legal-entities",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.ListLegalEntities(context.Background())
			return err
		},
	},
	{
		id:   "accounting-api POST /api/v1/accounting/legal-entities",
		path: "/api/v1/accounting/legal-entities",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.AddLegalEntity(context.Background(), AddLegalEntityRequest{Name: "Example Company", CountryCode: "ZA", HomeCurrency: "ZAR", TimeZone: "Africa/Johannesburg", FinancialYearStartMonth: 3})
			return err
		},
	},
	{
		id:   "accounting-api GET /api/v1/accounting/matches",
		path: "/api/v1/accounting/matches",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.ListReceivableMatches(context.Background(), "waiting", 10)
			return err
		},
	},
	{
		id:   "accounting-api GET /api/v1/accounting/payment-accounts",
		path: "/api/v1/accounting/payment-accounts",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.ListPaymentAccounts(context.Background())
			return err
		},
	},
	{
		id:   "accounting-api POST /api/v1/accounting/payment-accounts",
		path: "/api/v1/accounting/payment-accounts",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.AddPaymentAccount(context.Background(), AddPaymentAccountRequest{LegalEntityUUID: "entity-1", Name: "Main account", Currency: "ZAR"})
			return err
		},
	},
	{
		id:   "accounting-api POST /api/v1/accounting/payment-accounts/{accountUuid}/statements",
		path: "/api/v1/accounting/payment-accounts/account-1/statements",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.UploadBankStatement(context.Background(), "account-1", UploadBankStatementRequest{Content: []byte("Date")})
			return err
		},
	},
	{
		id:   "accounting-api POST /api/v1/accounting/payment-accounts/{accountUuid}/statements/preview",
		path: "/api/v1/accounting/payment-accounts/account-1/statements/preview",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.PreviewBankStatement(context.Background(), "account-1", PreviewBankStatementRequest{Content: []byte("Date"), Mapping: &accountingMapping})
			return err
		},
	},
	{
		id:   "accounting-api GET /api/v1/accounting/statement-layouts",
		path: "/api/v1/accounting/statement-layouts",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.ListStatementLayouts(context.Background())
			return err
		},
	},
	{
		id:   "accounting-api POST /api/v1/accounting/statement-layouts",
		path: "/api/v1/accounting/statement-layouts",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.CreateStatementLayout(context.Background(), SaveStatementLayoutRequest{Name: "Example bank", Mapping: accountingMapping})
			return err
		},
	},
	{
		id:   "accounting-api PUT /api/v1/accounting/statement-layouts/{layoutUuid}",
		path: "/api/v1/accounting/statement-layouts/layout-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.UpdateStatementLayout(context.Background(), "layout-1", SaveStatementLayoutRequest{Name: "Example bank", Mapping: accountingMapping})
			return err
		},
	},
	{
		id:   "accounting-api DELETE /api/v1/accounting/statement-layouts/{layoutUuid}",
		path: "/api/v1/accounting/statement-layouts/layout-1",
		call: func(e *surfaceEnv) error {
			return e.client.Accounting.DeleteStatementLayout(context.Background(), "layout-1")
		},
	},
	{
		id:   "accounting-api GET /api/v1/accounting/statements",
		path: "/api/v1/accounting/statements",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.ListBankStatements(context.Background(), 10)
			return err
		},
	},
	{
		id:   "accounting-api GET /api/v1/accounting/status",
		path: "/api/v1/accounting/status",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Accounting.GetAccountingStatus(context.Background())
			return err
		},
	},
}
