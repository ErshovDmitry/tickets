package domain

// T-0009: a head value carrying CR cannot be represented in the file
// format. Parse stays tolerant and keeps every byte (the EOL is one
// optional CR before the LF), but Render writes the value and "\n", and
// the next Parse strips that CR as EOL: a value with N trailing CRs used
// to drift for N cycles. Every rewrite therefore refuses such a value.

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// headCRCase is one no-loss round-trip input; a value carrying CR or LF
// must be refused by Render.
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
	h1Line      = "# T-0001 · ENH: Реализовать Go-версию ticket по AGENTS_ARCHITECTURE.md"
)

// headCRCases covers the ticket input set: two CRs closing a meta value,
// a plain CRLF EOL, an H1 with three trailing CRs, a CR in the middle of
// a value, and values with one to five trailing CRs.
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

// headValueOf reads the field a headCRCase targets.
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

// TestHeadCRRoundTripLosesNoBytes is the T-0009 regression: the parser
// never drops a byte, and a rewrite either keeps the head value identical
// across parse→render cycles or refuses before writing anything.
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
					return // fail closed: the file is never rewritten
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

// TestUnrepresentableHeadValueErrorPreviewBounded pins the error-message
// cap: the value is cut at 64 bytes and escaped so the store's one-line
// error stays printable.
func TestUnrepresentableHeadValueErrorPreviewBounded(t *testing.T) {
	cases := []struct {
		name    string
		value   string
		wantHas string
		wantNo  string
	}{
		{"at the cap", strings.Repeat("x", 63) + "\r", strings.Repeat("x", 63) + `\r`, "..."},
		{"above the cap", strings.Repeat("x", 64) + "\r", strings.Repeat("x", 64) + "...", strings.Repeat("x", 65)},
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
		})
	}
}

// TestRenderNewTicketRefusesUnrepresentableHeadValue covers the create
// path: `new` renders through RenderNewTicket, so CR/LF in the title,
// project or who is rejected there too.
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
