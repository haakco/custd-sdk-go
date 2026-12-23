package custd

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// AuthProjectPermission is one application permission an environment defines.
type AuthProjectPermission struct {
	ID              string    `json:"id"`
	EnvironmentID   string    `json:"environmentId"`
	Slug            string    `json:"slug"`
	Name            string    `json:"name"`
	PermissionGroup string    `json:"permissionGroup"`
	Description     string    `json:"description"`
	CreatedAt       time.Time `json:"createdAt"`
}

// AuthProjectPermissionList is every permission an environment defines.
type AuthProjectPermissionList struct {
	ProjectID     string                  `json:"projectId"`
	EnvironmentID string                  `json:"environmentId"`
	Permissions   []AuthProjectPermission `json:"permissions"`
}

// AuthProjectPermissionUpsertRequest defines or updates the permission the path names.
type AuthProjectPermissionUpsertRequest struct {
	Name            string `json:"name"`
	PermissionGroup string `json:"permissionGroup"`
	Description     string `json:"description"`
}

// AuthProjectRole is one application role. OrganisationID is set only on an organisation's own
// custom role; Permissions are permission slugs.
type AuthProjectRole struct {
	ID             string    `json:"id"`
	EnvironmentID  string    `json:"environmentId"`
	OrganisationID string    `json:"organisationId,omitempty"`
	Slug           string    `json:"slug"`
	Name           string    `json:"name"`
	IsSystem       bool      `json:"isSystem"`
	Permissions    []string  `json:"permissions"`
	CreatedAt      time.Time `json:"createdAt"`
}

// AuthProjectRoleList is an environment's application roles.
type AuthProjectRoleList struct {
	ProjectID     string            `json:"projectId"`
	EnvironmentID string            `json:"environmentId"`
	Roles         []AuthProjectRole `json:"roles"`
}

// AuthProjectRoleCreateRequest creates an environment role, or one organisation's custom role
// when OrganisationID is set.
type AuthProjectRoleCreateRequest struct {
	OrganisationID string   `json:"organisationId,omitempty"`
	Slug           string   `json:"slug"`
	Name           string   `json:"name"`
	Permissions    []string `json:"permissions"`
}

// AuthProjectRoleUpdateRequest replaces a role's name and whole permission set.
type AuthProjectRoleUpdateRequest struct {
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
}

// AuthProjectMembershipRolesRequest replaces every role a membership holds.
type AuthProjectMembershipRolesRequest struct {
	Roles []string `json:"roles"`
}

// AuthProjectMembershipRoles is a membership's resulting roles and effective permissions.
type AuthProjectMembershipRoles struct {
	ProjectID      string   `json:"projectId"`
	EnvironmentID  string   `json:"environmentId"`
	MembershipID   string   `json:"membershipId"`
	OrganisationID string   `json:"organisationId"`
	PrimaryRole    string   `json:"primaryRole"`
	Roles          []string `json:"roles"`
	Permissions    []string `json:"permissions"`
}

// ListAuthProjectPermissions lists the application permissions an environment defines.
func (c *AuthProjectAdminClient) ListAuthProjectPermissions(
	ctx context.Context, projectID, environmentID string, options AuthProjectRequestOptions,
) (*AuthProjectPermissionList, error) {
	var out AuthProjectPermissionList
	path := authProjectEnvironmentPath(projectID, environmentID) + "/permissions"
	err := c.admin.requestWithHeaders(ctx, http.MethodGet, path, nil, &out, authProjectHeaders(options))
	return &out, err
}

// UpsertAuthProjectPermission defines or updates one environment permission.
func (c *AuthProjectAdminClient) UpsertAuthProjectPermission(
	ctx context.Context, projectID, environmentID, permissionSlug string, req AuthProjectPermissionUpsertRequest,
	options AuthProjectRequestOptions,
) (*AuthProjectPermission, error) {
	var out AuthProjectPermission
	path := authProjectPermissionPath(projectID, environmentID, permissionSlug)
	err := c.admin.requestWithHeaders(ctx, http.MethodPut, path, req, &out, authProjectHeaders(options))
	return &out, err
}

