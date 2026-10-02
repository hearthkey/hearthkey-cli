package api

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

// InstanceSettingsFor reads the settings scoped to the population a
// require-mfa level of "admins" or "everyone" would apply to, for
// usersWithoutMfa; "" reads them unscoped.
func (c *Client) InstanceSettingsFor(ctx context.Context, level MFAPolicy) (InstanceSettings, error) {
	path := "/api/v1/instance/settings"
	if level != "" {
		path += "?for=" + url.QueryEscape(string(level))
	}
	var s InstanceSettings
	err := c.do(ctx, http.MethodGet, path, nil, &s)
	return s, err
}

// InstanceSettings reads the unscoped settings.
func (c *Client) InstanceSettings(ctx context.Context) (InstanceSettings, error) {
	return c.InstanceSettingsFor(ctx, "")
}

// UpdateInstanceSettings changes one or more instance-wide settings.
func (c *Client) UpdateInstanceSettings(ctx context.Context, req UpdateInstanceSettingsRequest) (InstanceSettings, error) {
	var s InstanceSettings
	err := c.do(ctx, http.MethodPatch, "/api/v1/instance/settings", req, &s)
	return s, err
}

// Error codes the licence commands know a next step for.
const (
	ErrLicenseInvalid            = "license_invalid"
	ErrLicenseBoundElsewhere     = "license_bound_elsewhere"
	ErrLicenseSetByEnvironment   = "license_set_by_environment"
	ErrLicenseServiceUnreachable = "license_service_unreachable"
)

// GrantablePermissions are the instance permissions a grant can carry, as
// subject:action, in the order the server documents them.
var GrantablePermissions = []string{"project:create", "identity:create", "organization:create"}

// PermissionRule is the one-action rule a subject:action permission names.
func PermissionRule(permission string) Rule {
	subject, action, _ := strings.Cut(permission, ":")
	return Rule{Subject: subject, Action: []string{action}}
}

// GetLicense reads the instance's licence.
func (c *Client) GetLicense(ctx context.Context) (License, error) {
	var l License
	err := c.do(ctx, http.MethodGet, "/api/v1/instance/license", nil, &l)
	return l, err
}

// SetLicense installs a licence key; the server checks it in at once.
func (c *Client) SetLicense(ctx context.Context, key string) (License, error) {
	var l License
	err := c.do(ctx, http.MethodPut, "/api/v1/instance/license", SetLicenseRequest{Key: key}, &l)
	return l, err
}

// CheckInLicense asks the server to reach the licence service now.
func (c *Client) CheckInLicense(ctx context.Context) (License, error) {
	var l License
	err := c.do(ctx, http.MethodPost, "/api/v1/instance/license:check-in", nil, &l)
	return l, err
}

// DeleteLicense removes the stored licence key.
func (c *Client) DeleteLicense(ctx context.Context) error {
	return c.do(ctx, http.MethodDelete, "/api/v1/instance/license", nil, nil)
}

// ListInstancePrivileges lists the part of every grant, optionally narrowed
// to one subject, that p selects; expired rows are included, marked.
func (c *Client) ListInstancePrivileges(ctx context.Context, subjectType PrincipalType, subjectID string, p Page) (List[InstancePrivilege], error) {
	return pages(p, func(q url.Values) ([]InstancePrivilege, PageInfo, error) {
		if subjectType != "" {
			q.Set("type", string(subjectType))
		}
		if subjectID != "" {
			q.Set("subjectId", subjectID)
		}
		var page struct {
			Privileges []InstancePrivilege `json:"privileges"`
			PageInfo
		}
		err := c.do(ctx, http.MethodGet, "/api/v1/instance/privileges?"+q.Encode(), nil, &page)
		return page.Privileges, page.PageInfo, err
	})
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
