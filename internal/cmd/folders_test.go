package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-cli/internal/api"
)

// ffolder is one folder in foldersServer's in-memory tree.
type ffolder struct {
	id, name, path, parent string
	description            string
	secretCount            int
}

// fstore is foldersServer's contents: one project, homelab, and every
// folder of its tree, which no environment owns. requests records the path
// of every folder request, to show none of them names an environment.
type fstore struct {
	folders  []*ffolder
	n        int
	requests []string
}

func (s *fstore) byPath(path string) *ffolder {
	for _, f := range s.folders {
		if f.path == path {
			return f
		}
	}
	return nil
}

func (s *fstore) children(parent string, recursive bool) []*ffolder {
	var out []*ffolder
	for _, f := range s.folders {
		if f.parent == parent || (recursive && strings.HasPrefix(f.path, strings.TrimSuffix(parent, "/")+"/") && parent != f.path) {
			out = append(out, f)
		}
	}
	return out
}

func (s *fstore) folderCount(path string) int {
	n := 0
	for _, f := range s.folders {
		if f.parent == path {
			n++
		}
	}
	return n
}

func (f *ffolder) row(s *fstore) map[string]any {
	var parentID any
	if p := s.byPath(f.parent); p != nil {
		parentID = p.id
	}
	return map[string]any{
		"id": f.id, "name": f.name, "path": f.path, "parentId": parentID, "projectId": "p-homelab",
		"description": f.description, "secretCount": f.secretCount, "folderCount": s.folderCount(f.path),
		"createdAt": "2026-09-09T12:00:00.000Z", "updatedAt": "2026-09-09T12:00:00.000Z",
	}
}

