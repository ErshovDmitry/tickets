package domain

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"
)

// WHY: the H1 line and every meta row are single-line slots, and Parse
// strips one trailing CR as part of the EOL, so a head value carrying CR or
// LF would come back changed (or split the line) on the next parse; this
// error refuses the rewrite and keeps the file bytes intact instead.
type UnrepresentableHeadValueError struct {
	Number int
	Field  string
	Value  string
}

func (e *UnrepresentableHeadValueError) Error() string {
	return fmt.Sprintf(
		"domain: ticket file T-%04d-*.md: field %s contains CR or LF (\"%s\"), which the file format cannot represent; refusing to rewrite",
		e.Number, e.Field, escapeHeadValue(e.Value))
}

// WHY: a Created-prefixed stray line failed the meta grammar, so Render
// cannot reproduce the source bytes and refuses the rewrite (T-0017).
type DegenerateHeadMetaError struct {
	Number int
	Field  string
	Line   string
}

func (e *DegenerateHeadMetaError) Error() string {
	return fmt.Sprintf(
		"domain: ticket file T-%04d-*.md: meta line %s is malformed (\"%s\"); refusing to rewrite",
		e.Number, e.Field, escapeHeadValue(e.Line))
}

func escapeHeadValue(v string) string {
	const maxLen = 64
	if len(v) > maxLen {
		cut := maxLen
		for cut > 0 && !utf8.RuneStart(v[cut]) {
			cut--
		}
		v = v[:cut] + "..."
	}
	v = strings.ReplaceAll(v, "\r", `\r`)
	return strings.ReplaceAll(v, "\n", `\n`)
}

func unrepresentableHeadField(t *Ticket) (field, value string, found bool) {
	for _, f := range [...]struct{ name, value string }{
		{"Title", t.Title},
		{"Type", string(t.Type)},
		{"Status", string(t.Status)},
		{"Priority", string(t.Priority)},
		{"Project", t.Project},
		{"Tool", t.Tool},
		{"Who", t.Who},
	} {
		if strings.ContainsAny(f.value, "\r\n") {
			return f.name, f.value, true
		}
	}
	return "", "", false
}

// WHY: the refusal fires before a single byte is emitted, so no caller can
// replace a ticket file with a lossy rendering; parsed-unrepresentable
// fields come first because a caller may already have overwritten the field
// (the filename is authoritative for Status) while the disk bytes would
// still be lost by the rewrite.
func rejectUnrepresentableHead(t *Ticket) error {
	if len(t.RawTemplates.HeadLossy) > 0 {
		v := t.RawTemplates.HeadLossy[0]
		return &UnrepresentableHeadValueError{Number: t.Number, Field: v.field, Value: v.value}
	}
	if len(t.RawTemplates.HeadMalformed) > 0 {
		// WHY: checked after HeadLossy so CR/LF losses keep the C1 refusal;
		// a malformed Created line is refused before any output byte (T-0017).
		v := t.RawTemplates.HeadMalformed[0]
		return &DegenerateHeadMetaError{Number: t.Number, Field: v.field, Line: v.value}
	}
	field, value, found := unrepresentableHeadField(t)
	if !found {
		return nil
	}
	return &UnrepresentableHeadValueError{Number: t.Number, Field: field, Value: value}
}

// normalizeDetails returns s without its trailing LF bytes. Renderers add
// their own "\n\n" separator after the details payload, so trailing LF would
// otherwise produce a triple newline (markdownlint MD012). Only LF is
// trimmed: CR of a CRLF payload, spaces and all other bytes are preserved.
func normalizeDetails(s string) string {
	return strings.TrimRight(s, "\n")
}

// Render re-emits the canonical markdown for the ticket and appends unknown
// (manual) bytes after the journal section.
//
// WHY: rendering into a bytes.Buffer cannot fail, so the returned error is
// reserved for a head value the file format cannot represent
// (UnrepresentableHeadValueError) — a rewrite refuses instead of losing bytes.
func Render(t *Ticket, unknown []byte) ([]byte, error) {
	if err := rejectUnrepresentableHead(t); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	d := getDict(t.Lang)
	writeHeadline(&b, t)
	writeMetaBlock(&b, t, d)
	writeHeadStray(&b, t)
	writeSummary(&b, t, d)
	writeDetails(&b, t, d)
	writeBodySection(&b, t, secNameUserComments, d.headers[2], t.bodyRawOr(secNameUserComments, t.UserComments))
	writeBodySection(&b, t, secNameComments, d.headers[3], t.bodyRawOr(secNameComments, t.Comments))
	writeJournal(&b, t, d)
	b.Write(unknown)
	return b.Bytes(), nil
}

func writeHeadline(b *bytes.Buffer, t *Ticket) {
	// H1 line is always the same format.
	fmt.Fprintf(b, "# T-%04d · %s: %s\n\n", t.Number, t.Type, t.Title)
}

