package api

import (
	"context"
	"net/http"
	"net/url"
)

// ListGroups returns the part of the groups whose name or slug contains
// search that p selects.
func (c *Client) ListGroups(ctx context.Context, search string, p Page) (List[Group], error) {
	return pages(p, func(q url.Values) ([]Group, listPage, error) {
		if search != "" {
			q.Set("search", search)
		}
		var page struct {
			Groups []Group `json:"groups"`
			listPage
		}
		err := c.do(ctx, http.MethodGet, "/api/v1/groups?"+q.Encode(), nil, &page)
		return page.Groups, page.listPage, err
	})
}

// ListGroupRefs returns every group as a reference, for turning a slug into
// the id a request names without reading the whole group.
func (c *Client) ListGroupRefs(ctx context.Context) ([]GroupRef, error) {
	list, err := pages(Page{}, func(q url.Values) ([]GroupRef, listPage, error) {
		var page struct {
			Groups []GroupRef `json:"groups"`
			listPage
		}
		err := c.do(ctx, http.MethodGet, "/api/v1/groups?"+q.Encode(), nil, &page)
		return page.Groups, page.listPage, err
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
	return pages(p, func(q url.Values) ([]GroupMember, listPage, error) {
		if search != "" {
			q.Set("search", search)
		}
		var page struct {
			Members []GroupMember `json:"members"`
			listPage
		}
		err := c.do(ctx, http.MethodGet, "/api/v1/groups/"+url.PathEscape(id)+"/members?"+q.Encode(), nil, &page)
		return page.Members, page.listPage, err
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
