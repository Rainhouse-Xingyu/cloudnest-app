package filepage

import (
	"strings"
	"testing"
	"time"
)

func TestSearchCursorPurposeAndEveryFilterAreBound(t *testing.T) {
	query := SearchQuery{Name: "private%_query", Limit: 50}
	scope, err := query.Scope()
	if err != nil {
		t.Fatal(err)
	}
	codec, _ := NewSearchCodec(strings.Repeat("s", 40))
	directory, _ := NewCodec(strings.Repeat("s", 40))
	now := time.Now()
	token, err := codec.Seal(7, scope, Checkpoint{UpperID: 8, LastID: 2, KeyHash: KeyHash(2, 0, "private filename")}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := directory.Open(token, 7, scope, now); err != ErrCursor {
		t.Fatal("directory purpose accepted search token", err)
	}
	for _, change := range []func(*SearchQuery){func(q *SearchQuery) { q.ParentID = 1 }, func(q *SearchQuery) { q.Name = "other" }, func(q *SearchQuery) { q.FileType = "png" }, func(q *SearchQuery) { q.MediaKind = "image" }, func(q *SearchQuery) { q.StartTime = "2025-01-01T00:00:00Z" }, func(q *SearchQuery) { q.EndTime = "2027-01-01T00:00:00Z" }, func(q *SearchQuery) { q.Limit = 49 }} {
		q := query
		change(&q)
		other, err := q.Scope()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := codec.Open(token, 7, other, now); err != ErrCursor {
			t.Fatal("cursor omitted a filter", err)
		}
	}
	for _, q := range []SearchQuery{{Limit: 0}, {Limit: 201}, {Limit: 50, ParentID: -1}, {Limit: 50, MediaKind: "video"}, {Limit: 50, StartTime: "2025-01-01"}, {Limit: 50, StartTime: "2027-01-01T00:00:00Z", EndTime: "2026-01-01T00:00:00Z"}} {
		if q.Validate() == nil {
			t.Fatal("invalid search scope accepted")
		}
	}
}
