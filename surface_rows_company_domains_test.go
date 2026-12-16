package custd

import "context"

var companyDomainSurfaceRows = []surfaceRow{
	{
		id:   "admin-api GET /api/v1/domains",
		path: "/api/v1/domains",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Domains.List(context.Background())
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/domains",
		path: "/api/v1/domains",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Domains.Add(context.Background(), CompanyDomainCreateRequest{Name: "example.com"})
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/domains/{domainUuid}",
		path: "/api/v1/domains/u-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Domains.Get(context.Background(), "u-1")
			return err
		},
	},
	{
		id:   "admin-api DELETE /api/v1/domains/{domainUuid}",
		path: "/api/v1/domains/u-1",
		call: func(e *surfaceEnv) error {
			return e.client.Admin.Domains.Remove(context.Background(), "u-1")
		},
	},
	{
		id:   "admin-api POST /api/v1/domains/{domainUuid}/check",
		path: "/api/v1/domains/u-1/check",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Domains.Check(context.Background(), "u-1")
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/domains/{domainUuid}/approval",
		path: "/api/v1/domains/u-1/approval",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Domains.Approve(context.Background(), "u-1")
			return err
		},
	},
	{
		id:   "admin-api DELETE /api/v1/domains/{domainUuid}/approval",
		path: "/api/v1/domains/u-1/approval",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Domains.WithdrawApproval(context.Background(), "u-1")
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/domains/{domainUuid}/take-over",
		path: "/api/v1/domains/u-1/take-over",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Domains.PreviewTakeover(context.Background(), "u-1")
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/domains/{domainUuid}/take-over",
		path: "/api/v1/domains/u-1/take-over",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Domains.TakeOver(context.Background(), "u-1")
			return err
		},
	},
}
