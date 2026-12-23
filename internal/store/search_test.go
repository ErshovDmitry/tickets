package store

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"ticket/internal/domain"
)

func baseSearchTicket(n int, title string) domain.Ticket {
	return domain.Ticket{
		Number:   n,
		Status:   domain.StatusOpen,
		Type:     domain.TypeTD,
		Priority: domain.PriorityLow,
		Title:    title,
		Created:  time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC),
		Who:      "plainauthor",
		Project:  "plainproject",
		Tool:     "toolbase",
	}
}

func seedSearchTicket(t *testing.T, dir string, tk domain.Ticket, fileStatus domain.Status) {
	t.Helper()
	tk.Lang = domain.LangEN
	data, err := domain.Render(&tk, nil)
	if err != nil {
		t.Fatalf("render ticket %d: %v", tk.Number, err)
	}
	makeFile(t, dir, fmt.Sprintf("T-%04d-%s.md", tk.Number, fileStatus), string(data))
}

func seedSubdirTicket(t *testing.T, root, sub string, tk domain.Ticket, fileStatus domain.Status) {
	t.Helper()
	dir := filepath.Join(root, sub)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	seedSearchTicket(t, dir, tk, fileStatus)
}

func singleSearchHit(t *testing.T, s *Store, q SearchQuery) SearchHit {
	t.Helper()
	hits, warns := s.Search(q)
	if len(warns) != 0 {
		t.Fatalf("unexpected warnings: %+v", warns)
	}
	if len(hits) != 1 {
		t.Fatalf("Search(%+v) = %+v, want exactly 1 hit", q, hits)
	}
	return hits[0]
}

func hitNumbers(hits []SearchHit) []int {
	out := make([]int, len(hits))
	for i, h := range hits {
		out[i] = h.Number
	}
	return out
}

func TestSearch_CanonicalSectionsAndSnippet(t *testing.T) {
	s, dir := newStore(t)
	tk := baseSearchTicket(7, "Heading only")
	tk.Details = "intro line\n  Shared token in details  \nend line"
	tk.Comments = "shared token in comments"
	seedSearchTicket(t, dir, tk, domain.StatusOpen)

	got := singleSearchHit(t, s, SearchQuery{Terms: []string{"SHARED"}})
	want := SearchHit{
		Number: 7, Status: domain.StatusOpen, Type: domain.TypeTD, Priority: domain.PriorityLow,
		Project: "plainproject", Title: "Heading only", Location: LocationMain,
		Sections: []string{"details", "comments"}, Snippet: "Shared token in details",
	}
	if got.Number != want.Number || got.Status != want.Status || got.Type != want.Type ||
		got.Priority != want.Priority || got.Project != want.Project || got.Title != want.Title ||
		got.Location != want.Location || got.Snippet != want.Snippet ||
		!slices.Equal(got.Sections, want.Sections) {
		t.Fatalf("hit = %+v, want %+v", got, want)
	}

	tk = baseSearchTicket(8, "Shared token first")
	tk.Brief = []string{"unrelated summary body"}
	tk.Details = "shared token second"
	tk.Comments = "shared token third"
	s2, dir2 := newStore(t)
	seedSearchTicket(t, dir2, tk, domain.StatusOpen)
	got = singleSearchHit(t, s2, SearchQuery{Terms: []string{"token", "shared"}})
	if !slices.Equal(got.Sections, []string{"title", "details", "comments"}) || got.Snippet != "Shared token first" {
		t.Fatalf("order hit = %+v, want title+details+comments and title snippet", got)
	}
}

