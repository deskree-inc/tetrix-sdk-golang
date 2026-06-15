package tetrixaidb

import (
	"context"
	"encoding/json"
)

// =====================================================================
// Organizations
// =====================================================================

// CreateOrg creates a new organization. Requires superadmin or platform_admin.
func (c *Client) CreateOrg(ctx context.Context, name string) (*Organization, error) {
	raw, err := c.request(ctx, "CREATE_ORG", map[string]string{"name": name})
	if err != nil {
		return nil, err
	}
	var resp Organization
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode CREATE_ORG response: "+err.Error(), false)
	}
	return &resp, nil
}

// GetOrg retrieves organization details. Pass empty orgID for caller's org.
func (c *Client) GetOrg(ctx context.Context, orgID string) (*Organization, error) {
	raw, err := c.request(ctx, "GET_ORG", map[string]string{"orgId": orgID})
	if err != nil {
		return nil, err
	}
	var resp Organization
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode GET_ORG response: "+err.Error(), false)
	}
	return &resp, nil
}

// UpdateOrg renames an organization. Requires superadmin or platform_admin.
func (c *Client) UpdateOrg(ctx context.Context, orgID, name string) (*Organization, error) {
	raw, err := c.request(ctx, "UPDATE_ORG", map[string]string{"orgId": orgID, "name": name})
	if err != nil {
		return nil, err
	}
	var resp Organization
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode UPDATE_ORG response: "+err.Error(), false)
	}
	return &resp, nil
}

// DeleteOrg deletes an organization. Requires superadmin or platform_admin.
func (c *Client) DeleteOrg(ctx context.Context, orgID string) error {
	_, err := c.request(ctx, "DELETE_ORG", map[string]string{"orgId": orgID})
	return err
}

// ListOrgs lists all organizations. Requires superadmin or platform_admin.
func (c *Client) ListOrgs(ctx context.Context) (*ListOrgsResponse, error) {
	raw, err := c.request(ctx, "LIST_ORGS", struct{}{})
	if err != nil {
		return nil, err
	}
	var resp ListOrgsResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode LIST_ORGS response: "+err.Error(), false)
	}
	return &resp, nil
}

// =====================================================================
// Users
// =====================================================================

// CreateUserRequest holds parameters for creating a user.
type CreateUserRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	OrgID    string `json:"orgId,omitempty"`
	Role     string `json:"role,omitempty"`
}

// CreateUser creates a user in an organization. Requires org admin.
func (c *Client) CreateUser(ctx context.Context, req *CreateUserRequest) (*User, error) {
	raw, err := c.request(ctx, "CREATE_USER", req)
	if err != nil {
		return nil, err
	}
	var resp User
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode CREATE_USER response: "+err.Error(), false)
	}
	return &resp, nil
}

// GetUser retrieves user details. Users can always view themselves.
func (c *Client) GetUser(ctx context.Context, userID string) (*User, error) {
	raw, err := c.request(ctx, "GET_USER", map[string]string{"userId": userID})
	if err != nil {
		return nil, err
	}
	var resp User
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode GET_USER response: "+err.Error(), false)
	}
	return &resp, nil
}

// UpdateUserRequest holds parameters for updating a user.
type UpdateUserRequest struct {
	UserID       string `json:"userId"`
	Role         string `json:"role,omitempty"`
	PlatformRole string `json:"platformRole,omitempty"`
}

// UpdateUser updates a user's role or platform role.
func (c *Client) UpdateUser(ctx context.Context, req *UpdateUserRequest) (*User, error) {
	raw, err := c.request(ctx, "UPDATE_USER", req)
	if err != nil {
		return nil, err
	}
	var resp User
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode UPDATE_USER response: "+err.Error(), false)
	}
	return &resp, nil
}

// DeleteUser deletes a user. Requires org admin.
func (c *Client) DeleteUser(ctx context.Context, userID string) error {
	_, err := c.request(ctx, "DELETE_USER", map[string]string{"userId": userID})
	return err
}

// ListUsers lists users in an organization. Pass empty orgID for caller's org.
func (c *Client) ListUsers(ctx context.Context, orgID string) (*ListUsersResponse, error) {
	payload := map[string]string{}
	if orgID != "" {
		payload["orgId"] = orgID
	}
	raw, err := c.request(ctx, "LIST_USERS", payload)
	if err != nil {
		return nil, err
	}
	var resp ListUsersResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode LIST_USERS response: "+err.Error(), false)
	}
	return &resp, nil
}

// =====================================================================
// Teams
// =====================================================================

