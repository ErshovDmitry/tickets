package domain

// MatchSectionHeaderToken is the single recognition seam for section headers:
// both the ticket parser and the index recognize headers through it, so their
// dictionaries and rules cannot drift apart. It returns the canonical section
// token (SectionToken) and ok=false for an unrecognized header.
func MatchSectionHeaderToken(line string) (string, bool) {
	name, _, _, ok := matchSectionHeader(line)
	if !ok {
		return "", false
	}
	return SectionToken(name), true
}

// IsTicketHeader reports whether line is the ticket H1 header, using the
// parser's own h1Re pattern instead of duplicating it. It is the single seam
// shared by the parser and the index for recognizing the title line.
func IsTicketHeader(line string) bool {
	return h1Re.MatchString(line)
}