func TestSearch_CaseInsensitiveCyrillicAndASCII(t *testing.T) {
	s, dir := newStore(t)
	tk := baseSearchTicket(1, "Привет мир")
	tk.Brief = []string{"neutral summary body"}
	tk.Details = "Hello World"
	seedSearchTicket(t, dir, tk, domain.StatusOpen)
	for _, tc := range []struct{ term, snippet, section string }{
		{"ПРИВЕТ", "Привет мир", "title"},
		{"привет", "Привет мир", "title"},
		{"HELLO", "Hello World", "details"},
		{"hello", "Hello World", "details"},
	} {
		got := singleSearchHit(t, s, SearchQuery{Terms: []string{tc.term}})
		if got.Snippet != tc.snippet || !slices.Equal(got.Sections, []string{tc.section}) {
			t.Fatalf("term %q: hit = %+v", tc.term, got)
		}
	}
}

func TestSearch_AndTermsAndSectionBoundary(t *testing.T) {
	s, dir := newStore(t)
	tk := baseSearchTicket(1, "alpha-marker end-title")
	tk.Brief = []string{"start-summary line"}
	tk.Details = "beta-marker body"
	seedSearchTicket(t, dir, tk, domain.StatusOpen)

	got := singleSearchHit(t, s, SearchQuery{Terms: []string{"ALPHA-MARKER", "beta-marker"}})
	if !slices.Equal(got.Sections, []string{"title", "details"}) {
		t.Fatalf("AND sections = %v, want [title details]", got.Sections)
	}
	hits, warns := s.Search(SearchQuery{Terms: []string{"alpha-marker", "missing-term"}})
	if len(hits) != 0 || len(warns) != 0 {
		t.Fatalf("missing AND term = %+v / %+v, want empty", hits, warns)
	}
	hits, _ = s.Search(SearchQuery{Terms: []string{"end-title\nstart-summary"}})
	if len(hits) != 0 {
		t.Fatalf("term must not match across section boundary: %+v", hits)
	}
}

func TestSearch_EmptyTermsMatchAll(t *testing.T) {
	s, dir := newStore(t)
	seedSearchTicket(t, dir, baseSearchTicket(1, "first"), domain.StatusOpen)
	seedSearchTicket(t, dir, baseSearchTicket(2, "second"), domain.StatusOpen)
	seedSubdirTicket(t, dir, "archive", baseSearchTicket(3, "third"), domain.StatusDone)
	for _, terms := range [][]string{nil, {}, {"", ""}} {
		hits, warns := s.Search(SearchQuery{Terms: terms, Project: "plainproject"})
		if len(hits) != 3 || len(warns) != 0 {
			t.Fatalf("Terms=%v: hits=%d warns=%+v, want 3 hits", terms, len(hits), warns)
		}
		for _, h := range hits {
			if h.Sections == nil || len(h.Sections) != 0 || h.Snippet != "" {
				t.Fatalf("empty terms hit metadata = %+v, want non-nil empty Sections and empty Snippet", h)
			}
		}
	}
	hits, _ := s.Search(SearchQuery{Terms: []string{"", ""}, Where: []string{"archive"}})
	if len(hits) != 1 || hits[0].Number != 3 {
		t.Fatalf("empty terms still honour Where: %+v", hits)
	}
}

