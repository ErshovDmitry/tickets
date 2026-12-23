package domain

// WHY: a Created-like line that fails the meta grammar is kept as a head
// stray, while Render always emits a Created meta line of its own from
// t.Created/t.Who. Rewriting would add a zero-time Created line and move
// the original line, so both Render and RenderNewTicket must fail closed
// before emitting any byte (T-0017).

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestMalformedCreatedRefusesRewrite(t *testing.T) {
	cases := []struct {
		name string
		line string
	}{
		{"RU dict prefix", "- Created (Создан): мусор"},
		{"EN plain prefix", "- Created: junk"},
		{"EN free suffix prefix", "- Created (сделано): мусор"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(ticketT0001, createdLine, tc.line, 1)
			tk, unknown, err := Parse([]byte(src))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if !slices.Contains(tk.HeadStray, tc.line) {
				t.Fatalf("HeadStray = %q, want it to contain %q", tk.HeadStray, tc.line)
			}
			out, rerr := Render(tk, unknown)
			var refusal *DegenerateHeadMetaError
			if !errors.As(rerr, &refusal) {
				t.Fatalf("Render accepted a malformed Created line %q: err = %v, %d bytes written", tc.line, rerr, len(out))
			}
			if refusal.Number != 1 || refusal.Field != "Created" || refusal.Line != tc.line {
				t.Fatalf("refusal = {%d, %q, %q}, want {1, %q, %q}", refusal.Number, refusal.Field, refusal.Line, "Created", tc.line)
			}
			if out != nil {
				t.Fatalf("Render refused but returned %d bytes", len(out))
			}
			wantMsg := fmt.Sprintf("domain: ticket file T-%04d-*.md: meta line %s is malformed (\"%s\"); refusing to rewrite", 1, "Created", tc.line)
			if got := rerr.Error(); got != wantMsg {
				t.Fatalf("Error() = %q, want %q", got, wantMsg)
			}
			newOut, newErr := RenderNewTicket(tk)
			if !errors.As(newErr, &refusal) || newOut != nil {
				t.Fatalf("RenderNewTicket = (%d bytes, %v), want a *DegenerateHeadMetaError and nil bytes", len(newOut), newErr)
			}
		})
	}
}

func TestMalformedCreatedErrorEscapesLongLine(t *testing.T) {
	long := "- Created: " + strings.Repeat("a", 80)
	src := strings.Replace(ticketT0001, createdLine, long, 1)
	tk, _, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	_, rerr := Render(tk, nil)
	wantMsg := "domain: ticket file T-0001-*.md: meta line Created is malformed (\"" + escapeHeadValue(long) + "\"); refusing to rewrite"
	if rerr == nil || rerr.Error() != wantMsg {
		t.Fatalf("Render error = %v, want %q", rerr, wantMsg)
	}
}

func TestValidCreatedAndOrdinaryStrayStillRender(t *testing.T) {
	t.Run("valid Created round trips", func(t *testing.T) {
		tk, unknown, err := Parse([]byte(ticketT0001))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if len(tk.RawTemplates.HeadMalformed) != 0 {
			t.Fatalf("HeadMalformed = %q, want empty for valid Created", tk.RawTemplates.HeadMalformed)
		}
		out, err := Render(tk, unknown)
		if err != nil {
			t.Fatalf("Render refused a valid Created line: %v", err)
		}
		want := legacyRoundTripWant(ticketT0001)
		if !bytes.Equal(out, []byte(want)) {
			t.Fatalf("round trip mismatch:\n got %q\nwant %q", out, want)
		}
		tk2, unknown2, err := Parse(out)
		if err != nil {
			t.Fatalf("second Parse: %v", err)
		}
		again, err := Render(tk2, unknown2)
		if err != nil || !bytes.Equal(again, out) {
			t.Fatalf("second Render not byte-stable: err = %v", err)
		}
	})
	t.Run("ordinary stray line renders", func(t *testing.T) {
		src := strings.Replace(ticketT0001, projectLine, projectLine+"\nnoise", 1)
		tk, unknown, err := Parse([]byte(src))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if !slices.Contains(tk.HeadStray, "noise") || len(tk.RawTemplates.HeadMalformed) != 0 {
			t.Fatalf("HeadStray = %q, HeadMalformed = %q", tk.HeadStray, tk.RawTemplates.HeadMalformed)
		}
		out, err := Render(tk, unknown)
		if err != nil {
			t.Fatalf("Render refused an ordinary stray line: %v", err)
		}
		if !bytes.Contains(out, []byte("noise")) {
			t.Fatalf("rendered output lost the stray line:\n%s", out)
		}
	})
}

func TestHeadLossyWinsOverMalformedCreated(t *testing.T) {
	src := strings.Replace(ticketT0001, createdLine, "- Created (Создан): мусор\r\r", 1)
	tk, unknown, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(tk.RawTemplates.HeadLossy) == 0 || len(tk.RawTemplates.HeadMalformed) == 0 {
		t.Fatalf("HeadLossy = %v, HeadMalformed = %v, want both populated", tk.RawTemplates.HeadLossy, tk.RawTemplates.HeadMalformed)
	}
	_, rerr := Render(tk, unknown)
	var crRefusal *UnrepresentableHeadValueError
	if !errors.As(rerr, &crRefusal) || crRefusal.Field != "HeadStray" {
		t.Fatalf("Render error = %v, want *UnrepresentableHeadValueError for HeadStray (C1 precedence)", rerr)
	}
}

func TestIsCreatedMetaCandidate(t *testing.T) {
	saved := snapshotI18nGlobals()
	t.Cleanup(func() { restoreI18nGlobals(saved) })

	t.Run("EN forms without dictionaries", func(t *testing.T) {
		allDicts = nil
		cases := []struct {
			line string
			want bool
		}{
			{"- Created: junk", true},
			{"- Created: ", true},
			{"- Created (suffix): junk", true},
			{"- Created (", true},
			{"Created: junk", false},
			{"- Created", false},
			{"- Created : junk", false},
			{"- Created(junk)", false},
			{"- Status: open", false},
		}
		for _, tc := range cases {
			if got := isCreatedMetaCandidate(tc.line); got != tc.want {
				t.Errorf("isCreatedMetaCandidate(%q) = %v, want %v", tc.line, got, tc.want)
			}
		}
	})

	t.Run("registered dict prefix", func(t *testing.T) {
		allDicts = []dictEntry{{lang: LangRU, d: &dict{createdFmt: "- Создано: %s · by: %s"}}}
		cases := []struct {
			line string
			want bool
		}{
			{"- Создано: мусор", true},
			{"- Создано: ", true},
			{"- Создано:", false},
			{"- Создано мусор", false},
			{"- Created (Создан): мусор", true},
			{"noise", false},
		}
		for _, tc := range cases {
			if got := isCreatedMetaCandidate(tc.line); got != tc.want {
				t.Errorf("isCreatedMetaCandidate(%q) = %v, want %v", tc.line, got, tc.want)
			}
		}
	})
}
