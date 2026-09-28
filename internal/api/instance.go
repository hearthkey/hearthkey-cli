package api

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

// InstanceSettings is GET /instance/settings. ID is the instance's own id,
// stable for the life of the server (D02): the only per-server identifier,
// shown by "hk instance show".
type InstanceSettings struct {
	ID                    string         `json:"id"`
	RequireMfa            string         `json:"requireMfa"`
	HiddenBuiltInRoles    []string       `json:"hiddenBuiltInRoles"`
	UsersWithoutMfa       int            `json:"usersWithoutMfa"`
	HiddenRoleAssignments map[string]int `json:"hiddenRoleAssignments"`
}

// InstanceSettingsFor reads the settings scoped to the population a
// require-mfa level of "admins" or "everyone" would apply to, for
// usersWithoutMfa; "" reads them unscoped.
func (c *Client) InstanceSettingsFor(ctx context.Context, level string) (InstanceSettings, error) {
	path := "/api/v1/instance/settings"
	if level != "" {
		path += "?for=" + url.QueryEscape(level)
	}
	var s InstanceSettings
	err := c.do(ctx, http.MethodGet, path, nil, &s)
	return s, err
}

// InstanceSettings reads the unscoped settings.
func (c *Client) InstanceSettings(ctx context.Context) (InstanceSettings, error) {
	return c.InstanceSettingsFor(ctx, "")
}

// UpdateInstanceSettingsRequest is a PATCH /instance/settings; a nil field
// is left alone.
type UpdateInstanceSettingsRequest struct {
	RequireMfa         *string   `json:"requireMfa,omitempty"`
	HiddenBuiltInRoles *[]string `json:"hiddenBuiltInRoles,omitempty"`
}

// UpdateInstanceSettings changes one or more instance-wide settings.
func (c *Client) UpdateInstanceSettings(ctx context.Context, req UpdateInstanceSettingsRequest) (InstanceSettings, error) {
	var s InstanceSettings
	err := c.do(ctx, http.MethodPatch, "/api/v1/instance/settings", req, &s)
	return s, err
}

// ProjectCreatePermissions is the one permissions document instance
// privileges accept today.
func ProjectCreatePermissions() []Rule {
	return []Rule{{Subject: "project", Action: []string{"create"}}}
}

// InstancePrivilege is one grant of an instance permission to a user or
// group, besides what instance admins always have.
type InstancePrivilege struct {
	ID                       string     `json:"id"`
	Subject                  Principal  `json:"subject"`
	User                     *PersonRef `json:"user"`
	Group                    *GroupRef  `json:"group"`
	Permissions              []Rule     `json:"permissions"`
	IsTemporary              bool       `json:"isTemporary"`
	TemporaryMode            string     `json:"temporaryMode"`
	TemporaryRange           string     `json:"temporaryRange"`
	TemporaryAccessStartTime *time.Time `json:"temporaryAccessStartTime"`
	TemporaryAccessEndTime   *time.Time `json:"temporaryAccessEndTime"`
	Expired                  bool       `json:"expired"`
	CreatedBy                PersonRef  `json:"createdBy"`
	CreatedAt                time.Time  `json:"createdAt"`
}

// ListInstancePrivileges lists the part of every grant, optionally narrowed
// to one subject, that p selects; expired rows are included, marked.
func (c *Client) ListInstancePrivileges(ctx context.Context, subjectType, subjectID string, p Page) (List[InstancePrivilege], error) {
	return pages(p, func(q url.Values) ([]InstancePrivilege, string, *int, error) {
		if subjectType != "" {
			q.Set("type", subjectType)
		}
		if subjectID != "" {
			q.Set("subjectId", subjectID)
		}
		var page struct {
			Privileges []InstancePrivilege `json:"privileges"`
			listPage
		}
		err := c.do(ctx, http.MethodGet, "/api/v1/instance/privileges?"+q.Encode(), nil, &page)
		return page.Privileges, page.NextCursor, page.TotalCount, err
	})
}

// GrantInstancePrivilegeRequest creates one grant.
type GrantInstancePrivilegeRequest struct {
	Subject        Principal `json:"subject"`
	Permissions    []Rule    `json:"permissions"`
	TemporaryRange string    `json:"temporaryRange,omitempty"`
}

// GrantInstancePrivilege gives a user or group an instance permission.
func (c *Client) GrantInstancePrivilege(ctx context.Context, req GrantInstancePrivilegeRequest) (InstancePrivilege, error) {
	var p InstancePrivilege
	err := c.do(ctx, http.MethodPost, "/api/v1/instance/privileges", req, &p)
	return p, err
}

// RevokeInstancePrivilege deletes one grant by id.
func (c *Client) RevokeInstancePrivilege(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/api/v1/instance/privileges/"+url.PathEscape(id), nil, nil)
}
