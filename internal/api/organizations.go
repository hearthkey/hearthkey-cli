package api

import (
	"context"
	"net/http"
	"net/url"
)

// Error codes the organization commands know a next step for.
const (
	ErrOrganizationNotFound = "organization_not_found"
	ErrOrganizationNotEmpty = "organization_not_empty"
	ErrLicenseRequired      = "license_required"
	ErrPolicyExceedsInst    = "policy_exceeds_instance"
	ErrGuardrailAllows      = "guardrail_allows"
	ErrGuardrailNotFound    = "guardrail_not_found"
	ErrGuardrailSlugTaken   = "guardrail_slug_taken"
	// A transfer to where the principal already is.
	ErrNothingToChange = "nothing_to_change"
	// The organization's door: each is fixed by signing in again.
	ErrMFARequiredByOrganization  = "mfa_required_by_organization"
	ErrOrganizationSessionExpired = "organization_session_expired"
	ErrOrganizationTokenExpired   = "organization_token_expired"
)

// orgRoute builds a route under one organization, escaped the way
// projectRoute escapes a project.
func orgRoute(org, suffix string) string {
	return "/api/v1/organizations/" + url.PathEscape(org) + suffix
}

// ForOrganization returns a copy of the client whose users, identities and
// groups routes are the organization's own (/organizations/{org}/users…)
// rather than the instance's. Every other route is unchanged.
func (c *Client) ForOrganization(org string) *Client {
	scoped := *c
	scoped.organization = org
	return &scoped
}

// Organization is the organization ForOrganization scoped the client to,
// or "" for the instance.
func (c *Client) Organization() string { return c.organization }

// principalRoute builds a users, identities or groups route: the
// organization's when the client is scoped to one, the instance's
// otherwise. suffix starts with the area ("/users…").
func (c *Client) principalRoute(suffix string) string {
	if c.organization != "" {
		return orgRoute(c.organization, suffix)
	}
	return "/api/v1" + suffix
}

// ListOrganizations returns the part of the caller's organizations (with
// All, every one on the instance) that p selects, and the licence state the
// first page carried.
func (c *Client) ListOrganizations(ctx context.Context, f OrganizationFilter, p Page) (List[Organization], *LicenseBanner, error) {
	var banner *LicenseBanner
	list, err := pages(p, func(q url.Values) ([]Organization, PageInfo, error) {
		if f.All {
			q.Set("all", "true")
		}
		if f.Search != "" {
			q.Set("search", f.Search)
		}
		var page struct {
			Organizations []Organization `json:"organizations"`
			License       *LicenseBanner `json:"license"`
			PageInfo
		}
		err := c.do(ctx, http.MethodGet, "/api/v1/organizations?"+q.Encode(), nil, &page)
		if banner == nil {
			banner = page.License
		}
		return page.Organizations, page.PageInfo, err
	})
	return list, banner, err
}

// CreateOrganization creates an organization with its first admin.
func (c *Client) CreateOrganization(ctx context.Context, req CreateOrganizationRequest) (CreatedOrganization, error) {
	var res CreatedOrganization
	err := c.do(ctx, http.MethodPost, "/api/v1/organizations", req, &res)
	return res, err
}

// GetOrganization returns one organization, by id or slug.
func (c *Client) GetOrganization(ctx context.Context, org string) (Organization, error) {
	var o Organization
	err := c.do(ctx, http.MethodGet, orgRoute(org, ""), nil, &o)
	return o, err
}

// UpdateOrganization changes an organization's name, slug or description.
func (c *Client) UpdateOrganization(ctx context.Context, org string, req UpdateOrganizationRequest) (Organization, error) {
	var o Organization
	err := c.do(ctx, http.MethodPatch, orgRoute(org, ""), req, &o)
	return o, err
}

// DeleteOrganization soft-deletes an empty organization; confirm must
// equal its slug.
func (c *Client) DeleteOrganization(ctx context.Context, org, confirm string) error {
	return c.do(ctx, http.MethodDelete, orgRoute(org, "?confirm="+url.QueryEscape(confirm)), nil, nil)
}

// JoinOrganization makes the caller, an instance admin, an admin of org.
func (c *Client) JoinOrganization(ctx context.Context, org string) error {
	return c.do(ctx, http.MethodPost, orgRoute(org, ":join"), nil, nil)
}

// LeaveOrganization removes the caller's own organization membership.
func (c *Client) LeaveOrganization(ctx context.Context, org string) error {
	return c.do(ctx, http.MethodPost, orgRoute(org, ":leave"), nil, nil)
}