// foldersServer is a small in-memory folders API, scoped to project
// "homelab" alone, seeded with /jellyfin (2 secrets) and
// /jellyfin/db (3 secrets), matching C10's sample tree.
func foldersServer(t *testing.T) (*httptest.Server, *fstore) {
	t.Helper()
	st := &fstore{folders: []*ffolder{
		{id: "f-jellyfin", name: "jellyfin", path: "/jellyfin", parent: "/", secretCount: 2},
		{id: "f-db", name: "db", path: "/jellyfin/db", parent: "/jellyfin", secretCount: 3},
	}, n: 2}
	writeJSON := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	fail := func(w http.ResponseWriter, status int, code string, params map[string]any) {
		body := map[string]any{"code": code, "message": code}
		if params != nil {
			body["params"] = params
		}
		writeJSON(w, status, map[string]any{"error": body})
	}
	authed := func(w http.ResponseWriter, r *http.Request) bool {
		if r.Header.Get("Authorization") != "Bearer tok-1" {
			fail(w, http.StatusUnauthorized, "unauthorized", nil)
			return false
		}
		return true
	}
	scope := func(w http.ResponseWriter, r *http.Request) bool {
		st.requests = append(st.requests, r.Method+" "+r.URL.Path)
		if r.PathValue("project") != "homelab" {
			fail(w, http.StatusNotFound, "project_not_found", nil)
			return false
		}
		return true
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/projects", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"projects":   []map[string]any{{"id": "p-homelab", "slug": "homelab", "name": "Homelab", "isMember": true}},
			"nextCursor": nil,
		})
	})
	mux.HandleFunc("GET /api/v1/projects/{project}/folders", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) || !scope(w, r) {
			return
		}
		path := r.URL.Query().Get("path")
		recursive := r.URL.Query().Get("recursive") == "true"
		list := []map[string]any{}
		for _, f := range st.children(path, recursive) {
			list = append(list, f.row(st))
		}
		writeJSON(w, http.StatusOK, map[string]any{"folders": list, "nextCursor": nil})
	})
	mux.HandleFunc("POST /api/v1/projects/{project}/folders", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) || !scope(w, r) {
			return
		}
		var body struct{ Path, Name, Description string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		parent := st.byPath(body.Path)
		if body.Path != "/" && parent == nil {
			fail(w, http.StatusNotFound, "folder_not_found", map[string]any{"path": body.Path})
			return
		}
		full := strings.TrimSuffix(body.Path, "/") + "/" + body.Name
		if st.byPath(full) != nil {
			fail(w, http.StatusConflict, "folder_exists", nil)
			return
		}
		st.n++
		f := &ffolder{id: "f-" + strconv.Itoa(st.n), name: body.Name, path: full, parent: body.Path, description: body.Description}
		st.folders = append(st.folders, f)
		writeJSON(w, http.StatusCreated, f.row(st))
	})
	mux.HandleFunc("PATCH /api/v1/projects/{project}/folders/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) || !scope(w, r) {
			return
		}
		var f *ffolder
		for _, x := range st.folders {
			if x.id == r.PathValue("id") {
				f = x
			}
		}
		if f == nil {
			fail(w, http.StatusNotFound, "folder_not_found", nil)
			return
		}
		var body struct {
			Name        *string
			Description *string
			ParentPath  *string `json:"parentPath"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		oldPath := f.path
		name, parent := f.name, f.parent
		if body.Name != nil {
			name = *body.Name
		}
		if body.ParentPath != nil {
			parent = *body.ParentPath
		}
		newPath := strings.TrimSuffix(parent, "/") + "/" + name
		if newPath != oldPath && st.byPath(newPath) != nil {
			fail(w, http.StatusConflict, "folder_exists", nil)
			return
		}
		f.name, f.parent, f.path = name, parent, newPath
		if body.Description != nil {
			f.description = *body.Description
		}
		// Rewrite descendants' stored paths, the way the server's own
		// materialised path would move with the subtree.
		for _, d := range st.folders {
			if strings.HasPrefix(d.path, oldPath+"/") {
				d.path = newPath + strings.TrimPrefix(d.path, oldPath)
			}
			if d.parent == oldPath {
				d.parent = newPath
			}
		}
		writeJSON(w, http.StatusOK, f.row(st))
	})
	mux.HandleFunc("DELETE /api/v1/projects/{project}/folders/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) || !scope(w, r) {
			return
		}
		var f *ffolder
		for _, x := range st.folders {
			if x.id == r.PathValue("id") {
				f = x
			}
		}
		if f == nil {
			fail(w, http.StatusNotFound, "folder_not_found", nil)
			return
		}
		recursive := r.URL.Query().Get("recursive") == "true"
		if !recursive && (f.secretCount > 0 || st.folderCount(f.path) > 0) {
			fail(w, http.StatusConflict, "folder_not_empty", nil)
			return
		}
		kept := st.folders[:0]
		for _, x := range st.folders {
			if x.id == f.id || (recursive && strings.HasPrefix(x.path, f.path+"/")) {
				continue
			}
			kept = append(kept, x)
		}
		st.folders = kept
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, st
}

func TestFoldersCommands(t *testing.T) {
	srv, st := foldersServer(t)
	isolate(t)
	loginAs(t, srv.URL, "tok-1")
	// A folder is the project's, so nothing here names an environment.
	t.Setenv(envProject, "homelab")

	// list without --tree: one level, folders and secrets columns.
	out, err := run(t, "", "folders")
	if err != nil || !columnsInOrder(out, "NAME", "FOLDERS", "SECRETS", "DESCRIPTION") ||
		!columnsInOrder(out, "jellyfin", "1", "2") {
		t.Fatalf("list: %v\n%s", err, out)
	}
	out, err = run(t, "", "folders", "list", "jellyfin")
	if err != nil || !columnsInOrder(out, "db", "0", "3") {
		t.Fatalf("list jellyfin: %v\n%s", err, out)
	}
	if _, err := run(t, "", "folders", "list", "-p", "nope"); err == nil || !strings.Contains(err.Error(), "project_not_found") {
		t.Fatalf("list unknown project: %v", err)
	}
	for _, flag := range []string{"--env", "-e"} {
		if _, err := run(t, "", "folders", "list", flag, "prod"); err == nil || !strings.Contains(err.Error(), "unknown") {
			t.Fatalf("folders take no environment, but %s was accepted: %v", flag, err)
		}
	}

	// list --tree: one recursive call draws the whole hierarchy.
	out, err = run(t, "", "folders", "list", "--tree")
	if err != nil {
		t.Fatalf("tree: %v", err)
	}
	want := "/\n└── jellyfin  2 secrets\n    └── db  3 secrets"
	if strings.TrimRight(out, "\n") != want {
		t.Fatalf("tree =\n%q\nwant\n%q", out, want)
	}

	// A folder name from the server cannot carry terminal control sequences
	// into the tree: the --tree renderer builds its own lines rather than
	// going through ui.Table, so it has to clean them by hand.
	st.folders = append(st.folders, &ffolder{id: "f-evil", name: "\x1b[2Kshared", path: "/shared", parent: "/"})
	out, err = run(t, "", "folders", "list", "--tree")
	if err != nil || strings.Contains(out, "\x1b") || !strings.Contains(out, "[2Kshared") {
		t.Fatalf("hostile folder name: %v\n%q", err, out)
	}
	st.folders = st.folders[:len(st.folders)-1]

	// create makes missing parents, like mkdir -p, and is silent when a
	// level already exists.
	out, err = run(t, "", "folders", "create", "/media/movies", "--description", "films")
	if err != nil || !strings.Contains(out, "created folder /media/movies in homelab\n") {
		t.Fatalf("create: %v %q", err, out)
	}
	if st.byPath("/media") == nil || st.byPath("/media/movies") == nil {
		t.Fatal("missing parent not created")
	}
	out, err = run(t, "", "folders", "create", "/media/tv")
	if err != nil || !strings.Contains(out, "created folder /media/tv") {
		t.Fatalf("create sibling, existing parent: %v %q", err, out)
	}
	out, err = run(t, "", "folders", "create", "/media", "-o", "json")
	if err != nil {
		t.Fatalf("create already-existing: %v %q", err, out)
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(out), &rec); err != nil || rec["path"] != "/media" {
		t.Fatalf("create already-existing json: %v %q", err, out)
	}
	if _, err := run(t, "", "folders", "create", "/"); err == nil || !strings.Contains(err.Error(), "root folder") {
		t.Fatalf("create root: %v", err)
	}

	// mv renames when only the last segment differs.
	out, err = run(t, "", "folders", "mv", "/media/tv", "/media/shows")
	if err != nil || !strings.Contains(out, "moved /media/tv to /media/shows") {
		t.Fatalf("mv rename: %v %q", err, out)
	}
	if st.byPath("/media/tv") != nil || st.byPath("/media/shows") == nil {
		t.Fatal("rename did not take")
	}
	// mv moves (and can rename at once) otherwise, carrying descendants
	// along with it.
	out, err = run(t, "", "folders", "mv", "/jellyfin/db", "/media/shows/db")
	if err != nil || !strings.Contains(out, "moved /jellyfin/db to /media/shows/db") {
		t.Fatalf("mv move: %v %q", err, out)
	}
	if st.byPath("/jellyfin/db") != nil || st.byPath("/media/shows/db") == nil {
		t.Fatal("move did not take")
	}
	if _, err := run(t, "", "folders", "mv", "/media/movies", "/media/movies"); err == nil || !strings.Contains(err.Error(), "same folder") {
		t.Fatalf("mv no-op: %v", err)
	}
	if _, err := run(t, "", "folders", "mv", "/", "/x"); err == nil || !strings.Contains(err.Error(), "root folder") {
		t.Fatalf("mv root: %v", err)
	}

	// rm refuses a non-empty folder without -r; -r asks with the count first.
	if _, err := run(t, "", "folders", "rm", "/jellyfin"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("rm without confirmation: %v", err)
	}
	if _, err := run(t, "", "folders", "rm", "/jellyfin", "-y"); err == nil || !strings.Contains(err.Error(), "folder_not_empty") ||
		!strings.Contains(err.Error(), "Repeat with -r to delete what is in it") {
		t.Fatalf("rm non-empty: %v", err)
	}
	if _, err := run(t, "", "folders", "rm", "/jellyfin", "-r"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("rm -r without confirmation: %v", err)
	}
	out, err = run(t, "", "folders", "rm", "/jellyfin", "-r", "-y")
	if err != nil || !strings.Contains(out, "deleted /jellyfin") {
		t.Fatalf("rm -r: %v %q", err, out)
	}
	if st.byPath("/jellyfin") != nil {
		t.Fatal("not deleted")
	}
	out, err = run(t, "", "folders", "rm", "/media/movies", "-y")
	if err != nil || !strings.Contains(out, "deleted /media/movies") {
		t.Fatalf("rm empty: %v %q", err, out)
	}
	if _, err := run(t, "", "folders", "rm", "/media/movies", "-y"); err == nil || !strings.Contains(err.Error(), "no folder at") {
		t.Fatalf("rm missing: %v", err)
	}
	if _, err := run(t, "", "folders", "rm", "/"); err == nil || !strings.Contains(err.Error(), "root folder") {
		t.Fatalf("rm root: %v", err)
	}

	// Every call went to the project's own folder routes.
	for _, req := range st.requests {
		if strings.Contains(req, "/environments/") || !strings.Contains(req, "/folders") {
			t.Fatalf("folder request off the project's tree: %s", req)
		}
	}
}

func TestDeleteFolderDescription(t *testing.T) {
	jellyfin := api.Folder{Path: "/jellyfin", SecretCount: 2, FolderCount: 1}
	db := api.Folder{Path: "/jellyfin/db", SecretCount: 3}

	// -r counts the folder and everything under it, and says the secrets go
	// from every environment, not the one a secrets command would use.
	got := deleteFolderDescription("/jellyfin", "homelab", jellyfin, []api.Folder{db}, true)
	want := "This deletes 5 secrets in 2 folder(s), including /jellyfin itself, across every environment of homelab."
	if got != want {
		t.Fatalf("recursive = %q, want %q", got, want)
	}
	if got := deleteFolderDescription("/jellyfin", "homelab", jellyfin, nil, false); !strings.Contains(got, "add -r") ||
		!strings.Contains(got, "every environment") {
		t.Fatalf("not empty = %q", got)
	}
	if got := deleteFolderDescription("/empty", "homelab", api.Folder{Path: "/empty"}, nil, false); !strings.Contains(got, "history") {
		t.Fatalf("empty = %q", got)
	}
}
