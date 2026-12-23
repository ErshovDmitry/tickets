package domain

import (
	"bytes"
	"regexp"
	"time"
)

// tsLayout is the timestamp format used everywhere in ticket files.
const tsLayout = "2006-01-02 15:04"

var (
	h1Re = regexp.MustCompile(`^# T-(\d+) · (\S+): (.*)$`)
)

type section uint8

const (
	secHead section = iota // H1 + metadata block
	// secHeadStray: head after an unrecognized "## " header (D1). No H1 or
	// meta capture happens here; every line lands in Ticket.HeadStray until
	// a recognized section header.
	secHeadStray
	// secBrief: inside "## Summary". The body lines are captured into
	// Ticket.Brief (T-0166); a duplicate own header stays brief verbatim.
	secBrief
	secDetails      // inside "## Details"
	secUserComments // inside "## User comments" (T-0035)
	secComments     // inside "## Comments" (T-0032, no bash-era counterpart)
	secJournal      // inside "## Journal"
)

// headFlags tracks the only facts the head zone needs about structural
// blanks (C2-1; final blank policy T-0166 CFF-1/CFF-2):
//
//	(i)   the FIRST strictly-empty blank right after the H1 and the first
//	      right after the metadata block are structural: markup, dropped
//	      ALWAYS, even when strays were captured before (C2-1);
//	(ii)  a strictly-empty blank BEFORE the H1 / metadata block is
//	      markup: dropped, it never opens a stray series — and the
//	      WHOLE blank run right after a dropped "# " line (D2) is
//	      markup too (afterDroppedH1 is not one-shot: dropping only
//	      the first blank would let the second reopen the series with
//	      a leading "" and Render would print "\n\n\n" (MD012)).
//	      Rationale: HeadStray starting with "" would make Render
//	      print two consecutive blanks (MD012) the source never had;
//	(iii) a strictly-empty blank INSIDE a stray series is verbatim
//	      content and stays (T-0035);
//	(iv)  a strictly-empty blank TRAILING the stray series (before the
//	      next header) is the separator Render re-emits after the
//	      strays: finish trims that run, like every section body.
//
// Rules apply in order (i)→(ii)→(iii)→(iv): (iii) matches only blanks
// INSIDE an already-open stray series, so it never overrides a still-
// pending structural blank (i); (ii) matches only blanks that would
// OPEN the series (before the H1 / metadata block, right after a
// dropped "# " line), so once the series is open (iii) keeps blanks
// verbatim even right after a dropped "# " line.
//
// A whitespace-only line is never structural: it is content.
type headFlags struct {
	h1BlankPending   bool // next strictly-empty blank closes the H1 position: drop it (i)
	metaBlankPending bool // next strictly-empty blank closes the metadata block: drop it (i)
	h1Seen           bool // a valid H1 was accepted; later ones are dropped (D2)
	metaSeen         bool // at least one metadata block line was captured
	strayOpen        bool // stray content captured: blanks are verbatim content (iii)
	afterDroppedH1   bool // a dropped "# " line was seen (D2): the WHOLE blank run after it is markup (ii); stays set until H1/meta/openStray, not one-shot
}

// Parse reads ticket markdown tolerantly: it never fails, missing or
// malformed parts become zero values, and any manual bytes after the last
// recognized journal line are preserved verbatim in Ticket.Unknown (also
// returned as the second result). Inside "## Журнал" blank lines are
// deferred, not terminating: a recognized section header after the journal
// resumes parsing (a repeated Journal header merges its entries and sets
// Ticket.JournalDup), while the first non-blank, non-header line still ends
// the recognized tail — Unknown starts at any pending blank run, EXCEPT the
// single strictly empty line Render emits right after the first Journal
// header (MD022): that one is markup, not content, and is swallowed, keeping
// a ticket with an empty journal byte-stable across parse/render cycles. A
// whitespace-only line is NOT that markup: it stays verbatim in Unknown. A
// pending blank run at EOF becomes Unknown too, so trailing blank bytes
// survive (blanks after the LAST journal entry included).
func Parse(data []byte) (*Ticket, []byte, error) {
	p := newParseState(data)
	for pos := 0; pos < len(data); {
		start, end := lineBounds(data, pos)
		pos = end
		line := string(trimEOL(data[start:end]))
		rawLine := string(bytes.TrimSuffix(data[start:end], []byte("\n")))
		if p.sec == secJournal {
			unknown, stop := p.journalLine(data, start, line)
			if !stop {
				continue
			}
			p.t.Unknown = unknown
			p.finish()
			return p.t, p.t.Unknown, nil
		}
		p.bodyLine(line, rawLine)
	}
	if p.blankRunStart >= 0 {
		p.t.Unknown = data[p.blankRunStart:]
	}
	p.finish()
	return p.t, p.t.Unknown, nil
}

func lineBounds(data []byte, pos int) (start, end int) {
	start = pos
	if i := bytes.IndexByte(data[pos:], '\n'); i >= 0 {
		end = pos + i + 1
	} else {
		end = len(data)
	}
	return start, end
}

func trimEOL(line []byte) []byte {
	line = bytes.TrimSuffix(line, []byte("\n"))
	return bytes.TrimSuffix(line, []byte("\r"))
}

func parseTS(s string) time.Time {
	t, err := time.Parse(tsLayout, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// Blank predicates for the structural trims (T-0245). The two line views
// of one body disagree by design: public slices hold trimEOL'd lines, so a
// blank is exactly "" — a lone "\r" is REAL content that came from a raw
// "\r\r\n" line and must survive. Raw sidecar lines keep their CR byte,
// so there a lone "\r" IS the CRLF blank. Whitespace-only lines stay
// content in both views.
func lineBlank(line string) bool { return line == "" }

func lineBlankOrCR(line string) bool { return line == "" || line == "\r" }

// trimTrailing drops the trailing run of lines the predicate calls blank.
func trimTrailing(lines []string, blank func(string) bool) []string {
	for len(lines) > 0 && blank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// trimLeadingOne drops AT MOST ONE blank line at the start of a section
// body: exactly the blank line Render emits after each section header
// (MD022) must not become content on the next parse. Every further leading
// blank line is content and stays verbatim — the free "## Comments"
// section is byte-verbatim (T-0035).
func trimLeadingOne(lines []string, blank func(string) bool) []string {
	if len(lines) > 0 && blank(lines[0]) {
		return lines[1:]
	}
	return lines
}

// Public wrappers: a lone "\r" is content, never a structural blank.
func trimTrailingEmpty(lines []string) []string { return trimTrailing(lines, lineBlank) }

func trimLeadingOneEmpty(lines []string) []string { return trimLeadingOne(lines, lineBlank) }

// Raw-sidecar wrappers: a lone "\r" is the CRLF blank the LF-only split
// left behind, so the sidecar trims it exactly like "".
func trimTrailingEmptyRaw(lines []string) []string { return trimTrailing(lines, lineBlankOrCR) }

func trimLeadingOneEmptyRaw(lines []string) []string { return trimLeadingOne(lines, lineBlankOrCR) }
