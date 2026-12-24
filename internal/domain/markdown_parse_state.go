package domain

import "strings"

// WHY: T-0006 — Parse exceeded the function-size gate; the per-line journal
// and body steps move onto one explicit state value so Parse stays a loop.
type parseState struct {
	t                  *Ticket
	details            []string
	userComments       []string
	comments           []string
	rawDetails         []string
	rawUserComments    []string
	rawComments        []string
	rawBrief           []string
	sec                section
	flags              headFlags
	seenJournal        bool
	journalHeaderBlank bool
	// WHY: T-0006 — a pending blank run is an explicit flag, not a sentinel
	// offset: a sentinel makes every "is a run pending" comparison a boundary
	// on an offset no journal line can ever produce, which no test can kill.
	blankRunOpen  bool
	blankRunStart int
}

// WHY: T-0006 — the state constructor keeps Parse a loop; the language is
// detected first (LOCK D4) and the pending blank run starts closed.
func newParseState(data []byte) *parseState {
	t := &Ticket{
		RawTemplates: rawTemplates{
			Headers: make(map[sectionName]string),
			Meta:    make(map[string]metaSegments),
			Bodies:  make(map[sectionName]rawBody),
		},
	}
	t.Lang = detectLang(data)
	return &parseState{t: t, sec: secHead}
}

// WHY: T-0006 — Parse exceeded the function-size gate; the in-journal line
// step is a method of the parse state. stop=true
// means the recognized tail ended: the returned bytes become Ticket.Unknown
// and the caller finalizes the body exactly as in the normal path, otherwise
// a manual journal tail renders an empty stub (round-trip regression fixed
// during integration).
func (p *parseState) journalLine(data []byte, start int, line string) ([]byte, bool) {
	if p.journalHeaderBlank {
		// Exactly one STRICTLY empty line after the first journal
		// header is the MD022 blank Render prints: swallow it rather
		// than start a pending blank run. A whitespace-only line is
		// content and starts that run verbatim.
		p.journalHeaderBlank = false
		if line == "" {
			return nil, false
		}
	}
	if strings.TrimSpace(line) == "" {
		if !p.blankRunOpen {
			p.blankRunOpen = true
			p.blankRunStart = start
		}
		return nil, false
	}
	if name, _, _, ok := matchSectionHeader(line); ok {
		p.blankRunOpen = false
		if name == secNameJournal {
			p.t.JournalDup = true
			return nil, false
		}
		p.t.RawTemplates.Headers[name] = line
		p.sec = sectionFor(string(name))
		return nil, false
	}
	if !appendJournalLine(p.t, line) {
		if p.blankRunOpen {
			start = p.blankRunStart
		}
		return data[start:], true
	}
	p.blankRunOpen = false
	return nil, false
}

// WHY: T-0006 — the out-of-journal line step of Parse, split out for the
// function-size gate; it mirrors the absorbLine append into the raw sidecar
// capture (T-0245).
func (p *parseState) bodyLine(line, rawLine string) {
	d0, u0, c0, b0 := len(p.details), len(p.userComments), len(p.comments), len(p.t.Brief)
	p.sec = absorbLine(p.t, &p.details, &p.userComments, &p.comments, p.sec, line, &p.flags)
	appendRaw(&p.rawDetails, len(p.details) != d0, rawLine)
	appendRaw(&p.rawUserComments, len(p.userComments) != u0, rawLine)
	appendRaw(&p.rawComments, len(p.comments) != c0, rawLine)
	appendRaw(&p.rawBrief, len(p.t.Brief) != b0, rawLine)
	if p.sec == secJournal {
		// A Journal header reached from any non-journal section (head,
		// brief, details, user comments, comments) is the first or a
		// repeat journal: flag repeats so the store can warn, same as
		// the in-journal adjacent-dup branch above (T-0070 F1).
		if p.seenJournal {
			// A repeated journal header (adjacent or not) never raises the
			// blank-flag: the blank line after it is separators/content.
			p.t.JournalDup = true
		} else {
			p.seenJournal = true
			p.journalHeaderBlank = true
		}
	}
}

// WHY: T-0006 — the finalize step of Parse, split out for the function-size
// gate. It finalizes every body section: at most ONE leading blank line is
// trimmed alongside trailing ones — Render emits exactly one blank line after
// each section header (MD022), and without that trim the blank would be
// re-absorbed as content and accumulate one extra blank per parse/render round
// trip. Any FURTHER leading blank lines are content and stay verbatim (T-0035:
// the "## Comments" section is byte-verbatim).
func (p *parseState) finish() {
	t := p.t
	t.Details = strings.Join(trimTrailingEmpty(trimLeadingOneEmpty(p.details)), "\n")
	if isStubLine(strings.TrimLeft(t.Details, "\n")) {
		t.Details = "" // stub from any dict means empty Details
	}
	t.storeParsedBody(secNameDetails, p.rawDetails, t.Details)
	t.UserComments = strings.Join(trimTrailingEmpty(trimLeadingOneEmpty(p.userComments)), "\n")
	if isStubLine(strings.TrimLeft(t.UserComments, "\n")) {
		// Placeholder means no user remarks. Known limitation (by
		// design): user text byte-identical to the stub is treated
		// the same.
		t.UserComments = ""
	}
	t.storeParsedBody(secNameUserComments, p.rawUserComments, t.UserComments)
	// The free-form "## Comments (Комментарии)" section has no stub: only
	// ONE leading blank line is trimmed — the one Render prints after the
	// header (MD022). Any further leading blank line is content and stays
	// byte-verbatim (T-0035).
	t.Comments = strings.Join(trimTrailingEmpty(trimLeadingOneEmpty(p.comments)), "\n")
	t.storeParsedBody(secNameComments, p.rawComments, t.Comments)
	// Head-strays: strictly-empty blanks INSIDE the stray series are
	// verbatim content and stay (rule iii, T-0035); only a TRAILING
	// run of strictly-empty blanks is trimmed (rule iv) — Render
	// re-emits that separator after the strays itself, so keeping it
	// would add a blank per round trip. Blanks could only lead the
	// series here when the head already captured H1 + metadata with
	// no dropped "# " line in between; every other leading blank was
	// dropped as markup at parse time (rules i/ii, CFF-1), so no
	// leading-blank trim is needed. An empty result stays nil so
	// Render emits nothing.
	t.HeadStray = trimTrailingEmpty(t.HeadStray)
	if len(t.HeadStray) == 0 {
		t.HeadStray = nil
	}
	t.Brief = trimTrailingEmpty(trimLeadingOneEmpty(t.Brief))
	if len(t.Brief) == 0 {
		t.Brief = nil
	}
	t.storeParsedBody(secNameSummary, p.rawBrief, strings.Join(t.Brief, "\n"))
}
