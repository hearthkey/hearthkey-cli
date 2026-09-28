package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

// pages asks for no more rows than it still needs, stops on the cursor the
// server issued once it has them, and keeps the server's total.
func TestPagesLimit(t *testing.T) {
	var asked []string
	fetch := func(q url.Values) ([]int, string, *int, error) {
		asked = append(asked, q.Get("limit")+"@"+q.Get("cursor"))
		total := 2500
		n, _ := strconv.Atoi(q.Get("limit"))
		return make([]int, n), "next-" + q.Get("limit"), &total, nil
	}
	list, err := pages(Page{Limit: 1500, Cursor: "start"}, fetch)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(asked, " "); got != "1000@start 500@next-1000" {
		t.Fatalf("asked for %s", got)
	}
	if len(list.Items) != 1500 || list.NextCursor != "next-500" || list.TotalCount == nil || *list.TotalCount != 2500 {
		t.Fatalf("list: %d rows, cursor %q, total %v", len(list.Items), list.NextCursor, list.TotalCount)
	}

	// Without a limit it follows the list to its end, where no cursor is left.
	asked = nil
	list, err = pages(Page{}, func(q url.Values) ([]int, string, *int, error) {
		asked = append(asked, q.Get("cursor"))
		if q.Get("cursor") == "" {
			return []int{1}, "c1", nil, nil
		}
		return []int{2}, "", nil, nil
	})
	if err != nil || len(list.Items) != 2 || list.NextCursor != "" || list.TotalCount != nil || len(asked) != 2 {
		t.Fatalf("whole list: %v %+v %v", err, list, asked)
	}
}

// secrets:overview pages its rows, folders first, and the pages merge back
// into one overview; a limit counts folders and keys alike.
func TestSecretsOverviewPages(t *testing.T) {
	type page struct {
		folders, keys []string
		next          any
	}
	served := map[string]page{
		"":   {folders: []string{"a", "b"}, next: "c1"},
		"c1": {folders: []string{"c"}, keys: []string{"K1"}, next: "c2"},
		"c2": {keys: []string{"K2"}, next: nil},
	}
	var queries []url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.Query())
		p := served[r.URL.Query().Get("cursor")]
		folders := []map[string]any{}
		for _, f := range p.folders {
			folders = append(folders, map[string]any{"id": "id-" + f, "name": f, "description": "", "counts": map[string]int{"dev": 1}})
		}
		keys := []map[string]any{}
		for _, k := range p.keys {
			keys = append(keys, map[string]any{"key": k, "present": map[string]bool{"dev": true}})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"path": "/api", "environments": []map[string]any{{"slug": "dev", "name": "Development", "access": true}},
			"folders": folders, "keys": keys, "folderCount": 3, "keyCount": 2, "totalCount": 5, "nextCursor": p.next,
		})
	}))
	t.Cleanup(srv.Close)
	c := New(srv.URL, "tok")

	ov, err := c.SecretsOverview(context.Background(), "proj", "/api", Page{})
	if err != nil {
		t.Fatal(err)
	}
	if len(queries) != 3 || queries[0].Get("path") != "/api" {
		t.Fatalf("queries: %v", queries)
	}
	names := func(ov Overview) string {
		var out []string
		for _, f := range ov.Folders {
			out = append(out, f.Name+"("+f.ID+")")
		}
		for _, k := range ov.Keys {
			out = append(out, k.Key)
		}
		return strings.Join(out, " ")
	}
	if got := names(ov); got != "a(id-a) b(id-b) c(id-c) K1 K2" || ov.Path != "/api" || len(ov.Environments) != 1 ||
		ov.NextCursor != "" || *ov.TotalCount != 5 || *ov.FolderCount != 3 || *ov.KeyCount != 2 {
		t.Fatalf("merged overview: %s %+v", got, ov)
	}

	queries = nil
	ov, err = c.SecretsOverview(context.Background(), "proj", "/api", Page{Limit: 3})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(ov); got != "a(id-a) b(id-b) c(id-c) K1" || ov.NextCursor != "c2" || queries[1].Get("limit") != "1" {
		t.Fatalf("limited overview: %s, cursor %q, queries %v", got, ov.NextCursor, queries)
	}
}
