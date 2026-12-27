package index

import (
	"sort"
	"strings"
	"unicode"
)

// Posting points at one source line of a record: indices into the input
// []Record, its Record.Sections and the section's Lines.
type Posting struct {
	Record  int
	Section int
	Line    int
}

// Postings is an inverted word index: unique words in sorted order and the
// postings list of every word in build (file) order.
type Postings struct {
	Words  []string
	ByWord map[string][]Posting
}

// tokenize splits text into maximal letter/digit runs lowered with
// strings.ToLower; punctuation, underscores and blank input yield no tokens.
func tokenize(text string) []string {
	var tokens []string
	var buf []rune
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			buf = append(buf, r)
			continue
		}
		if len(buf) > 0 {
			tokens = append(tokens, strings.ToLower(string(buf)))
			buf = buf[:0]
		}
	}
	if len(buf) > 0 {
		tokens = append(tokens, strings.ToLower(string(buf)))
	}
	return tokens
}

// BuildPostings indexes the title line and every body line of every record,
// including empty, repeated and "other" sections; blank lines yield no words.
func BuildPostings(records []Record) *Postings {
	p := &Postings{ByWord: make(map[string][]Posting)}
	for ri, rec := range records {
		for si, sec := range rec.Sections {
			for li, line := range sec.Lines {
				for _, word := range tokenize(line) {
					post := Posting{Record: ri, Section: si, Line: li}
					if _, ok := p.ByWord[word]; !ok {
						p.Words = append(p.Words, word)
					}
					p.ByWord[word] = append(p.ByWord[word], post)
				}
			}
		}
	}
	sort.Strings(p.Words)
	return p
}

// Prefix returns the union of postings of all words starting with prefix,
// matched case-insensitively; an empty prefix yields no postings.
func (p *Postings) Prefix(prefix string) []Posting {
	needle := strings.ToLower(prefix)
	if needle == "" {
		return nil
	}
	lo := sort.SearchStrings(p.Words, needle)
	hi := lo
	for hi < len(p.Words) && strings.HasPrefix(p.Words[hi], needle) {
		hi++
	}
	var result []Posting
	seen := make(map[Posting]bool)
	for _, word := range p.Words[lo:hi] {
		for _, post := range p.ByWord[word] {
			if !seen[post] {
				seen[post] = true
				result = append(result, post)
			}
		}
	}
	return result
}