// RestoreOrganization undeletes an organization, optionally onto a new
// slug; without one the request has no body.
func (c *Client) RestoreOrganization(ctx context.Context, org, newSlug string) (Organization, error) {
	var in any
	if newSlug != "" {
		in = RestoreOrganizationRequest{Slug: newSlug}
	}
	var o Organization
	err := c.do(ctx, http.MethodPost, orgRoute(org, ":restore"), in, &o)
	return o, err
}

// PurgeOrganization destroys a deleted organization; confirm must equal its
// slug.
func (c *Client) PurgeOrganization(ctx context.Context, org, confirm string) error {
	return c.do(ctx, http.MethodPost, orgRoute(org, ":purge?confirm="+url.QueryEscape(confirm)), nil, nil)
}

// ListOrganizationProjects returns the part of an organization's projects
// whose name or slug contains search that p selects.
func (c *Client) ListOrganizationProjects(ctx context.Context, org, search string, p Page) (List[Project], error) {
	return pages(p, func(q url.Values) ([]Project, PageInfo, error) {
		if search != "" {
			q.Set("search", search)
		}
		var page struct {
			Projects []Project `json:"projects"`
			PageInfo
		}
		err := c.do(ctx, http.MethodGet, orgRoute(org, "/projects?"+q.Encode()), nil, &page)
		return page.Projects, page.PageInfo, err
	})
}

// GetPolicy reads an organization's policy.
func (c *Client) GetPolicy(ctx context.Context, org string) (OrganizationPolicy, error) {
	var p OrganizationPolicy
	err := c.do(ctx, http.MethodGet, orgRoute(org, "/policy"), nil, &p)
	return p, err
}

// UpdatePolicy changes one or more of an organization's policy settings.
func (c *Client) UpdatePolicy(ctx context.Context, org string, req UpdatePolicyRequest) (OrganizationPolicy, error) {
	var p OrganizationPolicy
	err := c.do(ctx, http.MethodPatch, orgRoute(org, "/policy"), req, &p)
	return p, err
}

// ListGuardrails returns the part of an organization's guardrails whose
// name or slug contains search, in slug order, that p selects.
func (c *Client) ListGuardrails(ctx context.Context, org, search string, p Page) (List[Guardrail], error) {
	return pages(p, func(q url.Values) ([]Guardrail, PageInfo, error) {
		if search != "" {
			q.Set("search", search)
		}
		var page struct {
			Guardrails []Guardrail `json:"guardrails"`
			PageInfo
		}
		err := c.do(ctx, http.MethodGet, orgRoute(org, "/guardrails?"+q.Encode()), nil, &page)
		return page.Guardrails, page.PageInfo, err
	})
}

// CreateGuardrail adds a guardrail to an organization.
func (c *Client) CreateGuardrail(ctx context.Context, org string, req GuardrailRequest) (Guardrail, error) {
	var g Guardrail
	err := c.do(ctx, http.MethodPost, orgRoute(org, "/guardrails"), req, &g)
	return g, err
}

// UpdateGuardrail changes one guardrail, named by its slug; what req leaves
// empty is kept.
func (c *Client) UpdateGuardrail(ctx context.Context, org, slug string, req GuardrailRequest) (Guardrail, error) {
	var g Guardrail
	err := c.do(ctx, http.MethodPatch, orgRoute(org, "/guardrails/"+url.PathEscape(slug)), req, &g)
	return g, err
}

// DeleteGuardrail removes one guardrail by its slug.
func (c *Client) DeleteGuardrail(ctx context.Context, org, slug string) error {
	return c.do(ctx, http.MethodDelete, orgRoute(org, "/guardrails/"+url.PathEscape(slug)), nil, nil)
}

// TransferUser moves a user into the organization orgID names, or out to
// the instance when it is nil, and returns the user afterwards.
func (c *Client) TransferUser(ctx context.Context, id string, orgID *string) (AdminUser, error) {
	var u AdminUser
	err := c.do(ctx, http.MethodPost, "/api/v1/users/"+url.PathEscape(id)+":transfer", TransferRequest{OrganizationID: orgID}, &u)
	return u, err
}

// TransferIdentity moves an identity the way TransferUser moves a user.
func (c *Client) TransferIdentity(ctx context.Context, id string, orgID *string) (Identity, error) {
	var i Identity
	err := c.do(ctx, http.MethodPost, "/api/v1/identities/"+url.PathEscape(id)+":transfer", TransferRequest{OrganizationID: orgID}, &i)
	return i, err
}

// TransferGroup moves a group the way TransferUser moves a user.
func (c *Client) TransferGroup(ctx context.Context, id string, orgID *string) (Group, error) {
	var g Group
	err := c.do(ctx, http.MethodPost, "/api/v1/groups/"+url.PathEscape(id)+":transfer", TransferRequest{OrganizationID: orgID}, &g)
	return g, err
}
