package api

import (
	"context"
	"net/http"
)

// CheckPermission asks the server whether a principal may act on a resource.
func (c *Client) CheckPermission(ctx context.Context, project string, req PermissionCheckRequest) (PermissionCheckResult, error) {
	var res PermissionCheckResult
	err := c.do(ctx, http.MethodPost, projectRoute(project, "/permissions:check"), req, &res)
	return res, err
}
