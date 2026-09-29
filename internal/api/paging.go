package api

import (
	"fmt"
	"net/url"
	"strconv"
)

// pageLimit is the largest page the API allows, asked for so a listing
// takes as few round trips as it can.
const pageLimit = 1000

// maxPages bounds a listing that follows nextCursor, so a server that keeps
// handing out cursors cannot spin the CLI forever.
const maxPages = 100

// Page chooses part of a list: where it starts and how many rows it holds.
// The zero Page is the whole list.
type Page struct {
	// Cursor is a nextCursor an earlier listing returned; empty is the
	// first row.
	Cursor string
	// Limit is the most rows to return; 0 is every row.
	Limit int
}

// List is the rows a Page selected and where the list goes on from there.
type List[T any] struct {
	Items []T
	// NextCursor is where the rows left start, empty when there are none.
	NextCursor string
	// TotalCount is the server's count of the rows the same query returns
	// across every page.
	TotalCount int
	// Offset is how many rows come before the first of Items, as the first
	// page fetched said.
	Offset int
	// PrevCursor, passed back as the Page's Cursor with the same Limit,
	// selects the Limit rows before Items. It is the first page's own
	// prevCursor, so it is only kept when that page was asked for the Page's
	// whole Limit (a Limit of 1 to 1000); it is empty on the first page,
	// when the server did not say, and for a Page with no Limit or a larger
	// one, which has no single page before it.
	PrevCursor string
}

// pages collects a list page by page from where p starts, following
// nextCursor until the list ends or p.Limit rows have arrived. It never asks
// for more rows than it still needs, so a limited listing ends on a cursor
// the server issued. fetch makes one request with q, which carries limit
// and cursor, and returns that page's rows and its paging fields; the
// position (offset, prevCursor) is the first page's. The query callers add
// to q is theirs; paging is only here.
func pages[T any](p Page, fetch func(q url.Values) ([]T, PageInfo, error)) (List[T], error) {
	out := List[T]{Items: []T{}}
	cursor := p.Cursor
	for i := 0; i < maxPages; i++ {
		limit := pageLimit
		if p.Limit > 0 && p.Limit-len(out.Items) < limit {
			limit = p.Limit - len(out.Items)
		}
		q := url.Values{"limit": {strconv.Itoa(limit)}}
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		items, page, err := fetch(q)
		if err != nil {
			return List[T]{}, err
		}
		if i == 0 {
			out.Offset = page.Offset
			if p.Limit > 0 && p.Limit <= pageLimit && page.PrevCursor != nil {
				out.PrevCursor = *page.PrevCursor
			}
		}
		out.Items = append(out.Items, items...)
		out.TotalCount = page.TotalCount
		next := orEmpty(page.NextCursor)
		if next == "" || next == cursor {
			return out, nil
		}
		cursor = next
		if p.Limit > 0 && len(out.Items) >= p.Limit {
			out.NextCursor = next
			return out, nil
		}
	}
	return List[T]{}, fmt.Errorf("the server is still paging after %d requests", maxPages)
}

// orEmpty is a cursor the server may send as null, with null read as none.
func orEmpty(cursor *string) string {
	if cursor == nil {
		return ""
	}
	return *cursor
}

// orNull is the other direction, for a cursor handed back in a PageInfo.
func orNull(cursor string) *string {
	if cursor == "" {
		return nil
	}
	return &cursor
}
