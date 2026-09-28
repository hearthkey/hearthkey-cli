package api

import (
	"context"
	"net/http"
	"net/url"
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

// GroupProject is one project a group reaches, with the roles it holds
// there; RoleAssignment is the members area's.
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

// IdentityRef names a machine identity in a member list.
type IdentityRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// GroupRef is enough of a group to carry it in a membership or an instance
// privilege, and to resolve a slug someone typed to the id a request needs,
// for the areas that address a group without owning the groups area.
type GroupRef struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	MemberCount int    `json:"memberCount"`
}

// GroupMember is one row of a group's membership: exactly one of User and
// Identity is set.
type GroupMember struct {
	ID        string       `json:"id"`
	User      *PersonRef   `json:"user"`
	Identity  *IdentityRef `json:"identity"`
	CreatedAt time.Time    `json:"createdAt"`
}

// ListGroups returns the part of the groups whose name or slug contains
// search that p selects.
func (c *Client) ListGroups(ctx context.Context, search string, p Page) (List[Group], error) {
	return pages(p, func(q url.Values) ([]Group, string, *int, error) {
		if search != "" {
			q.Set("search", search)
		}
		var page struct {
			Groups []Group `json:"groups"`
			listPage
		}
		err := c.do(ctx, http.MethodGet, "/api/v1/groups?"+q.Encode(), nil, &page)
		return page.Groups, page.NextCursor, page.TotalCount, err
	})
}

// ListGroupRefs returns every group as a reference, for turning a slug into
// the id a request names without reading the whole group.
func (c *Client) ListGroupRefs(ctx context.Context) ([]GroupRef, error) {
	list, err := pages(Page{}, func(q url.Values) ([]GroupRef, string, *int, error) {
		var page struct {
			Groups []GroupRef `json:"groups"`
			listPage
		}
		err := c.do(ctx, http.MethodGet, "/api/v1/groups?"+q.Encode(), nil, &page)
		return page.Groups, page.NextCursor, page.TotalCount, err
	})
	return list.Items, err
}

// GetGroup returns one group with the projects it reaches.
func (c *Client) GetGroup(ctx context.Context, id string) (GroupDetail, error) {
	var g GroupDetail
	err := c.do(ctx, http.MethodGet, "/api/v1/groups/"+url.PathEscape(id), nil, &g)
	return g, err
}

// ListGroupMembers returns the part of a group's members whose name (or a
// user's email) contains search that p selects.
func (c *Client) ListGroupMembers(ctx context.Context, id, search string, p Page) (List[GroupMember], error) {
	return pages(p, func(q url.Values) ([]GroupMember, string, *int, error) {
		if search != "" {
			q.Set("search", search)
		}
		var page struct {
			Members []GroupMember `json:"members"`
			listPage
		}
		err := c.do(ctx, http.MethodGet, "/api/v1/groups/"+url.PathEscape(id)+"/members?"+q.Encode(), nil, &page)
		return page.Members, page.NextCursor, page.TotalCount, err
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
