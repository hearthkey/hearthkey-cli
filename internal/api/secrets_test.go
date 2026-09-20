package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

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
		// A key literally "versions" would otherwise be indistinguishable
		// from the history of the folder's last level; the slash before it
		// is escaped when there is a level to merge with, and left plain at
		// the root, where no such collision exists (TestVersionsKeyEscapesTheSlash).
		{Path: "/x", Key: "versions"}: "/x%2Fversions",
		{Path: "/", Key: "versions"}:  "/versions",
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

// A secret whose key is exactly "versions" must stay reachable: get, set,
// rm and history each escape the slash before it so the request cannot be
// mistaken for the history of the folder's last level, at the root (where
// the plain form is already unambiguous) and inside a folder (P2 §2).
func TestVersionsKeyEscapesTheSlash(t *testing.T) {
	cases := []struct {
		name        string
		addr        Address
		plain, hist string
	}{
		{"root", Address{Path: "/", Key: "versions"},
			"/api/v1/projects/p/environments/e/secrets/versions",
			"/api/v1/projects/p/environments/e/secrets/versions/versions"},
		{"folder", Address{Path: "/a", Key: "versions"},
			"/api/v1/projects/p/environments/e/secrets/a%2Fversions",
			"/api/v1/projects/p/environments/e/secrets/a%2Fversions/versions"},
		{"nested folder", Address{Path: "/a/b", Key: "versions"},
			"/api/v1/projects/p/environments/e/secrets/a/b%2Fversions",
			"/api/v1/projects/p/environments/e/secrets/a/b%2Fversions/versions"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			mux := http.NewServeMux()
			mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
				got = append(got, r.URL.EscapedPath())
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodDelete {
					w.WriteHeader(http.StatusNoContent)
					return
				}
				_, _ = w.Write([]byte(`{}`))
			})
			srv := httptest.NewServer(mux)
			defer srv.Close()
			c := New(srv.URL, "tok")
			s := Scope{Project: "p", Environment: "e"}
			ctx := context.Background()
			if _, err := c.GetSecret(ctx, s, tc.addr, 0); err != nil {
				t.Fatalf("get: %v", err)
			}
			if _, _, err := c.PutSecret(ctx, s, tc.addr, PutSecretRequest{Value: "v"}); err != nil {
				t.Fatalf("set: %v", err)
			}
			if err := c.DeleteSecret(ctx, s, tc.addr); err != nil {
				t.Fatalf("rm: %v", err)
			}
			if _, err := c.SecretVersions(ctx, s, tc.addr); err != nil {
				t.Fatalf("history: %v", err)
			}
			want := []string{tc.plain, tc.plain, tc.plain, tc.hist}
			if !slices.Equal(got, want) {
				t.Fatalf("requests = %v, want %v", got, want)
			}
		})
	}
}
