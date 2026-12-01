package domain

// Tests for the Tool writer-version meta slot (T-0263, GitHub #57): the
// optional "- Tool …: ticket vX.Y.Z" line after Project. Covers byte-exact
// round-trips (ru/en, free suffix, CRLF), ToolLabel formatting, language
// detection, the unrecognized no-trailing-space form and the recognized
// empty-value form.

import (
	"bytes"
	"strings"
	"testing"
)

// withToolLine inserts a Tool meta line right after the Project line of
// the shared ru fixture.
func withToolLine(toolLine string) string {
	return strings.Replace(ticketT0001,
		"- Project (Проект): tickets\n",
		"- Project (Проект): tickets\n"+toolLine+"\n", 1)
}

func TestToolLabel(t *testing.T) {
	tests := []struct {
		version, want string
	}{
		{"2.2.0", "ticket v2.2.0"},
		{"v2.2.0", "ticket v2.2.0"},
		{"dev", "ticket dev"},
		{"", ""},
	}
	for _, tc := range tests {
		if got := ToolLabel(tc.version); got != tc.want {
			t.Errorf("ToolLabel(%q) = %q, want %q", tc.version, got, tc.want)
		}
	}
}

// TestToolSlotRoundTrip pins byte-exact parse→render stability of the Tool
// slot in every recognized form: the ru dict form, the plain EN form, a
// free (non-dict) suffix and a CRLF source (normalized to LF on render).
func TestToolSlotRoundTrip(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{name: "ru dict form", src: withToolLine("- Tool (Инструмент): ticket v2.2.0")},
		{name: "plain EN form", src: withToolLine("- Tool: ticket v2.2.0")},
		{name: "free suffix", src: withToolLine("- Tool (Werkzeug): ticket v2.2.0")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tk, unknown, err := Parse([]byte(tc.src))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if tk.Tool != "ticket v2.2.0" {
				t.Fatalf("Tool = %q, want %q", tk.Tool, "ticket v2.2.0")
			}
			data, err := Render(tk, unknown)
			if err != nil {
				t.Fatalf("Render: %v", err)
			}
			// The shared fixture still carries the pre-Option-A
			// user-comments stub, which Render no longer emits.
			want := legacyRoundTripWant(tc.src)
			if !bytes.Equal(data, []byte(want)) {
				t.Errorf("round trip mismatch:\n got %q\nwant %q", data, want)
			}
		})
	}
}

// TestToolSlotCRLFRoundTrip pins the CRLF case with normalize semantics:
// plain Parse→Render keeps the section bodies' CRLF via the T-0245 raw
// sidecar, while DropRawBodies (what normalize does before rendering)
// converts the whole file — the Tool slot included — to canonical LF.
func TestToolSlotCRLFRoundTrip(t *testing.T) {
	lf := withToolLine("- Tool (Инструмент): ticket v2.2.0")
	src := strings.ReplaceAll(lf, "\n", "\r\n")
	tk, unknown, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if tk.Tool != "ticket v2.2.0" {
		t.Fatalf("Tool = %q, want %q (CRLF source)", tk.Tool, "ticket v2.2.0")
	}
	tk.DropRawBodies()
	data, err := Render(tk, unknown)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	want := legacyRoundTripWant(lf)
	if !bytes.Equal(data, []byte(want)) {
		t.Errorf("CRLF round trip mismatch:\n got %q\nwant %q", data, want)
	}
	if bytes.Contains(data, []byte("\r")) {
		t.Errorf("render after DropRawBodies still carries CR bytes")
	}
}

// TestRenderWithoutToolSlot pins the optional-slot contract: a ticket with
// an empty Tool renders no Tool line at all, keeping the pre-T-0263 bytes.
func TestRenderWithoutToolSlot(t *testing.T) {
	tk, unknown, err := Parse([]byte(ticketT0001))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if tk.Tool != "" {
		t.Fatalf("Tool = %q, want empty for a slot-less file", tk.Tool)
	}
	data, err := Render(tk, unknown)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	want := legacyRoundTripWant(ticketT0001)
	if !bytes.Equal(data, []byte(want)) {
		t.Errorf("slot-less round trip mismatch:\n got %q\nwant %q", data, want)
	}
	if bytes.Contains(data, []byte("- Tool")) {
		t.Errorf("slot-less render gained a Tool line:\n%s", data)
	}
}

// TestToolStampRewritesValueOnly pins decision A2: re-stamping a parsed
// file rewrites only the value inside the preserved raw segments — a free
// suffix survives the version bump.
func TestToolStampRewritesValueOnly(t *testing.T) {
	tk, unknown, err := Parse([]byte(withToolLine("- Tool (Werkzeug): ticket v2.1.0")))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	tk.Tool = "ticket v2.2.0"
	data, err := Render(tk, unknown)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !bytes.Contains(data, []byte("- Tool (Werkzeug): ticket v2.2.0\n")) {
		t.Errorf("re-stamped render lost the free suffix or value:\n%s", data)
	}
}

// TestDetectLangToolSignal pins the Tool line as a language signal: a file
// whose only dict-matched signal is the ru Tool form detects as ru.
func TestDetectLangToolSignal(t *testing.T) {
	src := "# T-0001 · BUG: x\n\n- Tool (Инструмент): ticket v2.2.0\n\n## Summary (任意)\n\nbody\n"
	if got := detectLang([]byte(src)); got != LangRU {
		t.Errorf("detectLang = %q, want %q (ru Tool dict form)", got, LangRU)
	}
	en := "# T-0001 · BUG: x\n\n- Tool: ticket v2.2.0\n\n## Summary (任意)\n\nbody\n"
	if got := detectLang([]byte(en)); got != LangEN {
		t.Errorf("detectLang = %q, want %q (plain EN Tool form)", got, LangEN)
	}
}

// TestToolLineWithoutTrailingSpace pins the grammar edge: a Tool line
// without the trailing ": " separator ("- Tool (Инструмент):") is NOT
// recognized — it lands in HeadStray and Render preserves it verbatim.
func TestToolLineWithoutTrailingSpace(t *testing.T) {
	src := withToolLine("- Tool (Инструмент):")
	tk, unknown, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if tk.Tool != "" {
		t.Errorf("Tool = %q, want empty (line must not parse as meta)", tk.Tool)
	}
	if got := strings.Join(tk.HeadStray, "\n"); got != "- Tool (Инструмент):" {
		t.Errorf("HeadStray = %q, want the unrecognized Tool line", got)
	}
	data, err := Render(tk, unknown)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !bytes.Contains(data, []byte("- Tool (Инструмент):\n")) {
		t.Errorf("render dropped the unrecognized Tool line:\n%s", data)
	}
}

// TestRecognizedEmptyToolLineDropped pins the other grammar edge: a
// recognized Tool line with an empty value ("- Tool (Инструмент): " with
// the trailing space) parses to Tool == "", and Render emits no line —
// normalize removes such a line.
func TestRecognizedEmptyToolLineDropped(t *testing.T) {
	src := withToolLine("- Tool (Инструмент): ")
	tk, unknown, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if tk.Tool != "" {
		t.Fatalf("Tool = %q, want empty", tk.Tool)
	}
	data, err := Render(tk, unknown)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if bytes.Contains(data, []byte("- Tool")) {
		t.Errorf("render kept the empty-valued Tool line:\n%s", data)
	}
}
