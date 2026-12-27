package index

import (
	"bytes"

	"ticket/internal/domain"
)

const (
	sectionTitle = "title"
	sectionOther = "other"
)

// Section is one section of a raw ticket file: its canonical identifier
// (title, summary, details, user-comments, comments, journal or other) and
// its body lines in file order, without EOL bytes and without the header line.
type Section struct {
	ID    string
	Lines []string
}

// SplitSections splits raw ticket bytes into sections in file order. It scans
// LF lines, stripping only the trailing LF and one CR (like domain.trimEOL),
// and never modifies raw. Before the first "## " line the first H1 found via
// domain.IsTicketHeader becomes a single-line "title" section; metadata and
// other head text are not indexed. Every "## " line opens a new section whose
// ID comes from domain.MatchSectionHeaderToken, or "other" when the parser
// does not recognize the header; the header line itself is not part of Lines.
// Empty, repeated and unknown sections are kept as separate elements.
func SplitSections(raw []byte) []Section {
	var sections []Section
	titleSeen := false
	inBody := false
	for _, line := range splitLines(raw) {
		if !inBody {
			if len(line) >= 3 && line[:3] == "## " {
				inBody = true
			} else if domain.IsTicketHeader(line) {
				if !titleSeen {
					titleSeen = true
					sections = append(sections, Section{ID: sectionTitle, Lines: []string{line}})
				}
				continue
			} else {
				continue
			}
		}
		if len(line) >= 3 && line[:3] == "## " {
			sections = append(sections, Section{ID: headerID(line), Lines: []string{}})
			continue
		}
		last := len(sections) - 1
		sections[last].Lines = append(sections[last].Lines, line)
	}
	return sections
}

func headerID(line string) string {
	if token, ok := domain.MatchSectionHeaderToken(line); ok {
		return token
	}
	return sectionOther
}

func splitLines(raw []byte) []string {
	var lines []string
	for pos := 0; pos < len(raw); {
		end := len(raw)
		if i := bytes.IndexByte(raw[pos:], '\n'); i >= 0 {
			end = pos + i + 1
		}
		line := bytes.TrimSuffix(raw[pos:end], []byte("\n"))
		line = bytes.TrimSuffix(line, []byte("\r"))
		lines = append(lines, string(line))
		pos = end
	}
	return lines
}
