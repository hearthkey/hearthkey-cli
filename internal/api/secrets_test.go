package api

import "testing"

func TestAddressString(t *testing.T) {
	cases := map[Address]string{
		{Path: "/jellyfin", Key: "DB_PASSWORD"}: "/jellyfin/DB_PASSWORD",
		{Path: "/jellyfin/db", Key: "PASSWORD"}: "/jellyfin/db/PASSWORD",
		{Path: "/", Key: "TZ"}:                  "/TZ",
		{Path: "", Key: "TZ"}:                   "/TZ",
	}
	for addr, want := range cases {
		if got := addr.String(); got != want {
			t.Errorf("%+v.String() = %q, want %q", addr, got, want)
		}
	}
}

// Each level of the address is one escaped path segment, so a folder or key
// carrying a slash, a space or a percent stays inside its own segment and
// cannot reach another resource.
func TestAddressURLPath(t *testing.T) {
	cases := map[Address]string{
		{Path: "/jellyfin/db", Key: "PASSWORD"}: "/jellyfin/db/PASSWORD",
		{Path: "/", Key: "TZ"}:                  "/TZ",
		{Path: "/a b", Key: "K/L"}:              "/a%20b/K%2FL",
		{Path: "/x", Key: "100%"}:               "/x/100%25",
		{Path: "/x", Key: "versions"}:           "/x/versions",
	}
	for addr, want := range cases {
		if got := addr.urlPath(); got != want {
			t.Errorf("%+v.urlPath() = %q, want %q", addr, got, want)
		}
	}
}

func TestScopePath(t *testing.T) {
	s := Scope{Project: "home/lab", Environment: "pr od"}
	want := "/api/v1/projects/home%2Flab/environments/pr%20od/secrets"
	if got := s.path("/secrets"); got != want {
		t.Errorf("path = %q, want %q", got, want)
	}
}
