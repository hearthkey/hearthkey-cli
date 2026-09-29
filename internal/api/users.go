package api

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

// InviteUser creates a user and returns the invite link.
func (c *Client) InviteUser(ctx context.Context, req InviteUserRequest) (InviteResult, error) {
	if req.Groups == nil {
		req.Groups = []string{}
	}
	if req.Projects == nil {
		req.Projects = []ProjectGrantRequest{}
	}
	var res InviteResult
	err := c.do(ctx, http.MethodPost, "/api/v1/users", req, &res)
	return res, err
}

// ResendInvite issues a new invite link for a still-invited user.
func (c *Client) ResendInvite(ctx context.Context, id string, sendMail bool) (LinkResult, error) {
	var res LinkResult
	err := c.do(ctx, http.MethodPost, "/api/v1/users/"+url.PathEscape(id)+":resend-invite", SendMailRequest{SendMail: sendMail}, &res)
	return res, err
}

// ResetPassword issues a password reset link for a user.
func (c *Client) ResetPassword(ctx context.Context, id string, sendMail bool) (LinkResult, error) {
	var res LinkResult
	err := c.do(ctx, http.MethodPost, "/api/v1/users/"+url.PathEscape(id)+":reset-password", SendMailRequest{SendMail: sendMail}, &res)
	return res, err
}

// UpdateUser changes one or more fields of a user.
func (c *Client) UpdateUser(ctx context.Context, id string, req UpdateUserRequest) (AdminUser, error) {
	var res AdminUser
	err := c.do(ctx, http.MethodPatch, "/api/v1/users/"+url.PathEscape(id), req, &res)
	return res, err
}

// DeleteUser anonymises a user; confirmEmail must equal their email.
func (c *Client) DeleteUser(ctx context.Context, id, confirmEmail string) error {
	return c.do(ctx, http.MethodDelete, "/api/v1/users/"+url.PathEscape(id)+"?confirm="+url.QueryEscape(confirmEmail), nil, nil)
}

// ListUsers returns the part of the users that f and p select.
func (c *Client) ListUsers(ctx context.Context, f UserFilter, p Page) (List[AdminUser], error) {
	return pages(p, func(q url.Values) ([]AdminUser, PageInfo, error) {
		if f.Status != "" {
			q.Set("status", string(f.Status))
		}
		if f.Role != "" {
			q.Set("role", string(f.Role))
		}
		if f.Search != "" {
			q.Set("search", f.Search)
		}
		var page struct {
			Users []AdminUser `json:"users"`
			PageInfo
		}
		err := c.do(ctx, http.MethodGet, "/api/v1/users?"+q.Encode(), nil, &page)
		return page.Users, page.PageInfo, err
	})
}

// SearchUsersByEmail asks the admin user list about one email and returns
// the exact match, for a command that only needs the id behind an address.
// It is one request, unpaged: the server answers a full address with the
// account that has it.
func (c *Client) SearchUsersByEmail(ctx context.Context, email string) (AdminUser, bool, error) {
	var res struct {
		Users []AdminUser `json:"users"`
	}
	q := url.Values{"search": {email}}
	if err := c.do(ctx, http.MethodGet, "/api/v1/users?"+q.Encode(), nil, &res); err != nil {
		return AdminUser{}, false, err
	}
	for _, u := range res.Users {
		if strings.EqualFold(u.Email, email) {
			return u, true, nil
		}
	}
	return AdminUser{}, false, nil
}

// SearchDirectory finds users by name or email, at most ten, through the
// directory route: what a project admin who administers no user can ask.
func (c *Client) SearchDirectory(ctx context.Context, query string) ([]PersonRef, error) {
	var res struct {
		Users []PersonRef `json:"users"`
	}
	q := url.Values{"query": {query}}
	err := c.do(ctx, http.MethodGet, "/api/v1/directory/users?"+q.Encode(), nil, &res)
	return res.Users, err
}

// GetUser fetches one user by id.
func (c *Client) GetUser(ctx context.Context, id string) (AdminUser, error) {
	var u AdminUser
	err := c.do(ctx, http.MethodGet, "/api/v1/users/"+url.PathEscape(id), nil, &u)
	return u, err
}

// ResetMFA clears a user's authenticator, passkeys and recovery codes and
// signs them out everywhere.
func (c *Client) ResetMFA(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodPost, "/api/v1/users/"+url.PathEscape(id)+":reset-mfa", nil, nil)
}

// RemoveUserPhoto deletes another user's profile photo.
func (c *Client) RemoveUserPhoto(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/api/v1/users/"+url.PathEscape(id)+"/photo", nil, nil)
}
