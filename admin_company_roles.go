package custd

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

// CompanyRoleAdminClient manages the roles a company assigns to its members:
// built-in roles, shown as templates to copy, and roles the company defines.
type CompanyRoleAdminClient struct {
	admin *AdminClient
}

// SuperuserAdminClient grants and removes the platform superuser role. It
// needs platform authority.
type SuperuserAdminClient struct {
	admin *AdminClient
}

// CompanyRole is one role a company can assign. Permissions is exactly what
// the role grants; MemberCount is how many members hold it; UpdatedAt is
// absent for built-in roles.
type CompanyRole struct {
	Slug        string     `json:"slug"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	BuiltIn     bool       `json:"builtIn"`
	Permissions []string   `json:"permissions"`
	MemberCount int64      `json:"memberCount"`
	UpdatedAt   *time.Time `json:"updatedAt,omitempty"`
}

// CompanyRolePermission is one catalogue permission a company role may hold.
type CompanyRolePermission struct {
	Name        string `json:"name"`
	Group       string `json:"group"`
	Description string `json:"description"`
	Dangerous   bool   `json:"dangerous"`
}

// CompanyRoleList lists a company's roles, built-in first, with every
// permission a company role may hold.
type CompanyRoleList struct {
	CompanySlug           string                  `json:"companySlug"`
	Roles                 []CompanyRole           `json:"roles"`
	AssignablePermissions []CompanyRolePermission `json:"assignablePermissions"`
}

// CompanyRoleCreateRequest creates a company role. Groups grant every
// company-role permission in each named group; Permissions add single ones.
type CompanyRoleCreateRequest struct {
	Slug        string   `json:"slug"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Groups      []string `json:"groups,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
}

// CompanyRoleUpdateRequest replaces a company role's name, description and
// permissions.
type CompanyRoleUpdateRequest struct {
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Groups      []string `json:"groups,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
}

// CompanyRoleDeleteResult reports a removed role and how many members it was
// taken from.
type CompanyRoleDeleteResult struct {
	Slug              string `json:"slug"`
	UnassignedMembers int    `json:"unassignedMembers"`
}

// Superuser is a person who holds the platform superuser role.
type Superuser struct {
	UserUUID string    `json:"userUuid"`
	Email    string    `json:"email"`
	Since    time.Time `json:"since"`
}

// SuperuserList lists every current superuser.
type SuperuserList struct {
	Superusers []Superuser `json:"superusers"`
}

// List lists a company's roles and the permissions a role may hold. An empty
// companySlug acts in the caller's own company.
func (c *CompanyRoleAdminClient) List(ctx context.Context, companySlug string) (*CompanyRoleList, error) {
	var out CompanyRoleList
	err := c.admin.request(ctx, http.MethodGet, companyRolePath("", companySlug), nil, &out)
	return &out, err
}

// Get gets one company role.
func (c *CompanyRoleAdminClient) Get(ctx context.Context, companySlug, roleSlug string) (*CompanyRole, error) {
	var out CompanyRole
	err := c.admin.request(ctx, http.MethodGet, companyRolePath(roleSlug, companySlug), nil, &out)
	return &out, err
}

// Create creates a company-defined role.
func (c *CompanyRoleAdminClient) Create(
	ctx context.Context, companySlug string, req CompanyRoleCreateRequest,
) (*CompanyRole, error) {
	var out CompanyRole
	err := c.admin.request(ctx, http.MethodPost, companyRolePath("", companySlug), req, &out)
	return &out, err
}

// Update replaces a company-defined role's name, description and permissions.
func (c *CompanyRoleAdminClient) Update(
	ctx context.Context, companySlug, roleSlug string, req CompanyRoleUpdateRequest,
) (*CompanyRole, error) {
	var out CompanyRole
	err := c.admin.request(ctx, http.MethodPut, companyRolePath(roleSlug, companySlug), req, &out)
	return &out, err
}

// Delete deletes a company-defined role and takes it from every member who
// held it.
func (c *CompanyRoleAdminClient) Delete(
	ctx context.Context, companySlug, roleSlug string,
) (*CompanyRoleDeleteResult, error) {
	var out CompanyRoleDeleteResult
	err := c.admin.request(ctx, http.MethodDelete, companyRolePath(roleSlug, companySlug), nil, &out)
	return &out, err
}

func companyRolePath(roleSlug, companySlug string) string {
	path := "/company-roles"
	if roleSlug != "" {
		path += "/" + url.PathEscape(roleSlug)
	}
	return siteQueryPath(path, url.Values{companySlugQueryParameter: {companySlug}})
}

// List lists every current superuser.
func (c *SuperuserAdminClient) List(ctx context.Context) (*SuperuserList, error) {
	var out SuperuserList
	err := c.admin.request(ctx, http.MethodGet, "/superusers", nil, &out)
	return &out, err
}

// Grant makes a person a superuser and returns the updated list.
func (c *SuperuserAdminClient) Grant(ctx context.Context, userUUID string) (*SuperuserList, error) {
	var out SuperuserList
	err := c.admin.request(ctx, http.MethodPut, "/superusers/"+url.PathEscape(userUUID), nil, &out)
	return &out, err
}

// Remove takes the superuser role from a person and returns the updated list.
// The server refuses to remove the last superuser.
func (c *SuperuserAdminClient) Remove(ctx context.Context, userUUID string) (*SuperuserList, error) {
	var out SuperuserList
	err := c.admin.request(ctx, http.MethodDelete, "/superusers/"+url.PathEscape(userUUID), nil, &out)
	return &out, err
}
