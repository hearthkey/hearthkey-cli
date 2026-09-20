package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Group is an instance-level group of users and identities. InstanceRole,
// when set, is held by everyone in the group; CanCreateProjects is the
// resolved answer, as on a user.
type Group struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Slug              string    `json:"slug"`
	Description       string    `json:"description"`
	InstanceRole      *string   `json:"instanceRole"`
	CanCreateProjects bool      `json:"canCreateProjects"`
	Source            string    `json:"source"`
	MemberCount       int       `json:"memberCount"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

// RoleAssignment is one role a membership holds, temporary or not, as D09
// and P2 §5 define it.
type RoleAssignment struct {
	ID                       string     `json:"id"`
	Role                     string     `json:"role"`
	CustomRoleID             *string    `json:"customRoleId"`
	CustomRoleSlug           *string    `json:"customRoleSlug"`
	IsTemporary              bool       `json:"isTemporary"`
	TemporaryMode            string     `json:"temporaryMode,omitempty"`
	TemporaryRange           string     `json:"temporaryRange,omitempty"`
	TemporaryAccessStartTime *time.Time `json:"temporaryAccessStartTime,omitempty"`
	TemporaryAccessEndTime   *time.Time `json:"temporaryAccessEndTime,omitempty"`
	Expired                  bool       `json:"expired"`
}

// GroupProject is one project a group reaches, with the roles it holds there.
type GroupProject struct {
	ID    string           `json:"id"`
	Slug  string           `json:"slug"`
	Name  string           `json:"name"`
	Roles []RoleAssignment `json:"roles"`
}

// GroupDetail is a group together with the projects it reaches, as
// GET /groups/{id} returns.
type GroupDetail struct {
	Group
	Projects []GroupProject `json:"projects"`
}

// PersonRef is how a user appears to non-admins: member lists, history, the
// directory.
type PersonRef struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	PhotoURL *string `json:"photoUrl"`
	Status   string  `json:"status"`
}

// IdentityRef names a machine identity in a member list.
type IdentityRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// GroupMember is one row of a group's membership: exactly one of User and
// Identity is set.
type GroupMember struct {
	ID        string       `json:"id"`
	User      *PersonRef   `json:"user"`
	Identity  *IdentityRef `json:"identity"`
	CreatedAt time.Time    `json:"createdAt"`
}

// ListGroups returns every group, following the cursor until the server has
// no more pages.
func (c *Client) ListGroups(ctx context.Context) ([]Group, error) {
	return pages(func(cursor string) ([]Group, string, error) {
		var page struct {
			Groups     []Group `json:"groups"`
			NextCursor string  `json:"nextCursor"`
		}
		err := c.do(ctx, http.MethodGet, "/api/v1/groups?"+listQuery(cursor).Encode(), nil, &page)
		return page.Groups, page.NextCursor, err
	})
}

// GetGroup returns one group with the projects it reaches.
func (c *Client) GetGroup(ctx context.Context, id string) (GroupDetail, error) {
	var g GroupDetail
	err := c.do(ctx, http.MethodGet, "/api/v1/groups/"+url.PathEscape(id), nil, &g)
	return g, err
}

// ListGroupMembers returns a group's members, following the cursor until the
// server has no more pages.
func (c *Client) ListGroupMembers(ctx context.Context, id string) ([]GroupMember, error) {
	return pages(func(cursor string) ([]GroupMember, string, error) {
		var page struct {
			Members    []GroupMember `json:"members"`
			NextCursor string        `json:"nextCursor"`
		}
		err := c.do(ctx, http.MethodGet, "/api/v1/groups/"+url.PathEscape(id)+"/members?"+listQuery(cursor).Encode(), nil, &page)
		return page.Members, page.NextCursor, err
	})
}

// CreateGroup creates a group. slug, description and instanceRole are sent
// only when non-empty, so a slug is derived from the name and a group starts
// with no instance role by default.
func (c *Client) CreateGroup(ctx context.Context, name, slug, description, instanceRole string) (Group, error) {
	body := map[string]any{"name": name}
	if slug != "" {
		body["slug"] = slug
	}
	if description != "" {
		body["description"] = description
	}
	if instanceRole != "" {
		body["instanceRole"] = instanceRole
	}
	var g Group
	err := c.do(ctx, http.MethodPost, "/api/v1/groups", body, &g)
	return g, err
}

// UpdateGroup patches a group; a nil argument leaves that field alone.
// instanceRole follows the same rule as name and slug except that a pointer
// to "" clears it (sends JSON null), since "" is never a valid instance role.
func (c *Client) UpdateGroup(ctx context.Context, id string, name, slug, description, instanceRole *string) (Group, error) {
	body := map[string]any{}
	if name != nil {
		body["name"] = *name
	}
	if slug != nil {
		body["slug"] = *slug
	}
	if description != nil {
		body["description"] = *description
	}
	if instanceRole != nil {
		if *instanceRole == "" {
			body["instanceRole"] = nil
		} else {
			body["instanceRole"] = *instanceRole
		}
	}
	var g Group
	err := c.do(ctx, http.MethodPatch, "/api/v1/groups/"+url.PathEscape(id), body, &g)
	return g, err
}

// DeleteGroup deletes a group.
func (c *Client) DeleteGroup(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/api/v1/groups/"+url.PathEscape(id), nil, nil)
}

// AddGroupMember adds a user or identity to a group.
func (c *Client) AddGroupMember(ctx context.Context, id string, subject Principal) (GroupMember, error) {
	var m GroupMember
	err := c.do(ctx, http.MethodPost, "/api/v1/groups/"+url.PathEscape(id)+"/members", map[string]any{"subject": subject}, &m)
	return m, err
}

// RemoveGroupMember removes one member row from a group.
func (c *Client) RemoveGroupMember(ctx context.Context, groupID, memberID string) error {
	return c.do(ctx, http.MethodDelete, "/api/v1/groups/"+url.PathEscape(groupID)+"/members/"+url.PathEscape(memberID), nil, nil)
}

// userSearchResult is the minimal shape "hk groups add/remove" needs from the
// admin user search; the full User shape belongs to the users area (TC-03),
// not to groups.
type userSearchResult struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

// FindUserByEmail resolves an email to a user id through the admin user
// search, so a group's --user flag can take an email before the users
// commands exist to look one up any other way.
func (c *Client) FindUserByEmail(ctx context.Context, email string) (string, error) {
	var res struct {
		Users []userSearchResult `json:"users"`
	}
	q := url.Values{"search": {email}}
	if err := c.do(ctx, http.MethodGet, "/api/v1/users?"+q.Encode(), nil, &res); err != nil {
		return "", err
	}
	for _, u := range res.Users {
		if strings.EqualFold(u.Email, email) {
			return u.ID, nil
		}
	}
	return "", fmt.Errorf("no user with email %q", email)
}
