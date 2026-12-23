package store

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"ticket/internal/domain"
)

const (
	LocationMain    = "main"
	LocationArchive = "archive"
	LocationDeleted = "deleted"
)

type SearchQuery struct {
	Terms    []string
	Status   domain.Status
	Type     domain.Type
	Priority domain.Priority
	Project  string
	Where    []string
}

type SearchHit struct {
	Number   int
	Status   domain.Status
	Type     domain.Type
	Priority domain.Priority
	Project  string
	Title    string
	Location string
	Sections []string
	Snippet  string
}

type searchSection struct {
	id   string
	text string
}

type searchDirScan struct {
	dir     string
	entries []fileEntry
	warns   []ParseWarning
	reason  func(error) string
}

var searchLocations = []string{LocationMain, LocationArchive, LocationDeleted}

func (s *Store) Search(q SearchQuery) ([]SearchHit, []ParseWarning) {
	terms := lowerSearchTerms(q.Terms)
	var hits []SearchHit
	var warns []ParseWarning
	for _, loc := range searchLocations {
		if !locationEnabled(loc, q.Where) {
			continue
		}
		sd, extraWarns, ok := s.scanSearchLocation(loc)
		warns = append(warns, extraWarns...)
		if !ok {
			continue
		}
		locHits, locWarns := searchDirTickets(sd, loc, q, terms)
		hits = append(hits, locHits...)
		warns = append(warns, locWarns...)
	}
	slices.SortStableFunc(hits, func(a, b SearchHit) int {
		return cmp.Or(cmp.Compare(locationRank(a.Location), locationRank(b.Location)), cmp.Compare(a.Number, b.Number))
	})
	return hits, warns
}

func locationRank(loc string) int {
	switch loc {
	case LocationArchive:
		return 1
	case LocationDeleted:
		return 2
	default:
		return 0
	}
}

func locationEnabled(loc string, where []string) bool {
	if len(where) == 0 {
		return true
	}
	for _, w := range where {
		if w == loc {
			return true
		}
	}
	return false
}

func (s *Store) scanSearchLocation(loc string) (searchDirScan, []ParseWarning, bool) {
	dir := s.Dir
	var validate func(string) (string, error)
	reasonFn := reasonOf
	if loc == LocationArchive {
		validate, reasonFn = validArchiveDir, archiveReason
	} else if loc == LocationDeleted {
		validate, reasonFn = validDeletedDir, deletedReason
	}
	if validate != nil {
		resolved, err := validate(s.Dir)
		if err != nil {
			warn := ParseWarning{Name: filepath.Join(s.Dir, loc), Err: err, Reason: reasonFn(err)}
			return searchDirScan{}, []ParseWarning{warn}, false
		}
		dir = resolved
	}
	if dir == "" {
		return searchDirScan{}, nil, false
	}
	entries, warns, dirErr := scanDir(dir)
	if dirErr != nil {
		warn := ParseWarning{Name: dir, Err: dirErr, Reason: reasonDirRead}
		return searchDirScan{}, []ParseWarning{warn}, false
	}
	return searchDirScan{dir: dir, entries: entries, warns: warns, reason: reasonFn}, nil, true
}

func searchDirTickets(sd searchDirScan, loc string, q SearchQuery, terms []string) ([]SearchHit, []ParseWarning) {
	warns := sd.warns
	var hits []SearchHit
	for _, e := range sd.entries {
		path := filepath.Join(sd.dir, e.Name)
		if !SourceReadable(path) {
			warns = append(warns, ParseWarning{Name: e.Name, Err: errNotReadable, Reason: reasonNotReadable})
			continue
		}
		tk, _, _, err := readTicketFile(path, e.Number)
		if err != nil {
			warns = append(warns, ParseWarning{Name: e.Name, Err: err, Reason: sd.reason(err)})
			continue
		}
		tk.Status = e.Status
		if !matchSearchFilters(tk, q) {
			continue
		}
		sections, snippet, ok := matchTicketSections(tk, terms)
		if !ok {
			continue
		}
		hits = append(hits, SearchHit{
			Number:   tk.Number,
			Status:   tk.Status,
			Type:     tk.Type,
			Priority: tk.Priority,
			Project:  tk.Project,
			Title:    tk.Title,
			Location: loc,
			Sections: sections,
			Snippet:  snippet,
		})
	}
	return hits, warns
}

func matchSearchFilters(tk *domain.Ticket, q SearchQuery) bool {
	if q.Status != "" && tk.Status != q.Status {
		return false
	}
	if q.Type != "" && tk.Type != q.Type {
		return false
	}
	if q.Priority != "" && tk.Priority != q.Priority {
		return false
	}
	if q.Project != "" && tk.Project != q.Project {
		return false
	}
	return true
}

func lowerSearchTerms(terms []string) []string {
	out := make([]string, 0, len(terms))
	for _, term := range terms {
		if term != "" {
			out = append(out, strings.ToLower(term))
		}
	}
	return out
}

func ticketSearchSections(tk *domain.Ticket) []searchSection {
	return []searchSection{
		{id: "title", text: tk.Title},
		{id: "summary", text: strings.Join(tk.Brief, "\n")},
		{id: "details", text: tk.Details},
		{id: "user-comments", text: tk.UserComments},
		{id: "comments", text: tk.Comments},
		{id: "journal", text: journalSearchText(tk.Journal)},
		{id: "meta", text: metaSearchText(tk)},
	}
}

func journalSearchText(entries []domain.JournalEntry) string {
	var lines []string
	for _, e := range entries {
		lines = append(lines, e.Comment, e.Who, string(e.From), string(e.To))
		if !e.At.IsZero() {
			lines = append(lines, e.At.Format("2006-01-02"))
		}
	}
	return strings.Join(lines, "\n")
}

func metaSearchText(tk *domain.Ticket) string {
	lines := []string{
		fmt.Sprintf("T-%04d", tk.Number),
		string(tk.Status),
		string(tk.Type),
		string(tk.Priority),
		tk.Project,
		tk.Who,
		tk.Tool,
	}
	if !tk.Created.IsZero() {
		lines = append(lines, tk.Created.Format("2006-01-02"))
	}
	return strings.Join(lines, "\n")
}

func matchTicketSections(tk *domain.Ticket, terms []string) ([]string, string, bool) {
	if len(terms) == 0 {
		return []string{}, "", true
	}
	sections := ticketSearchSections(tk)
	lowered := make([]string, len(sections))
	for i, sec := range sections {
		lowered[i] = strings.ToLower(sec.text)
	}
	if !allTermsInSections(lowered, terms) {
		return nil, "", false
	}
	matched := make([]string, 0, len(sections))
	for i, sec := range sections {
		if hasAnySearchTerm(lowered[i], terms) {
			matched = append(matched, sec.id)
		}
	}
	return matched, searchSnippet(sections, terms), true
}

func allTermsInSections(lowered []string, terms []string) bool {
	for _, term := range terms {
		found := false
		for _, text := range lowered {
			if strings.Contains(text, term) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func hasAnySearchTerm(lowerText string, terms []string) bool {
	for _, term := range terms {
		if strings.Contains(lowerText, term) {
			return true
		}
	}
	return false
}

func searchSnippet(sections []searchSection, terms []string) string {
	for _, sec := range sections {
		for _, line := range strings.Split(sec.text, "\n") {
			if line == "" {
				continue
			}
			if hasAnySearchTerm(strings.ToLower(line), terms) {
				return strings.TrimSpace(line)
			}
		}
	}
	return ""
}
