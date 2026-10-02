package api

import (
	"context"
	"net/http"
)

// CheckPermission asks the server whether a principal may act on a
// resource in a project, or on the organization itself; an organization
// check names no environment, path or key.
func (c *Client) CheckPermission(ctx context.Context, in Container, req PermissionCheckRequest) (PermissionCheckResult, error) {
	var res PermissionCheckResult
	err := c.do(ctx, http.MethodPost, in.route("/permissions:check"), req, &res)
	return res, err
}
