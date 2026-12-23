package store

import (
	"slices"
	"strings"
	"testing"
	"time"

	"ticket/internal/domain"
)

func TestSearch_SectionMatrix(t *testing.T) {
	jAt := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	base := func() domain.Ticket {
		tk := baseSearchTicket(1, "plain heading")
		tk.Brief = []string{"plain summary text"}
		tk.Details = "plain details text"
		tk.UserComments = "plain user text"
		tk.Comments = "plain comments text"
		tk.Journal = []domain.JournalEntry{{At: jAt, From: domain.StatusOpen, To: domain.StatusOpen, Who: "journalmaker"}}
		return tk
	}
	cases := []struct {
		name     string
		fileStat domain.Status
		mutate   func(*domain.Ticket)
		term     string
		sections []string
		snippet  string
	}{
		{"title", domain.StatusOpen, func(tk *domain.Ticket) { tk.Title = "UniqueTitleNeedle" }, "uniquetitleneedle", []string{"title"}, "UniqueTitleNeedle"},
		{"summary", domain.StatusOpen, func(tk *domain.Ticket) { tk.Brief = []string{"summary lead", "SummaryNeedle body"} }, "summaryneedle", []string{"summary"}, "SummaryNeedle body"},
		{"details", domain.StatusOpen, func(tk *domain.Ticket) { tk.Details = "lead\ndetailsneedle line\nend" }, "detailsneedle", []string{"details"}, "detailsneedle line"},
		{"user-comments", domain.StatusOpen, func(tk *domain.Ticket) { tk.UserComments = "ucneedle remark" }, "ucneedle", []string{"user-comments"}, "ucneedle remark"},
		{"comments", domain.StatusOpen, func(tk *domain.Ticket) { tk.Comments = "cmneedle note" }, "cmneedle", []string{"comments"}, "cmneedle note"},
		{"journal-comment", domain.StatusOpen, func(tk *domain.Ticket) {
			tk.Journal = []domain.JournalEntry{{At: jAt, From: domain.StatusOpen, To: domain.StatusWip, Comment: "jcneedle note", Who: "jauthor"}}
		}, "jcneedle", []string{"journal"}, "jcneedle note"},
		{"journal-who", domain.StatusOpen, func(tk *domain.Ticket) {
			tk.Journal = []domain.JournalEntry{{At: jAt, From: domain.StatusOpen, To: domain.StatusWip, Comment: "note", Who: "jwneedle"}}
		}, "jwneedle", []string{"journal"}, "jwneedle"},
		{"journal-from", domain.StatusOpen, func(tk *domain.Ticket) {
			tk.Journal = []domain.JournalEntry{{At: jAt, From: domain.StatusWip, To: domain.StatusDone, Who: "jauthor"}}
		}, "wip", []string{"journal"}, "wip"},
		{"journal-to", domain.StatusOpen, func(tk *domain.Ticket) {
			tk.Journal = []domain.JournalEntry{{At: jAt, From: domain.StatusWip, To: domain.StatusDone, Who: "jauthor"}}
		}, "done", []string{"journal"}, "done"},
		{"journal-date", domain.StatusOpen, func(*domain.Ticket) {}, "2026-03-14", []string{"journal"}, "2026-03-14"},
		{"meta-number", domain.StatusOpen, func(*domain.Ticket) {}, "T-0001", []string{"meta"}, "T-0001"},
		{"meta-status-authoritative", domain.StatusClosed, func(tk *domain.Ticket) { tk.Status = domain.StatusOpen }, "closed", []string{"meta"}, "closed"},
		{"meta-type", domain.StatusOpen, func(tk *domain.Ticket) { tk.Type = domain.TypeOPS }, "ops", []string{"meta"}, "OPS"},
		{"meta-priority", domain.StatusOpen, func(tk *domain.Ticket) { tk.Priority = domain.PriorityHigh }, "high", []string{"meta"}, "high"},
		{"meta-project", domain.StatusOpen, func(tk *domain.Ticket) { tk.Project = "projneedle-x" }, "projneedle", []string{"meta"}, "projneedle-x"},
		{"meta-who", domain.StatusOpen, func(tk *domain.Ticket) { tk.Who = "whoheadneedle" }, "whoheadneedle", []string{"meta"}, "whoheadneedle"},
		{"meta-tool", domain.StatusOpen, func(tk *domain.Ticket) { tk.Tool = "toolneedle-x" }, "toolneedle", []string{"meta"}, "toolneedle-x"},
		{"meta-date", domain.StatusOpen, func(*domain.Ticket) {}, "2026-01-02", []string{"meta"}, "2026-01-02"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, dir := newStore(t)
			tk := base()
			tc.mutate(&tk)
			seedSearchTicket(t, dir, tk, tc.fileStat)
			got := singleSearchHit(t, s, SearchQuery{Terms: []string{tc.term}})
			if !slices.Equal(got.Sections, tc.sections) || got.Snippet != tc.snippet {
				t.Fatalf("term %q: Sections=%v Snippet=%q, want %v / %q", tc.term, got.Sections, got.Snippet, tc.sections, tc.snippet)
			}
			if got.Number != tk.Number || got.Status != tc.fileStat {
				t.Fatalf("hit number/status = %d/%q, want %d/%q", got.Number, got.Status, tk.Number, tc.fileStat)
			}
		})
	}
}

func TestSearch_IgnoresUnknownAndHeadStrayAndBoundaryUnits(t *testing.T) {
	s, dir := newStore(t)
	tk := baseSearchTicket(1, "plain title")
	tk.HeadStray = []string{"headstrayneedle"}
	tk.Lang = domain.LangEN
	data, err := domain.Render(&tk, []byte("\nunknown-tail-needle\n"))
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	makeFile(t, dir, "T-0001-open.md", string(data))
	for _, term := range []string{"headstrayneedle", "unknown-tail-needle"} {
		hits, warns := s.Search(SearchQuery{Terms: []string{term}})
		if len(hits) != 0 || len(warns) != 0 {
			t.Fatalf("term %q matched ignored field: hits=%+v warns=%+v", term, hits, warns)
		}
	}

	raw := &domain.Ticket{
		Number:  2,
		Title:   "foo\nbar",
		Created: time.Time{},
		Journal: []domain.JournalEntry{{Who: "w", Comment: "c", From: domain.StatusOpen, To: domain.StatusWip}},
	}
	sections, snippet, ok := matchTicketSections(raw, []string{"foo\nbar"})
	if !ok || !slices.Equal(sections, []string{"title"}) || snippet != "" {
		t.Fatalf("cross-line term in one section = %v / %q / %v", sections, snippet, ok)
	}
	jText := journalSearchText(raw.Journal)
	mText := metaSearchText(raw)
	if strings.Contains(jText, "0001-01-01") || strings.Contains(mText, "0001-01-01") {
		t.Fatalf("zero times leaked into search text: %q / %q", jText, mText)
	}
	if !strings.Contains(jText, "w") || !strings.Contains(mText, "T-0002") {
		t.Fatalf("non-zero fields missing: %q / %q", jText, mText)
	}
}