func TestSearch_StructuralFilters(t *testing.T) {
	s, dir := newStore(t)
	t1 := baseSearchTicket(1, "one")
	t2 := baseSearchTicket(2, "two")
	t2.Type, t2.Priority, t2.Project = domain.TypeENH, domain.PriorityHigh, "ProjA"
	t3 := baseSearchTicket(3, "three")
	t3.Status, t3.Project = domain.StatusWip, "proja"
	seedSearchTicket(t, dir, t1, domain.StatusOpen)
	seedSearchTicket(t, dir, t2, domain.StatusOpen)
	seedSearchTicket(t, dir, t3, domain.StatusWip)
	bodyMismatch := baseSearchTicket(4, "body says open, name says done")
	seedSearchTicket(t, dir, bodyMismatch, domain.StatusDone)

	cases := []struct {
		q    SearchQuery
		want []int
	}{
		{SearchQuery{Status: domain.StatusWip}, []int{3}},
		{SearchQuery{Type: domain.TypeENH}, []int{2}},
		{SearchQuery{Priority: domain.PriorityHigh}, []int{2}},
		{SearchQuery{Project: "ProjA"}, []int{2}},
		{SearchQuery{Project: "proja"}, []int{3}},
		{SearchQuery{Project: "PROJA"}, nil},
		{SearchQuery{Type: domain.TypeENH, Priority: domain.PriorityHigh, Project: "ProjA", Status: domain.StatusOpen}, []int{2}},
		{SearchQuery{Type: domain.TypeBUG, Project: "ProjA"}, nil},
		{SearchQuery{Status: domain.StatusDone}, []int{4}},
		{SearchQuery{Status: domain.StatusOpen}, []int{1, 2}},
	}
	for _, tc := range cases {
		hits, warns := s.Search(tc.q)
		if len(warns) != 0 || !slices.Equal(hitNumbers(hits), tc.want) {
			t.Fatalf("filters %+v = %v (warns %v), want %v", tc.q, hitNumbers(hits), warns, tc.want)
		}
	}
	got := singleSearchHit(t, s, SearchQuery{Status: domain.StatusDone})
	if got.Status != domain.StatusDone || got.Location != LocationMain {
		t.Fatalf("authoritative filename status lost: %+v", got)
	}
}

func TestSearch_WhereSortingAndDuplicates(t *testing.T) {
	s, dir := newStore(t)
	seedSearchTicket(t, dir, baseSearchTicket(5, "m5"), domain.StatusOpen)
	seedSearchTicket(t, dir, baseSearchTicket(2, "m2"), domain.StatusOpen)
	seedSubdirTicket(t, dir, "archive", baseSearchTicket(4, "a4"), domain.StatusDone)
	seedSubdirTicket(t, dir, "archive", baseSearchTicket(1, "a1"), domain.StatusClosed)
	seedSubdirTicket(t, dir, "archive", baseSearchTicket(5, "a5-dup"), domain.StatusDone)
	seedSubdirTicket(t, dir, "deleted", baseSearchTicket(6, "d6"), domain.StatusDeleted)
	seedSubdirTicket(t, dir, "deleted", baseSearchTicket(3, "d3"), domain.StatusDeleted)

	cases := []struct {
		where []string
		want  []int
	}{
		{nil, []int{2, 5, 1, 4, 5, 3, 6}},
		{[]string{}, []int{2, 5, 1, 4, 5, 3, 6}},
		{[]string{"main"}, []int{2, 5}},
		{[]string{"archive"}, []int{1, 4, 5}},
		{[]string{"archive", "deleted"}, []int{1, 4, 5, 3, 6}},
		{[]string{"deleted", "main"}, []int{2, 5, 3, 6}},
		{[]string{"unknown"}, nil},
		{[]string{"archive", "unknown"}, []int{1, 4, 5}},
	}
	for _, tc := range cases {
		hits, warns := s.Search(SearchQuery{Where: tc.where})
		if len(warns) != 0 || !slices.Equal(hitNumbers(hits), tc.want) {
			t.Fatalf("Where=%v -> %v (%v), want %v", tc.where, hitNumbers(hits), warns, tc.want)
		}
	}
	hits, _ := s.Search(SearchQuery{})
	wantLocs := []string{"main", "main", "archive", "archive", "archive", "deleted", "deleted"}
	for i, h := range hits {
		if h.Location != wantLocs[i] {
			t.Fatalf("hit %d location = %q, want %q", i, h.Location, wantLocs[i])
		}
	}
	deletedHit := singleSearchHit(t, s, SearchQuery{Terms: []string{"d3"}})
	if deletedHit.Location != LocationDeleted || deletedHit.Status != domain.StatusDeleted {
		t.Fatalf("deleted hit = %+v, want Location deleted and Status deleted", deletedHit)
	}
}
