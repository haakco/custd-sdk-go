package custd

import "context"

var protectedDomainSurfaceRows = []surfaceRow{
	{
		id:   "admin-api GET /api/v1/admin/protected-domains",
		path: "/api/v1/admin/protected-domains",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ProtectedDomains.List(context.Background(), ProtectedDomainListOptions{Search: "a", Source: ProtectedDomainSourceRanking, Limit: 1, Offset: 1})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/protected-domains",
		path: "/api/v1/admin/protected-domains",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ProtectedDomains.Add(context.Background(), ProtectedDomainAddRequest{})
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/protected-domains/held",
		path: "/api/v1/admin/protected-domains/held",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ProtectedDomains.ListHeldNames(context.Background())
			return err
		},
	},
	{
		id:   "admin-api DELETE /api/v1/admin/protected-domains/{uuid}",
		path: "/api/v1/admin/protected-domains/u-1",
		call: func(e *surfaceEnv) error {
			return e.client.Admin.ProtectedDomains.Remove(context.Background(), "u-1", "r")
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/protected-domain-exceptions",
		path: "/api/v1/admin/protected-domain-exceptions",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ProtectedDomains.ListExceptions(context.Background(), ProtectedDomainExceptionListOptions{Search: "a", Limit: 1, Offset: 1})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/protected-domain-exceptions",
		path: "/api/v1/admin/protected-domain-exceptions",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ProtectedDomains.AllowException(context.Background(), ProtectedDomainExceptionRequest{})
			return err
		},
	},
	{
		id:   "admin-api DELETE /api/v1/admin/protected-domain-exceptions/{uuid}",
		path: "/api/v1/admin/protected-domain-exceptions/u-1",
		call: func(e *surfaceEnv) error {
			return e.client.Admin.ProtectedDomains.WithdrawException(context.Background(), "u-1", "r")
		},
	},
	{
		id:   "admin-api GET /api/v1/protected-domains/export",
		path: "/api/v1/protected-domains/export",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ProtectedDomainSync.Export(context.Background(), "")
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/protected-domains",
		path: "/api/v1/protected-domains",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.ProtectedDomainSync.Add(context.Background(), ProtectedDomainSyncAddRequest{})
			return err
		},
	},
	{
		id:   "admin-api DELETE /api/v1/protected-domains/{name}",
		path: "/api/v1/protected-domains/absa.co.za",
		call: func(e *surfaceEnv) error {
			return e.client.Admin.ProtectedDomainSync.Remove(context.Background(), "absa.co.za", ProtectedDomainSyncRemoveRequest{})
		},
	},
}