// CreateTeam creates a team. Pass empty orgID for caller's org.
func (c *Client) CreateTeam(ctx context.Context, name, orgID string) (*Team, error) {
	payload := map[string]string{"name": name}
	if orgID != "" {
		payload["orgId"] = orgID
	}
	raw, err := c.request(ctx, "CREATE_TEAM", payload)
	if err != nil {
		return nil, err
	}
	var resp Team
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode CREATE_TEAM response: "+err.Error(), false)
	}
	return &resp, nil
}

// GetTeam retrieves team details.
func (c *Client) GetTeam(ctx context.Context, teamID string) (*Team, error) {
	raw, err := c.request(ctx, "GET_TEAM", map[string]string{"teamId": teamID})
	if err != nil {
		return nil, err
	}
	var resp Team
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode GET_TEAM response: "+err.Error(), false)
	}
	return &resp, nil
}

// UpdateTeam renames a team.
func (c *Client) UpdateTeam(ctx context.Context, teamID, name string) (*Team, error) {
	raw, err := c.request(ctx, "UPDATE_TEAM", map[string]string{"teamId": teamID, "name": name})
	if err != nil {
		return nil, err
	}
	var resp Team
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode UPDATE_TEAM response: "+err.Error(), false)
	}
	return &resp, nil
}

// DeleteTeam deletes a team.
func (c *Client) DeleteTeam(ctx context.Context, teamID string) error {
	_, err := c.request(ctx, "DELETE_TEAM", map[string]string{"teamId": teamID})
	return err
}

// ListTeams lists teams in an organization. Pass empty orgID for caller's org.
func (c *Client) ListTeams(ctx context.Context, orgID string) (*ListTeamsResponse, error) {
	payload := map[string]string{}
	if orgID != "" {
		payload["orgId"] = orgID
	}
	raw, err := c.request(ctx, "LIST_TEAMS", payload)
	if err != nil {
		return nil, err
	}
	var resp ListTeamsResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode LIST_TEAMS response: "+err.Error(), false)
	}
	return &resp, nil
}

// =====================================================================
// Team Members
// =====================================================================

// AddTeamMember adds a user to a team. Default role is "member".
func (c *Client) AddTeamMember(ctx context.Context, teamID, userID, role string) error {
	if role == "" {
		role = "member"
	}
	_, err := c.request(ctx, "ADD_TEAM_MEMBER", map[string]string{
		"teamId": teamID,
		"userId": userID,
		"role":   role,
	})
	return err
}

// RemoveTeamMember removes a user from a team.
func (c *Client) RemoveTeamMember(ctx context.Context, teamID, userID string) error {
	_, err := c.request(ctx, "REMOVE_TEAM_MEMBER", map[string]string{
		"teamId": teamID,
		"userId": userID,
	})
	return err
}

// ListTeamMembers lists members of a team.
func (c *Client) ListTeamMembers(ctx context.Context, teamID string) (*ListTeamMembersResponse, error) {
	raw, err := c.request(ctx, "LIST_TEAM_MEMBERS", map[string]string{"teamId": teamID})
	if err != nil {
		return nil, err
	}
	var resp ListTeamMembersResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode LIST_TEAM_MEMBERS response: "+err.Error(), false)
	}
	return &resp, nil
}

// =====================================================================
// Entity Permissions
// =====================================================================

// GrantPermission grants access to an entity. Default permission is "read".
func (c *Client) GrantPermission(ctx context.Context, entityID, granteeType, granteeID, permission string) error {
	if permission == "" {
		permission = "read"
	}
	_, err := c.request(ctx, "GRANT_PERMISSION", map[string]string{
		"entityId":    entityID,
		"granteeType": granteeType,
		"granteeId":   granteeID,
		"permission":  permission,
	})
	return err
}

// RevokePermission revokes access to an entity.
func (c *Client) RevokePermission(ctx context.Context, entityID, granteeType, granteeID string) error {
	_, err := c.request(ctx, "REVOKE_PERMISSION", map[string]string{
		"entityId":    entityID,
		"granteeType": granteeType,
		"granteeId":   granteeID,
	})
	return err
}

// ListPermissions lists all permission grants on an entity.
func (c *Client) ListPermissions(ctx context.Context, entityID string) (*ListPermissionsResponse, error) {
	raw, err := c.request(ctx, "LIST_PERMISSIONS", map[string]string{"entityId": entityID})
	if err != nil {
		return nil, err
	}
	var resp ListPermissionsResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, newError(ErrInternal, "decode LIST_PERMISSIONS response: "+err.Error(), false)
	}
	return &resp, nil
}
