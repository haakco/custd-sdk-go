package custd

import "context"

var domainReleaseSurfaceRows = []surfaceRow{
	{
		id:   "admin-api GET /api/v1/admin/domain-holders",
		path: "/api/v1/admin/domain-holders",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.DomainReleases.ListDomainHolders(context.Background(), "www.example.com")
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/domain-releases",
		path: "/api/v1/admin/domain-releases",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.DomainReleases.ReleaseDomain(context.Background(), DomainReleaseRequest{
				Name: "www.example.com", CompanySlug: "acme", Reason: "r",
			})
			return err
		},
	},
}