// DeleteAuthProjectPermission deletes an environment permission no role uses.
func (c *AuthProjectAdminClient) DeleteAuthProjectPermission(
	ctx context.Context, projectID, environmentID, permissionSlug string, options AuthProjectRequestOptions,
) error {
	path := authProjectPermissionPath(projectID, environmentID, permissionSlug)
	return c.admin.requestWithHeaders(ctx, http.MethodDelete, path, nil, nil, authProjectHeaders(options))
}

// ListAuthProjectRoles lists an environment's application roles. A non-empty organisationID is
// sent as the organisation filter.
func (c *AuthProjectAdminClient) ListAuthProjectRoles(
	ctx context.Context, projectID, environmentID, organisationID string, options AuthProjectRequestOptions,
) (*AuthProjectRoleList, error) {
	var out AuthProjectRoleList
	path := siteQueryPath(
		authProjectRolesPath(projectID, environmentID), url.Values{"organisationId": {strings.TrimSpace(organisationID)}},
	)
	err := c.admin.requestWithHeaders(ctx, http.MethodGet, path, nil, &out, authProjectHeaders(options))
	return &out, err
}

// CreateAuthProjectRole creates an environment or organisation-custom application role.
func (c *AuthProjectAdminClient) CreateAuthProjectRole(
	ctx context.Context, projectID, environmentID string, req AuthProjectRoleCreateRequest,
	options AuthProjectRequestOptions,
) (*AuthProjectRole, error) {
	var out AuthProjectRole
	path := authProjectRolesPath(projectID, environmentID)
	err := c.admin.requestWithHeaders(ctx, http.MethodPost, path, req, &out, authProjectHeaders(options))
	return &out, err
}

// UpdateAuthProjectRole replaces an application role's name and permission set.
func (c *AuthProjectAdminClient) UpdateAuthProjectRole(
	ctx context.Context, projectID, environmentID, roleID string, req AuthProjectRoleUpdateRequest,
	options AuthProjectRequestOptions,
) (*AuthProjectRole, error) {
	var out AuthProjectRole
	path := authProjectRolesPath(projectID, environmentID) + "/" + url.PathEscape(roleID)
	err := c.admin.requestWithHeaders(ctx, http.MethodPut, path, req, &out, authProjectHeaders(options))
	return &out, err
}

// DeleteAuthProjectRole deletes a custom application role no membership holds.
func (c *AuthProjectAdminClient) DeleteAuthProjectRole(
	ctx context.Context, projectID, environmentID, roleID string, options AuthProjectRequestOptions,
) error {
	path := authProjectRolesPath(projectID, environmentID) + "/" + url.PathEscape(roleID)
	return c.admin.requestWithHeaders(ctx, http.MethodDelete, path, nil, nil, authProjectHeaders(options))
}

// SetAuthProjectMembershipRoles replaces the application roles one membership holds.
func (c *AuthProjectAdminClient) SetAuthProjectMembershipRoles(
	ctx context.Context, projectID, environmentID, membershipID string, req AuthProjectMembershipRolesRequest,
	options AuthProjectRequestOptions,
) (*AuthProjectMembershipRoles, error) {
	var out AuthProjectMembershipRoles
	path := authProjectEnvironmentPath(projectID, environmentID) + "/memberships/" + url.PathEscape(membershipID) + "/roles"
	err := c.admin.requestWithHeaders(ctx, http.MethodPut, path, req, &out, authProjectHeaders(options))
	return &out, err
}

func authProjectRolesPath(projectID, environmentID string) string {
	return authProjectEnvironmentPath(projectID, environmentID) + "/roles"
}

func authProjectPermissionPath(projectID, environmentID, permissionSlug string) string {
	return authProjectEnvironmentPath(projectID, environmentID) + "/permissions/" + url.PathEscape(permissionSlug)
}
