package domain

import (
	"bytes"
	"fmt"
	"strings"
)

// UnrepresentableHeadValueError refuses a rewrite whose head value cannot
// survive the file format: the H1 line and every meta row are single-line
// slots, and Parse strips one trailing CR as part of the EOL, so a value
// carrying CR or LF would come back changed (or split the line) on the
// next parse. Refusing keeps the file bytes intact instead of losing them.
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

// escapeHeadValue renders a head value as one printable error line.
func escapeHeadValue(v string) string {
	const maxLen = 64
	if len(v) > maxLen {
		v = v[:maxLen] + "..."
	}
	v = strings.ReplaceAll(v, "\r", `\r`)
	return strings.ReplaceAll(v, "\n", `\n`)
}

// unrepresentableHeadField reports the first head value (in emitted order)
// that Render cannot write without losing bytes.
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

// rejectUnrepresentableHead fails a rewrite before a single byte is
// emitted, so no caller can replace a ticket file with a lossy rendering.
// Parsed-unrepresentable fields come first: a caller may already have
// overwritten such a field (the filename is authoritative for Status), but
// the bytes on disk would still be lost by the rewrite.
func rejectUnrepresentableHead(t *Ticket) error {
	if len(t.RawTemplates.HeadLossy) > 0 {
		v := t.RawTemplates.HeadLossy[0]
		return &UnrepresentableHeadValueError{Number: t.Number, Field: v.field, Value: v.value}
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
// (manual) bytes after the journal section. Rendering into a bytes.Buffer
// cannot fail; the error is reserved for a head value the file format
// cannot represent (UnrepresentableHeadValueError), so a rewrite refuses
// instead of losing bytes.
func Render(t *Ticket, unknown []byte) ([]byte, error) {
	if err := rejectUnrepresentableHead(t); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	d := getDict(t.Lang)

	// H1 line is always the same format.
	fmt.Fprintf(&b, "# T-%04d · %s: %s\n\n", t.Number, t.Type, t.Title)

	// Meta lines: prefer raw segments — literal text around the value slots
	// captured at Parse time (T-0036). Segments contain no printf
	// placeholders, so a literal "%s" in a user free suffix or value is
	// emitted verbatim. Absent entries emit the dict form.
	if seg, ok := t.RawTemplates.Meta["Status"]; ok {
		b.WriteString(seg.Prefix)
		b.WriteString(string(t.Status))
		b.WriteString(seg.Suffix)
		b.WriteString("\n")
	} else {
		fmt.Fprintf(&b, d.statusFmt+"\n", t.Status)
	}
	if seg, ok := t.RawTemplates.Meta["Priority"]; ok {
		b.WriteString(seg.Prefix)
		b.WriteString(string(t.Priority))
		b.WriteString(seg.Suffix)
		b.WriteString("\n")
	} else {
		fmt.Fprintf(&b, d.priorityFmt+"\n", t.Priority)
	}
	if seg, ok := t.RawTemplates.Meta["Created"]; ok {
		b.WriteString(seg.Prefix)
		b.WriteString(t.Created.Format(tsLayout))
		b.WriteString(seg.Middle)
		b.WriteString(t.Who)
		b.WriteString(seg.Suffix)
		b.WriteString("\n")
	} else {
		fmt.Fprintf(&b, d.createdFmt+"\n", t.Created.Format(tsLayout), t.Who)
	}
	if seg, ok := t.RawTemplates.Meta["Project"]; ok {
		b.WriteString(seg.Prefix)
		b.WriteString(string(t.Project))
		b.WriteString(seg.Suffix)
		b.WriteString("\n")
	} else {
		fmt.Fprintf(&b, d.projectFmt+"\n", t.Project)
	}
	// The Tool slot is optional (T-0263): an empty Tool emits no line at
	// all — the guard covers both the raw segment and the dict emission —
	// so a store without the slot stays byte-canonical.
	if t.Tool != "" {
		if seg, ok := t.RawTemplates.Meta["Tool"]; ok {
			b.WriteString(seg.Prefix)
			b.WriteString(t.Tool)
			b.WriteString(seg.Suffix)
			b.WriteString("\n")
		} else {
			fmt.Fprintf(&b, d.toolFmt+"\n", t.Tool)
		}
	}
	b.WriteString("\n")

	// Head-strays anchor right after the metadata block, before the
	// Summary header (T-0166).
	if len(t.HeadStray) > 0 {
		b.WriteString(strings.Join(t.HeadStray, "\n"))
		b.WriteString("\n\n")
	}

	// Section headers: prefer raw templates, else dict. Every header is
	// followed by a blank line (MD022 blanks-around-headings).
	if raw, ok := t.RawTemplates.Headers[secNameSummary]; ok {
		b.WriteString(raw)
		b.WriteString("\n\n")
	} else {
		b.WriteString(d.headers[0])
		b.WriteString("\n\n")
	}
	// Raw sidecar (T-0245): re-emit the captured bytes only while the
	// public value still equals the snapshot; otherwise the current value.
	if len(t.Brief) > 0 {
		b.WriteString(t.bodyRawOr(secNameSummary, strings.Join(t.Brief, "\n")))
		b.WriteString("\n\n")
	} else {
		fmt.Fprintf(&b, "%s\n\n", t.Title)
	}

	if raw, ok := t.RawTemplates.Headers[secNameDetails]; ok {
		b.WriteString(raw)
		b.WriteString("\n\n")
	} else {
		b.WriteString(d.headers[1])
		b.WriteString("\n\n")
	}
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

	if raw, ok := t.RawTemplates.Headers[secNameUserComments]; ok {
		b.WriteString(raw)
		b.WriteString("\n\n")
	} else {
		b.WriteString(d.headers[2])
		b.WriteString("\n\n")
	}
	// Empty section renders the bare header: the long placeholder is no
	// longer emitted (plan "User comments" Option A) — new tickets create
	// the section empty. Legacy files holding the placeholder still parse
	// to "" via isStubLine. Note: the shorter T-0034 stub variant is NOT
	// an isStubLine match and stays content by design.
	userComments := t.bodyRawOr(secNameUserComments, t.UserComments)
	if userComments != "" {
		b.WriteString(userComments)
	}
	// Separator after content: a non-empty section ends with a blank line
	// before the next header; an empty section needs nothing — the header
	// already emitted its own trailing blank line.
	if userComments != "" {
		b.WriteString("\n\n")
	}

	if raw, ok := t.RawTemplates.Headers[secNameComments]; ok {
		b.WriteString(raw)
		b.WriteString("\n\n")
	} else {
		b.WriteString(d.headers[3])
		b.WriteString("\n\n")
	}
	comments := t.bodyRawOr(secNameComments, t.Comments)
	if comments != "" {
		b.WriteString(comments)
	}
	// Same conditional separator as User comments above.
	if comments != "" {
		b.WriteString("\n\n")
	}

	if raw, ok := t.RawTemplates.Headers[secNameJournal]; ok {
		b.WriteString(raw)
		b.WriteString("\n\n")
	} else {
		b.WriteString(d.headers[4])
		b.WriteString("\n\n")
	}
	for _, e := range t.Journal {
		writeJournalLine(&b, e, t.Lang)
	}
	b.Write(unknown)
	return b.Bytes(), nil
}
