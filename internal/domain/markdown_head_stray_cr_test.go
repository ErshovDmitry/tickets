package domain

// WHY: trimEOL strips only one CR before LF, so a stray head line with two
// trailing CRs keeps one in HeadStray; Render joins HeadStray with LF and
// the next Parse would strip that CR as EOL. Parse stays tolerant and
// records the lossy line so Render refuses the ticket like C1 (T-0009).

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestHeadStrayTrailingCRRefusesRender(t *testing.T) {
	src := strings.Replace(ticketT0001,
		"- Project (Проект): tickets\n\n## Summary (Кратко)",
		"- Project (Проект): tickets\n\n## Orphan head\r\r\n## Summary (Кратко)", 1)
	tk, unknown, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(tk.HeadStray) != 1 || tk.HeadStray[0] != "## Orphan head\r" {
		t.Fatalf("HeadStray = %q, want [\"## Orphan head\\r\"] (parser lost a byte)", tk.HeadStray)
	}
	out, rerr := Render(tk, unknown)
	var refusal *UnrepresentableHeadValueError
	if !errors.As(rerr, &refusal) {
		t.Fatalf("Render accepted a HeadStray line with trailing CR: err = %v, %d bytes written", rerr, len(out))
	}
	if refusal.Field != "HeadStray" || refusal.Number != 1 || refusal.Value != "## Orphan head\r" {
		t.Fatalf("refusal = {%d, %q, %q}, want {1, \"HeadStray\", \"## Orphan head\\r\"}", refusal.Number, refusal.Field, refusal.Value)
	}
	if out != nil {
		t.Fatalf("Render refused but returned %d bytes", len(out))
	}
}

func TestHeadStrayTrailingCRRefusesRenderOtherPaths(t *testing.T) {
	cases := []struct {
		name   string
		insert string
		want   []string
		value  string
	}{
		{"secHeadStrayContinuation", "## Orphan head\nbody\r\r\n", []string{"## Orphan head", "body\r"}, "body\r"},
		{"secHeadBareLine", "noise\r\r\n", []string{"noise\r"}, "noise\r"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(ticketT0001,
				"- Project (Проект): tickets\n\n## Summary (Кратко)",
				"- Project (Проект): tickets\n\n"+tc.insert+"## Summary (Кратко)", 1)
			tk, unknown, err := Parse([]byte(src))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if strings.Join(tk.HeadStray, "\x00") != strings.Join(tc.want, "\x00") {
				t.Fatalf("HeadStray = %q, want %q", tk.HeadStray, tc.want)
			}
			out, rerr := Render(tk, unknown)
			var refusal *UnrepresentableHeadValueError
			if !errors.As(rerr, &refusal) {
				t.Fatalf("Render accepted a HeadStray line with trailing CR: err = %v, %d bytes written", rerr, len(out))
			}
			if refusal.Field != "HeadStray" || refusal.Number != 1 || refusal.Value != tc.value {
				t.Fatalf("refusal = {%d, %q, %q}, want {1, \"HeadStray\", %q}", refusal.Number, refusal.Field, refusal.Value, tc.value)
			}
			if out != nil {
				t.Fatalf("Render refused but returned %d bytes", len(out))
			}
		})
	}
}

func TestHeadStrayWithoutCRRoundTripsByteStable(t *testing.T) {
	src := strings.Replace(ticketT0001,
		"- Project (Проект): tickets\n\n## Summary (Кратко)",
		"- Project (Проект): tickets\n\n## Orphan head\n## Summary (Кратко)", 1)
	tk, unknown, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	first, err := Render(tk, unknown)
	if err != nil {
		t.Fatalf("Render without CR refused: %v", err)
	}
	if !bytes.Contains(first, []byte("## Orphan head")) {
		t.Fatalf("rendered output lost the HeadStray tail:\n%s", first)
	}
	tk2, unknown2, err := Parse(first)
	if err != nil {
		t.Fatalf("second Parse: %v", err)
	}
	second, err := Render(tk2, unknown2)
	if err != nil {
		t.Fatalf("second Render: %v", err)
	}
	if !bytes.Equal(first, second) {
		t.Fatalf("round trip drifted:\n first %q\nsecond %q", first, second)
	}
}

func TestHeadStrayPlainCRLFEOLDoesNotRefuse(t *testing.T) {
	src := strings.Replace(ticketT0001,
		"- Project (Проект): tickets\n\n## Summary (Кратко)",
		"- Project (Проект): tickets\n\n## Orphan head\r\n## Summary (Кратко)", 1)
	tk, unknown, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(tk.HeadStray) != 1 || tk.HeadStray[0] != "## Orphan head" {
		t.Fatalf("HeadStray = %q, want [\"## Orphan head\"] after trimEOL", tk.HeadStray)
	}
	if _, err := Render(tk, unknown); err != nil {
		t.Fatalf("Render refused a plain CRLF line after trimEOL removed CR: %v", err)
	}
}
