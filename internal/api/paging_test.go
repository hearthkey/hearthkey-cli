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
	fetch := func(q url.Values) ([]int, listPage, error) {
		asked = append(asked, q.Get("limit")+"@"+q.Get("cursor"))
		total := 2500
		n, _ := strconv.Atoi(q.Get("limit"))
		return make([]int, n), listPage{NextCursor: "next-" + q.Get("limit"), TotalCount: &total}, nil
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
	list, err = pages(Page{}, func(q url.Values) ([]int, listPage, error) {
		asked = append(asked, q.Get("cursor"))
		if q.Get("cursor") == "" {
			return []int{1}, listPage{NextCursor: "c1"}, nil
		}
		return []int{2}, listPage{}, nil
	})
	if err != nil || len(list.Items) != 2 || list.NextCursor != "" || list.TotalCount != nil || len(asked) != 2 {
		t.Fatalf("whole list: %v %+v %v", err, list, asked)
	}
}

// The position is the first page's: its offset always, and its prevCursor
// only when that page was asked for the whole limit, so that the cursor
// selects the page of the same size before this one.
func TestPagesPosition(t *testing.T) {
	str := func(s string) *string { return &s }
	at := func(q url.Values) listPage {
		// Each page says where it is: the first is 40 rows in, the next 41.
		offset, prev := 40, str("p-"+q.Get("limit"))
		if q.Get("cursor") == "n1" {
			offset, prev = 41, str("p-later")
		}
		return listPage{NextCursor: "n1", Offset: &offset, PrevCursor: prev}
	}
	fetch := func(q url.Values) ([]int, listPage, error) { return []int{1}, at(q), nil }
	list, err := pages(Page{Cursor: "c", Limit: 2}, fetch)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 2 || list.Offset == nil || *list.Offset != 40 || list.PrevCursor != "p-2" {
		t.Fatalf("limited: offset %v, prev %q", list.Offset, list.PrevCursor)
	}

	// Past one server page's worth, or with no limit, there is no single
	// page before these rows, so no prevCursor; the offset stays.
	for _, p := range []Page{{Cursor: "c", Limit: 1500}, {Cursor: "c"}} {
		calls := 0
		list, err = pages(p, func(q url.Values) ([]int, listPage, error) {
			calls++
			page := at(q)
			if calls == 2 {
				page.NextCursor = ""
			}
			return []int{1}, page, nil
		})
		if err != nil || list.PrevCursor != "" || list.Offset == nil || *list.Offset != 40 {
			t.Fatalf("%+v: %v, offset %v, prev %q", p, err, list.Offset, list.PrevCursor)
		}
	}

	// An older server says neither.
	list, err = pages(Page{Limit: 1}, func(url.Values) ([]int, listPage, error) {
		return []int{1}, listPage{NextCursor: "n1"}, nil
	})
	if err != nil || list.Offset != nil || list.PrevCursor != "" {
		t.Fatalf("older server: %v, offset %v, prev %q", err, list.Offset, list.PrevCursor)
	}
}

// secrets:overview pages its rows, folders first, and the pages merge back
// into one overview; a limit counts folders and keys alike.
func TestSecretsOverviewPages(t *testing.T) {
	type page struct {
		folders, keys []string
		next, prev    any
		offset        int
	}
	served := map[string]page{
		"":   {folders: []string{"a", "b"}, next: "c1"},
		"c1": {folders: []string{"c"}, keys: []string{"K1"}, next: "c2", prev: "c0", offset: 2},
		"c2": {keys: []string{"K2"}, next: nil, prev: "c1", offset: 4},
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
			"offset": p.offset, "prevCursor": p.prev,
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
		ov.NextCursor != "" || *ov.TotalCount != 5 || *ov.FolderCount != 3 || *ov.KeyCount != 2 || *ov.Offset != 0 || ov.PrevCursor != "" {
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

	ov, err = c.SecretsOverview(context.Background(), "proj", "/api", Page{Cursor: "c1", Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(ov); got != "c(id-c) K1" || ov.Offset == nil || *ov.Offset != 2 || ov.PrevCursor != "c0" {
		t.Fatalf("overview from c1: %s, offset %v, prev %q", got, ov.Offset, ov.PrevCursor)
	}
}
