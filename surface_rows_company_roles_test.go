package custd

import "context"

var companyRoleSurfaceRows = []surfaceRow{
	{
		id:   "admin-api GET /api/v1/admin/company-roles",
		path: "/api/v1/admin/company-roles",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.CompanyRoles.List(context.Background(), "")
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/company-roles",
		path: "/api/v1/admin/company-roles",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.CompanyRoles.Create(context.Background(), "", CompanyRoleCreateRequest{})
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/company-roles/{roleSlug}",
		path: "/api/v1/admin/company-roles/support",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.CompanyRoles.Get(context.Background(), "", "support")
			return err
		},
	},
	{
		id:   "admin-api PUT /api/v1/admin/company-roles/{roleSlug}",
		path: "/api/v1/admin/company-roles/support",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.CompanyRoles.Update(context.Background(), "", "support", CompanyRoleUpdateRequest{})
			return err
		},
	},
	{
		id:   "admin-api DELETE /api/v1/admin/company-roles/{roleSlug}",
		path: "/api/v1/admin/company-roles/support",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.CompanyRoles.Delete(context.Background(), "", "support")
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/superusers",
		path: "/api/v1/admin/superusers",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Superusers.List(context.Background())
			return err
		},
	},
	{
		id:   "admin-api PUT /api/v1/admin/superusers/{userUuid}",
		path: "/api/v1/admin/superusers/u-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Superusers.Grant(context.Background(), "u-1")
			return err
		},
	},
	{
		id:   "admin-api DELETE /api/v1/admin/superusers/{userUuid}",
		path: "/api/v1/admin/superusers/u-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.Superusers.Remove(context.Background(), "u-1")
			return err
		},
	},
}
