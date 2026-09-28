package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-cli/internal/api"
)

// envelopeRows checks that out is a list command's JSON envelope, the rows
// under plural beside nextCursor and totalCount and nothing else, and
// returns it with only the rows left, for a test that goes on to read them.
func envelopeRows(t *testing.T, out, plural string) []byte {
	t.Helper()
	var env map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("not a JSON object: %v\n%s", err, out)
	}
	for _, key := range []string{plural, "nextCursor", "totalCount"} {
		if _, ok := env[key]; !ok {
			t.Fatalf("envelope has no %q:\n%s", key, out)
		}
	}
	if len(env) != 3 {
		t.Fatalf("envelope has more than %s, nextCursor and totalCount:\n%s", plural, out)
	}
	rows, _ := json.Marshal(map[string]json.RawMessage{plural: env[plural]})
	return rows
}

// pagedServer serves every list route a list command reads, three rows
// each, paged the way the contract says: at most limit rows and never more
// than two (so a --limit of three spans two server pages), a cursor that is
// the index of the next row, and totalCount. It records every request.
type pagedServer struct {
	*httptest.Server
	requests []*url.URL
}

// pagedRows are the three rows of each list, keyed by its plural.
func pagedRows(plural string) []map[string]any {
	rows := make([]map[string]any, 3)
	for i := range rows {
		n := strconv.Itoa(i + 1)
		row := map[string]any{"id": plural + n, "name": plural + "-" + n, "slug": plural + "-" + n, "createdAt": "2026-09-01T12:00:00.000Z"}
		switch plural {
		case "members":
			row["identity"] = map[string]any{"id": "i" + n, "name": "member-" + n}
		case "memberships":
			row["subject"] = map[string]any{"type": "identity", "id": "i" + n}
			row["identity"] = map[string]any{"id": "i" + n, "name": "member-" + n}
		case "secrets":
			row["key"], row["path"] = "KEY_"+n, "/"
		case "folders":
			row["path"] = "/folders-" + n
		case "roles":
			row["permissions"] = json.RawMessage(`[]`)
		case "privileges":
			row["subject"] = map[string]any{"type": "user", "id": "u" + n}
			row["permissions"] = []any{}
		}
		rows[i] = row
	}
	return rows
}

func newPagedServer(t *testing.T) *pagedServer {
	t.Helper()
	s := &pagedServer{}
	writeJSON := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	list := func(plural string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			s.requests = append(s.requests, r.URL)
			all := pagedRows(plural)
			start, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Query().Get("cursor"), "c"))
			limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
			if err != nil || limit < 1 {
				w.WriteHeader(http.StatusBadRequest)
				writeJSON(w, map[string]any{"error": map[string]string{"code": "limit_invalid", "message": "limit"}})
				return
			}
			end := min(start+min(limit, 2), len(all))
			var next any
			if end < len(all) {
				next = "c" + strconv.Itoa(end)
			}
			writeJSON(w, map[string]any{plural: all[start:end], "nextCursor": next, "totalCount": len(all)})
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/projects", list("projects"))
	mux.HandleFunc("GET /api/v1/users", list("users"))
	mux.HandleFunc("GET /api/v1/identities", list("identities"))
	mux.HandleFunc("GET /api/v1/groups", list("groups"))
	mux.HandleFunc("GET /api/v1/groups/{id}", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"id": r.PathValue("id"), "name": "Group", "slug": strings.Replace(r.PathValue("id"), "groups", "groups-", 1), "projects": []any{}})
	})
	mux.HandleFunc("GET /api/v1/groups/{id}/members", list("members"))
	mux.HandleFunc("GET /api/v1/instance/privileges", list("privileges"))
	mux.HandleFunc("GET /api/v1/projects/{project}/roles", list("roles"))
	mux.HandleFunc("GET /api/v1/projects/{project}/memberships", list("memberships"))
	mux.HandleFunc("GET /api/v1/projects/{project}/folders", list("folders"))
	mux.HandleFunc("GET /api/v1/projects/{project}/environments/{env}/secrets", list("secrets"))
	mux.HandleFunc("POST /api/v1/projects/{project}/environments/{env}/secrets:export", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"secrets": []map[string]any{{"key": "KEY_1", "path": "/", "value": "one"}}, "nextCursor": nil})
	})
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

