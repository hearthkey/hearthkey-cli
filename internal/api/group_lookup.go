package api

import (
	"context"
	"net/http"
)

// GroupSummary is enough of a group to resolve a slug the user typed to the
// id a request needs, for areas that grant something to a group without
// owning the groups area themselves.
type GroupSummary struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	MemberCount int    `json:"memberCount"`
}

// ListGroupSummaries lists every group, following the cursor until the
// server has no more pages.
func (c *Client) ListGroupSummaries(ctx context.Context) ([]GroupSummary, error) {
	return pages(func(cursor string) ([]GroupSummary, string, error) {
		var page struct {
			Groups     []GroupSummary `json:"groups"`
			NextCursor string         `json:"nextCursor"`
		}
		err := c.do(ctx, http.MethodGet, "/api/v1/groups?"+listQuery(cursor).Encode(), nil, &page)
		return page.Groups, page.NextCursor, err
	})
}
