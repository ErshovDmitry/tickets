package index

import (
	"cmp"
	"slices"
	"strings"
)

// Hit is one search result; it is separate from store.SearchHit and carries MVP JSON names.
type Hit struct {
	Number   string   `json:"number"`
	Status   string   `json:"status"`
	Where    string   `json:"where"`
	Type     string   `json:"type"`
	Title    string   `json:"title"`
	Sections []string `json:"sections"`
	Snippet  string   `json:"snippet"`
}

// Query holds already validated search terms and filters.
type Query struct {
	Terms    []string
	Type     string
	Priority string
	Project  string
	Status   string
	Where    []string
}

// Search matches every query term as a word prefix; p is built from records in order.
func Search(records []Record, p *Postings, q Query) []Hit {
	words := tokenize(strings.Join(q.Terms, " "))
	hits := []Hit{}
	if len(words) == 0 {
		return hits
	}
	matches, ok := matchRecords(p, words)
	if !ok {
		return hits
	}
	for ri, rec := range records {
		posts, found := matches[ri]
		if found && matchFilters(rec, q) {
			hits = append(hits, buildHit(rec, posts))
		}
	}
	slices.SortStableFunc(hits, func(a, b Hit) int {
		return cmp.Or(cmp.Compare(whereRank(a.Where), whereRank(b.Where)), cmp.Compare(a.Number, b.Number))
	})
	return hits
}

func matchRecords(p *Postings, words []string) (map[int][]Posting, bool) {
	byWord := make([]map[int][]Posting, len(words))
	for i, word := range words {
		posts := p.Prefix(word)
		if len(posts) == 0 {
			return nil, false
		}
		grouped := make(map[int][]Posting)
		for _, post := range posts {
			grouped[post.Record] = append(grouped[post.Record], post)
		}
		byWord[i] = grouped
	}
	matched := make(map[int][]Posting)
	for ri, first := range byWord[0] {
		joined := slices.Clone(first)
		found := true
		for _, group := range byWord[1:] {
			other, ok := group[ri]
			if !ok {
				found = false
				break
			}
			joined = append(joined, other...)
		}
		if found {
			matched[ri] = joined
		}
	}
	return matched, true
}

func matchFilters(rec Record, q Query) bool {
	if q.Status != "" && rec.Status != q.Status {
		return false
	}
	if q.Type != "" && rec.Type != q.Type {
		return false
	}
	if q.Priority != "" && rec.Priority != q.Priority {
		return false
	}
	if q.Project != "" && rec.Project != q.Project {
		return false
	}
	return whereEnabled(rec.Where, q.Where)
}

func whereEnabled(where string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	return slices.Contains(allowed, where)
}

func whereRank(where string) int {
	switch where {
	case "archive":
		return 1
	case "deleted":
		return 2
	default:
		return 0
	}
}

func buildHit(rec Record, posts []Posting) Hit {
	sections, snippet := describeMatches(rec, posts)
	return Hit{
		Number:   rec.Number,
		Status:   rec.Status,
		Where:    rec.Where,
		Type:     rec.Type,
		Title:    rec.Title,
		Sections: sections,
		Snippet:  snippet,
	}
}

func describeMatches(rec Record, posts []Posting) ([]string, string) {
	slices.SortFunc(posts, func(a, b Posting) int {
		return cmp.Or(cmp.Compare(a.Section, b.Section), cmp.Compare(a.Line, b.Line))
	})
	sections := []string{}
	seen := make(map[string]bool)
	for _, post := range posts {
		id := rec.Sections[post.Section].ID
		if !seen[id] {
			seen[id] = true
			sections = append(sections, id)
		}
	}
	first := posts[0]
	return sections, rec.Sections[first.Section].Lines[first.Line]
}