// last is the query of the last request the server saw.
func (s *pagedServer) last(t *testing.T) url.Values {
	t.Helper()
	if len(s.requests) == 0 {
		t.Fatal("no request reached the server")
	}
	return s.requests[len(s.requests)-1].Query()
}

// limits is the limit every request asked for, in order.
func (s *pagedServer) limits() []string {
	out := make([]string, len(s.requests))
	for i, u := range s.requests {
		out[i] = u.Query().Get("limit")
	}
	return out
}

// runSplit is run with standard output and standard error kept apart.
func runSplit(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := New()
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetIn(strings.NewReader(""))
	root.SetArgs(append([]string{"--no-color"}, args...))
	err = root.Execute()
	return out.String(), errOut.String(), err
}

// --limit stops after N rows across server pages, asking for no more than
// it still needs; the table alone goes to standard output and the way on
// goes to standard error.
func TestListLimitSpansPages(t *testing.T) {
	isolate(t)
	srv := newPagedServer(t)
	loginAs(t, srv.URL, "tok-1")

	stdout, stderr, err := runSplit(t, "projects", "list", "--limit", "3")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(srv.limits(), ","); got != "3,1" {
		t.Fatalf("limits asked for: %s, want 3,1", got)
	}
	if !strings.Contains(stdout, "projects-2") || strings.Contains(stdout, "Showing") || strings.Contains(stdout, "--cursor") {
		t.Fatalf("stdout is not just the table:\n%s", stdout)
	}
	if stderr != "" {
		t.Fatalf("a list with no rows left printed a hint:\n%s", stderr)
	}

	srv.requests = nil
	stdout, stderr, err = runSplit(t, "projects", "--limit", "2", "--search", "a b")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout, "projects-2") || strings.Contains(stdout, "projects-3") || strings.Contains(stdout, "Showing") {
		t.Fatalf("stdout:\n%s", stdout)
	}
	wantHint := "Showing 2 of 3 projects, 1 left. Next page:\n  hk projects --limit 2 --no-color --search 'a b' --cursor c2\n"
	if stderr != wantHint {
		t.Fatalf("stderr:\n%q\nwant\n%q", stderr, wantHint)
	}
	if q := srv.last(t); q.Get("search") != "a b" || q.Get("limit") != "2" {
		t.Fatalf("query: %v", q)
	}
}

// --cursor starts where an earlier run stopped, and a page that starts part
// way through cannot say how many rows are left, only that some are.
func TestListCursorStarts(t *testing.T) {
	isolate(t)
	srv := newPagedServer(t)
	loginAs(t, srv.URL, "tok-1")

	stdout, stderr, err := runSplit(t, "projects", "list", "--cursor", "c1")
	if err != nil {
		t.Fatal(err)
	}
	if q := srv.requests[0].Query(); q.Get("cursor") != "c1" || q.Get("limit") != "1000" {
		t.Fatalf("first request: %v", q)
	}
	if strings.Contains(stdout, "projects-1 ") || !strings.Contains(stdout, "projects-3") || stderr != "" {
		t.Fatalf("from c1:\n%s\nstderr: %q", stdout, stderr)
	}

	_, stderr, err = runSplit(t, "projects", "list", "--all", "--cursor", "c0", "--limit", "1")
	if err != nil {
		t.Fatal(err)
	}
	if q := srv.last(t); q.Get("all") != "true" || q.Get("cursor") != "c0" {
		t.Fatalf("--all query: %v", q)
	}
	want := "Showing 1 more of 3 projects, and more are left. Next page:\n  hk projects list --all --limit 1 --no-color --cursor c1\n"
	if stderr != want {
		t.Fatalf("stderr:\n%q\nwant\n%q", stderr, want)
	}
}

