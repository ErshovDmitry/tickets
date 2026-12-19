package domain

// WHY: a head value carrying CR cannot be represented in the file format.
// Parse stays tolerant and keeps every byte (the EOL is one optional CR
// before the LF), but Render writes the value and "\n", and the next Parse
// strips that CR as EOL: a value with N trailing CRs used to drift for N
// cycles. Every rewrite therefore refuses such a value.

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

type headCRCase struct {
	name           string
	ticket         string
	field          string
	wantValue      string
	overrideStatus bool
}

func withLine(old, replacement string) string {
	return strings.Replace(ticketT0001, old, replacement, 1)
}

const (
	statusLine  = "- Status (Статус): open"
	projectLine = "- Project (Проект): tickets"
	createdLine = "- Created (Создан): 2026-09-02 03:24 · by (кем): erdmitry"
	h1Line      = "# T-0001 · ENH: Реализовать Go-версию ticket по AGENTS_ARCHITECTURE.md"
)

// WHY: the set covers every shape a CR takes in a head slot — a CR pair
// closing a value, a plain CRLF EOL (representable), an H1 with three
// trailing CRs, a CR mid-value, a store-overwritten field, and one to five
// trailing CRs, of which Parse keeps all but the EOL one.
func headCRCases() []headCRCase {
	cases := []headCRCase{
		{name: "meta value closed by two CR", ticket: withLine(statusLine, "- Status: \r\r"), field: "Status", wantValue: "\r"},
		{name: "meta value with CRLF EOL only", ticket: withLine(statusLine, "- Status: open\r"), field: "Status", wantValue: "open"},
		{name: "H1 title closed by three CR", ticket: withLine(h1Line, "# T-0001 · ENH: \r\r\r"), field: "Title", wantValue: "\r\r"},
		{name: "CR inside a meta value", ticket: withLine(projectLine, "- Project (Проект): a\rb"), field: "Project", wantValue: "a\rb"},
		{name: "status CR overridden by the store", ticket: withLine(statusLine, "- Status: \r\r"), field: "Status", wantValue: "\r", overrideStatus: true},
	}
	for n := 1; n <= 5; n++ {
		cases = append(cases, headCRCase{
			name:      "meta value with " + strings.Repeat("CR", n) + " trailing",
			ticket:    withLine(statusLine, "- Status: open"+strings.Repeat("\r", n)),
			field:     "Status",
			wantValue: "open" + strings.Repeat("\r", n-1),
		})
	}
	return cases
}

func headValueOf(tk *Ticket, field string) string {
	switch field {
	case "Title":
		return tk.Title
	case "Status":
		return string(tk.Status)
	case "Project":
		return tk.Project
	default:
		panic("unknown field " + field)
	}
}

// WHY: T-0009 regression — the parser never drops a byte, and a rewrite
// either keeps the head value identical across parse→render cycles or
// refuses before writing anything.
func TestHeadCRRoundTripLosesNoBytes(t *testing.T) {
	for _, tc := range headCRCases() {
		t.Run(tc.name, func(t *testing.T) {
			tk, unknown, err := Parse([]byte(tc.ticket))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			value := headValueOf(tk, tc.field)
			if value != tc.wantValue {
				t.Fatalf("%s = %q, want %q (parser lost a byte)", tc.field, value, tc.wantValue)
			}
			wantRefusal := strings.ContainsAny(tc.wantValue, "\r\n")
			if tc.overrideStatus {
				tk.Status = StatusWip
			}
			var first []byte
			for cycle := range 6 {
				out, rerr := Render(tk, unknown)
				if rerr != nil {
					var refusal *UnrepresentableHeadValueError
					if !errors.As(rerr, &refusal) || !wantRefusal {
						t.Fatalf("cycle %d: Render refused a representable value: %v", cycle, rerr)
					}
					if refusal.Field != tc.field || refusal.Number != 1 {
						t.Fatalf("cycle %d: refusal = {%d, %q}, want {1, %q}", cycle, refusal.Number, refusal.Field, tc.field)
					}
					if out != nil {
						t.Fatalf("cycle %d: Render refused but returned bytes", cycle)
					}
					return // WHY: fail closed — the file is never rewritten
				}
				if wantRefusal {
					t.Fatalf("cycle %d: Render accepted an unrepresentable value", cycle)
				}
				if cycle == 0 {
					first = out
				} else if !bytes.Equal(out, first) {
					t.Fatalf("cycle %d drifted:\n got %q\nwant %q", cycle, out, first)
				}
				tk, unknown, err = Parse(out)
				if err != nil {
					t.Fatalf("cycle %d Parse: %v", cycle, err)
				}
				if got := headValueOf(tk, tc.field); got != value {
					t.Fatalf("cycle %d %s = %q, want %q (byte loss)", cycle, tc.field, got, value)
				}
			}
		})
	}
}