func writeMetaBlock(b *bytes.Buffer, t *Ticket, d *dict) {
	// Meta lines: prefer raw segments — literal text around the value slots
	// captured at Parse time (T-0036). Segments contain no printf
	// placeholders, so a literal "%s" in a user free suffix or value is
	// emitted verbatim. Absent entries emit the dict form.
	writeMetaField(b, t, "Status", string(t.Status), d.statusFmt)
	writeMetaField(b, t, "Priority", string(t.Priority), d.priorityFmt)
	writeCreatedField(b, t, d)
	writeMetaField(b, t, "Project", t.Project, d.projectFmt)
	// The Tool slot is optional (T-0263): an empty Tool emits no line at
	// all — the guard covers both the raw segment and the dict emission —
	// so a store without the slot stays byte-canonical.
	if t.Tool != "" {
		writeMetaField(b, t, "Tool", t.Tool, d.toolFmt)
	}
	b.WriteString("\n")
}

func writeMetaField(b *bytes.Buffer, t *Ticket, key, value, dictFmt string) {
	if seg, ok := t.RawTemplates.Meta[key]; ok {
		b.WriteString(seg.Prefix)
		b.WriteString(value)
		b.WriteString(seg.Suffix)
		b.WriteString("\n")
	} else {
		fmt.Fprintf(b, dictFmt+"\n", value)
	}
}

func writeCreatedField(b *bytes.Buffer, t *Ticket, d *dict) {
	ts := t.Created.Format(tsLayout)
	if seg, ok := t.RawTemplates.Meta["Created"]; ok {
		b.WriteString(seg.Prefix)
		b.WriteString(ts)
		b.WriteString(seg.Middle)
		b.WriteString(t.Who)
		b.WriteString(seg.Suffix)
		b.WriteString("\n")
	} else {
		fmt.Fprintf(b, d.createdFmt+"\n", ts, t.Who)
	}
}

func writeHeadStray(b *bytes.Buffer, t *Ticket) {
	// Head-strays anchor right after the metadata block, before the
	// Summary header (T-0166).
	if len(t.HeadStray) > 0 {
		b.WriteString(strings.Join(t.HeadStray, "\n"))
		b.WriteString("\n\n")
	}
}

func writeSectionHeader(b *bytes.Buffer, t *Ticket, name sectionName, dictHeader string) {
	// Section headers: prefer raw templates, else dict. Every header is
	// followed by a blank line (MD022 blanks-around-headings).
	if raw, ok := t.RawTemplates.Headers[name]; ok {
		b.WriteString(raw)
	} else {
		b.WriteString(dictHeader)
	}
	b.WriteString("\n\n")
}

func writeSummary(b *bytes.Buffer, t *Ticket, d *dict) {
	writeSectionHeader(b, t, secNameSummary, d.headers[0])
	// Raw sidecar (T-0245): re-emit the captured bytes only while the
	// public value still equals the snapshot; otherwise the current value.
	if len(t.Brief) > 0 {
		b.WriteString(t.bodyRawOr(secNameSummary, strings.Join(t.Brief, "\n")))
		b.WriteString("\n\n")
	} else {
		fmt.Fprintf(b, "%s\n\n", t.Title)
	}
}

func writeDetails(b *bytes.Buffer, t *Ticket, d *dict) {
	writeSectionHeader(b, t, secNameDetails, d.headers[1])
	// Only trailing LF bytes are normalized away: the separator below is
	// added unconditionally, so a payload keeping its trailing LF would
	// emit three consecutive newlines (markdownlint MD012). CR, spaces and
	// every other byte stay verbatim, and t.Details itself is not mutated.
	if details := normalizeDetails(t.bodyRawOr(secNameDetails, t.Details)); details != "" {
		b.WriteString(details)
	} else {
		b.WriteString(d.detailsStub)
	}
	b.WriteString("\n\n")
}

func writeBodySection(b *bytes.Buffer, t *Ticket, name sectionName, dictHeader, body string) {
	writeSectionHeader(b, t, name, dictHeader)
	// Empty section renders the bare header: the long placeholder is no
	// longer emitted (plan "User comments" Option A) — new tickets create
	// the section empty. Legacy files holding the placeholder still parse
	// to "" via isStubLine. Note: the shorter T-0034 stub variant is NOT
	// an isStubLine match and stays content by design.
	// Separator after content: a non-empty section ends with a blank line
	// before the next header; an empty section needs nothing — the header
	// already emitted its own trailing blank line.
	if body != "" {
		b.WriteString(body)
		b.WriteString("\n\n")
	}
}

func writeJournal(b *bytes.Buffer, t *Ticket, d *dict) {
	writeSectionHeader(b, t, secNameJournal, d.headers[4])
	for _, e := range t.Journal {
		writeJournalLine(b, e, t.Lang)
	}
}