// Every list command takes --limit and --cursor, prints the envelope for
// -o json whether or not it was limited, and sends --search (and members'
// --role) to the server.
func TestListCommandsPage(t *testing.T) {
	isolate(t)
	srv := newPagedServer(t)
	loginAs(t, srv.URL, "tok-1")

	cases := []struct {
		args   []string
		plural string
		search bool
	}{
		{[]string{"projects"}, "projects", true},
		{[]string{"projects", "list", "--all"}, "projects", true},
		{[]string{"users", "list", "--status", "active"}, "users", true},
		{[]string{"identities"}, "identities", true},
		{[]string{"identities", "list"}, "identities", true},
		{[]string{"groups"}, "groups", true},
		{[]string{"groups", "list"}, "groups", true},
		{[]string{"roles", "-p", "proj"}, "roles", true},
		{[]string{"roles", "list", "-p", "proj"}, "roles", true},
		{[]string{"members", "-p", "proj", "--type", "identity"}, "memberships", true},
		{[]string{"members", "list", "-p", "proj", "--role", "developer"}, "memberships", true},
		{[]string{"folders", "-p", "proj"}, "folders", true},
		{[]string{"folders", "list", "--tree", "-p", "proj"}, "folders", true},
		{[]string{"secrets", "-p", "proj", "-e", "dev"}, "secrets", true},
		{[]string{"secrets", "list", "--hide-values", "-p", "proj", "-e", "dev"}, "secrets", true},
		{[]string{"instance", "privileges"}, "privileges", false},
	}
	for _, c := range cases {
		name := strings.Join(c.args, " ")
		args := append([]string{}, c.args...)
		if c.search {
			args = append(args, "--search", "needle")
		}

		// Everything, as JSON: the envelope, with no cursor and the total.
		srv.requests = nil
		out, _, err := runSplit(t, append(args, "-o", "json")...)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var env map[string]any
		if err := json.Unmarshal(envelopeRows(t, out, c.plural), &env); err != nil {
			t.Fatal(err)
		}
		var full struct {
			NextCursor *string `json:"nextCursor"`
			TotalCount int     `json:"totalCount"`
		}
		_ = json.Unmarshal([]byte(out), &full)
		if rows, _ := env[c.plural].([]any); len(rows) != 3 || full.NextCursor != nil || full.TotalCount != 3 {
			t.Fatalf("%s -o json:\n%s", name, out)
		}
		q := srv.last(t)
		if c.search && q.Get("search") != "needle" {
			t.Fatalf("%s: search did not reach the server: %v", name, q)
		}
		if strings.Contains(name, "--role developer") && q.Get("role") != "member" {
			t.Fatalf("%s: role did not reach the server as member: %v", name, q)
		}
		if strings.Contains(name, "--type identity") && q.Get("type") != "identity" {
			t.Fatalf("%s: type did not reach the server: %v", name, q)
		}

		// One row, as JSON: the cursor the rest start at.
		out, _, err = runSplit(t, append(args, "--limit", "1", "-o", "json")...)
		if err != nil {
			t.Fatalf("%s --limit 1: %v", name, err)
		}
		_ = json.Unmarshal([]byte(out), &full)
		if full.NextCursor == nil || *full.NextCursor != "c1" || full.TotalCount != 3 {
			t.Fatalf("%s --limit 1 -o json:\n%s", name, out)
		}

		// One row, as text: the hint names this command again.
		stdout, stderr, err := runSplit(t, append(args, "--limit", "1")...)
		if err != nil {
			t.Fatalf("%s --limit 1: %v", name, err)
		}
		if !strings.HasPrefix(stderr, "Showing 1 of 3 "+c.plural+", 2 left. Next page:\n  hk "+strings.Join(c.args[:1], " ")) ||
			!strings.HasSuffix(stderr, "--cursor c1\n") || strings.Contains(stdout, "--cursor") {
			t.Fatalf("%s --limit 1:\nstdout:\n%s\nstderr:\n%s", name, stdout, stderr)
		}
	}
}