// WHY: the Created timestamp is re-rendered from t.Created, so a CR in that
// slot used to parse to the zero time and rewrite the line as 0001-01-01;
// the slot is recorded like every other one, and the refusal survives a
// caller that repairs t.Created before rendering.
func TestCreatedSlotCRRefusesRewrite(t *testing.T) {
	cases := []struct {
		name      string
		line      string
		wantValue string
	}{
		{"CR inside the timestamp", "- Created (Создан): 2026\r-09-02 03:24 · by (кем): erdmitry", "2026\r-09-02 03:24"},
		{"trailing CR on the timestamp", "- Created (Создан): 2026-09-02 03:24\r · by (кем): erdmitry", "2026-09-02 03:24\r"},
		{"two CRs as the timestamp", "- Created (Создан): \r\r · by (кем): erdmitry", "\r\r"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tk, unknown, err := Parse([]byte(withLine(createdLine, tc.line)))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if !tk.Created.IsZero() {
				t.Fatalf("Created = %v, want the zero time from an unparseable slot", tk.Created)
			}
			repaired := *tk
			repaired.Created = time.Date(2026, 9, 2, 3, 24, 0, 0, time.UTC)
			for _, candidate := range []*Ticket{tk, &repaired} {
				out, rerr := Render(candidate, unknown)
				var refusal *UnrepresentableHeadValueError
				if !errors.As(rerr, &refusal) {
					t.Fatalf("Render accepted a CR in the Created slot: Created = %v, %d bytes written", candidate.Created, len(out))
				}
				if refusal.Field != "Created" || refusal.Number != 1 {
					t.Fatalf("refusal = {%d, %q}, want {1, \"Created\"}", refusal.Number, refusal.Field)
				}
				if refusal.Value != tc.wantValue {
					t.Fatalf("refusal value = %q, want %q", refusal.Value, tc.wantValue)
				}
			}
			if !strings.Contains(tk.Who, "erdmitry") {
				t.Fatalf("Who = %q, want the author slot parsed", tk.Who)
			}
		})
	}
}

// WHY: a valid timestamp and a CRLF file must keep round-tripping — the new
// Created check may only fire on a CR that survives the EOL trim.
func TestCreatedSlotWithoutCRRoundTrips(t *testing.T) {
	for _, src := range []string{
		ticketT0001,
		strings.ReplaceAll(ticketT0001, "\n", "\r\n"),
	} {
		tk, unknown, err := Parse([]byte(src))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		want := time.Date(2026, 9, 2, 3, 24, 0, 0, time.UTC)
		if !tk.Created.Equal(want) {
			t.Fatalf("Created = %v, want %v", tk.Created, want)
		}
		out, err := Render(tk, unknown)
		if err != nil {
			t.Fatalf("Render: %v", err)
		}
		back, _, err := Parse(out)
		if err != nil {
			t.Fatalf("Parse rendered: %v", err)
		}
		if !back.Created.Equal(want) {
			t.Fatalf("Created after round trip = %v, want %v", back.Created, want)
		}
	}
}

// WHY: the store reports the refusal on one line, so the preview is capped
// at 64 bytes and escaped; the cap must not split a UTF-8 rune or the stderr
// line carries invalid bytes.
func TestUnrepresentableHeadValueErrorPreviewBounded(t *testing.T) {
	cases := []struct {
		name    string
		value   string
		wantHas string
		wantNo  string
	}{
		{"at the cap", strings.Repeat("x", 63) + "\r", strings.Repeat("x", 63) + `\r`, "..."},
		{"above the cap", strings.Repeat("x", 64) + "\r", strings.Repeat("x", 64) + "...", strings.Repeat("x", 65)},
		{"multibyte at the cap", strings.Repeat("ж", 31) + "x\r", strings.Repeat("ж", 31) + "x" + `\r`, "..."},
		{"multibyte on a rune boundary above the cap", strings.Repeat("ж", 32) + "\r", strings.Repeat("ж", 32) + "...", strings.Repeat("ж", 33)},
		{"multibyte cut mid-rune", strings.Repeat("ж", 31) + "x" + "ж" + "\r", strings.Repeat("ж", 31) + "x...", `\r`},
		{"cut walks to the first byte", strings.Repeat("\x80", 70) + "\r", "...", `\r`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tk, unknown, err := Parse([]byte(withLine(statusLine, "- Status: "+tc.value+"\r")))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			_, err = Render(tk, unknown)
			if err == nil || !strings.Contains(err.Error(), tc.wantHas) || strings.Contains(err.Error(), tc.wantNo) {
				t.Fatalf("Render error = %v, want it to contain %q without %q", err, tc.wantHas, tc.wantNo)
			}
			if !utf8.ValidString(err.Error()) {
				t.Fatalf("Render error is not valid UTF-8: %q", err.Error())
			}
		})
	}
}

// WHY: `new` renders through RenderNewTicket, so CR/LF in the title,
// project or who must be refused there before the first byte is written.
func TestRenderNewTicketRefusesUnrepresentableHeadValue(t *testing.T) {
	cases := []struct {
		name  string
		field string
		set   func(tk *Ticket)
	}{
		{"title LF", "Title", func(tk *Ticket) { tk.Title = "a\nb" }},
		{"title CR", "Title", func(tk *Ticket) { tk.Title = "a\rb" }},
		{"project LF", "Project", func(tk *Ticket) { tk.Project = "a\nb" }},
		{"who CR", "Who", func(tk *Ticket) { tk.Who = "alice\r" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tk := newTestTicket()
			tc.set(tk)
			out, err := RenderNewTicket(tk)
			var refusal *UnrepresentableHeadValueError
			if !errors.As(err, &refusal) || refusal.Field != tc.field {
				t.Fatalf("RenderNewTicket error = %v, want *UnrepresentableHeadValueError for %s", err, tc.field)
			}
			if out != nil {
				t.Errorf("RenderNewTicket returned %q bytes together with a refusal", out)
			}
		})
	}
}