// groups show pages its members, and its JSON is the group with the
// members' envelope fields beside its own.
func TestGroupsShowPagesMembers(t *testing.T) {
	isolate(t)
	srv := newPagedServer(t)
	loginAs(t, srv.URL, "tok-1")

	stdout, stderr, err := runSplit(t, "groups", "show", "groups-1", "--search", "mem", "--limit", "2")
	if err != nil {
		t.Fatal(err)
	}
	if q := srv.last(t); q.Get("search") != "mem" || q.Get("limit") != "2" || !strings.HasSuffix(srv.requests[len(srv.requests)-1].Path, "/members") {
		t.Fatalf("members query: %v", srv.requests[len(srv.requests)-1])
	}
	if !strings.Contains(stdout, "member-2") || strings.Contains(stdout, "member-3") {
		t.Fatalf("stdout:\n%s", stdout)
	}
	if want := "Showing 2 of 3 members, 1 left. Next page:\n  hk groups show groups-1 --limit 2 --no-color --search mem --cursor c2\n"; stderr != want {
		t.Fatalf("stderr:\n%q\nwant\n%q", stderr, want)
	}

	out, _, err := runSplit(t, "groups", "show", "groups-1", "--limit", "2", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	var shown struct {
		Slug       string           `json:"slug"`
		Members    []map[string]any `json:"members"`
		NextCursor *string          `json:"nextCursor"`
		TotalCount *int             `json:"totalCount"`
	}
	if err := json.Unmarshal([]byte(out), &shown); err != nil || shown.Slug != "groups-1" || len(shown.Members) != 2 ||
		shown.NextCursor == nil || *shown.NextCursor != "c2" || shown.TotalCount == nil || *shown.TotalCount != 3 {
		t.Fatalf("groups show -o json: %v\n%s", err, out)
	}
}

// --limit is checked before anything goes over the wire.
func TestListLimitValidation(t *testing.T) {
	isolate(t)
	srv := newPagedServer(t)
	loginAs(t, srv.URL, "tok-1")

	for _, bad := range []string{"0", "-1", "abc", "1.5", ""} {
		_, err := run(t, "", "projects", "list", "--limit="+bad)
		if err == nil || !strings.Contains(err.Error(), "the --limit flag takes a positive whole number") {
			t.Fatalf("--limit %q: %v", bad, err)
		}
	}
	for _, args := range [][]string{
		{"users", "--limit", "0"},
		{"members", "-p", "proj", "--limit", "x"},
		{"secrets", "-p", "proj", "-e", "dev", "--limit", "0"},
		{"instance", "privileges", "--limit", "0"},
	} {
		if _, err := run(t, "", args...); err == nil || !strings.Contains(err.Error(), "the --limit flag takes a positive whole number") {
			t.Fatalf("%v: %v", args, err)
		}
	}
	if len(srv.requests) != 0 {
		t.Fatalf("a bad --limit reached the server: %v", srv.requests)
	}

	// A page is one folder's listing, so it takes one --path.
	_, err := run(t, "", "secrets", "-p", "proj", "-e", "dev", "--path", "/a", "--path", "/b", "--limit", "1")
	if err == nil || !strings.Contains(err.Error(), "single --path") {
		t.Fatalf("two paths with --limit: %v", err)
	}
}

// The next-page command keeps every flag it was given, repeated ones
// repeated and odd values quoted, and replaces only --cursor.
func TestNextPageCommandKeepsFlags(t *testing.T) {
	isolate(t)
	srv := newPagedServer(t)
	loginAs(t, srv.URL, "tok-1")

	_, stderr, err := runSplit(t, "secrets", "list", "-p", "proj", "-e", "dev", "--path", "/", "-r", "--hide-values",
		"--search", "it's", "--limit", "1", "--cursor", "c0")
	if err != nil {
		t.Fatal(err)
	}
	want := `  hk secrets list --env dev --hide-values --limit 1 --no-color --path / --project proj --recursive --search 'it'\''s' --cursor c1`
	if !strings.Contains(stderr, want+"\n") {
		t.Fatalf("stderr:\n%s\nwant\n%s", stderr, want)
	}
}

// A tree drawn from part of a listing still shows every folder that
// arrived: one whose parent did not hangs from the root under its path.
func TestFolderTreeOfAPage(t *testing.T) {
	got := renderFolderTree("/", []api.Folder{
		{Name: "b", Path: "/a/b", SecretCount: 1},
		{Name: "c", Path: "/a/b/c", SecretCount: 2},
		{Name: "d", Path: "/d"},
	})
	want := "/\n├── a/b  1 secret\n│   └── c  2 secrets\n└── d  0 secrets"
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}
