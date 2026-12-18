package domain

import (
	"bytes"
	"slices"
	"testing"
	"time"
)

const fuzzHeadSeed = "# T-0001 · BUG: fuzz seed\n\n" +
	"- Status (Статус): open\n" +
	"- Priority (Приоритет): normal\n" +
	"- Created (Создан): 2026-01-01 10:00 · by (кем): tester\n" +
	"- Project (Проект): tickets\n\n" +
	"## Summary (Кратко)\n\nsummary body\n\n" +
	"## Details (Подробности)\n\ndetails body\n"

type headState struct {
	number   int
	typ      Type
	title    string
	status   Status
	priority Priority
	created  time.Time
	who      string
	project  string
	tool     string
}

func headStateOf(t *Ticket) headState {
	return headState{
		number:   t.Number,
		typ:      t.Type,
		title:    t.Title,
		status:   t.Status,
		priority: t.Priority,
		created:  t.Created,
		who:      t.Who,
		project:  t.Project,
		tool:     t.Tool,
	}
}

func FuzzParseFilename(f *testing.F) {
	f.Add("T-0001-open.md")
	f.Add("T-9999-deleted.md")
	f.Add("T-00001-open.md")
	f.Add("t-0001-open.md")
	f.Add("")
	f.Fuzz(func(t *testing.T, name string) {
		n, st, err := ParseFilename(name)
		if err != nil {
			return
		}
		if n < 0 || n > 9999 {
			t.Fatalf("ParseFilename(%q) = %d, want 0..9999", name, n)
		}
		if got := Filename(n, st); got != name {
			t.Fatalf("ParseFilename(%q) = (%d, %q); Filename re-emits %q", name, n, st, got)
		}
	})
}

func FuzzParseSectionName(f *testing.F) {
	f.Add("summary")
	f.Add("user-comments")
	f.Add("user_comments")
	f.Add("brief")
	f.Add(" User Comments ")
	f.Add("")
	f.Fuzz(func(t *testing.T, s string) {
		sec, ok := ParseSectionName(s)
		if !ok {
			return
		}
		if !slices.Contains(sectionNames[:], sec) {
			t.Fatalf("ParseSectionName(%q) = %q, not a canonical section", s, sec)
		}
		token := SectionToken(sec)
		again, ok := ParseSectionName(token)
		if !ok || again != sec {
			t.Fatalf("ParseSectionName(%q) = %q; its canonical token %q resolves to (%q, %v)", s, sec, token, again, ok)
		}
	})
}

func FuzzParseHeader(f *testing.F) {
	f.Add([]byte(fuzzHeadSeed))
	f.Add([]byte(""))
	f.Add([]byte("## Orphan head\norphan body\n- Status: open\n"))
	f.Add([]byte("# T-99999999999999999999 · BUG: overflow\n- Created (x): 2026-01-01 10:00 · by (y): who\n"))
	f.Add([]byte("# \n\n\n- Tool: v1\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		head, err := ParseHeader(data)
		if err != nil {
			t.Fatalf("ParseHeader(%q) error: %v", data, err)
		}
		if head == nil {
			t.Fatalf("ParseHeader(%q) = nil ticket", data)
		}
		full, _, err := Parse(data)
		if err != nil {
			t.Fatalf("Parse(%q) error: %v", data, err)
		}
		if headStateOf(head) != headStateOf(full) {
			t.Fatalf("ParseHeader and Parse disagree on %q:\n ParseHeader = %+v\n Parse       = %+v", data, headStateOf(head), headStateOf(full))
		}
		first, err := Render(head, nil)
		if err != nil {
			t.Fatalf("Render(ParseHeader(%q)) error: %v", data, err)
		}
		normalized, err := ParseHeader(first)
		if err != nil {
			t.Fatalf("ParseHeader(Render(ParseHeader(%q))) error: %v", data, err)
		}
		second, err := Render(normalized, nil)
		if err != nil {
			t.Fatalf("Render(ParseHeader(Render(ParseHeader(%q)))) error: %v", data, err)
		}
		settled, err := ParseHeader(second)
		if err != nil {
			t.Fatalf("ParseHeader(Render(ParseHeader(Render(ParseHeader(%q))))) error: %v", data, err)
		}
		if headStateOf(settled) != headStateOf(normalized) {
			t.Fatalf("head fields keep drifting across render cycles for %q:\n cycle 1 = %+v\n cycle 2 = %+v\n rendered = %q", data, headStateOf(normalized), headStateOf(settled), second)
		}
		third, err := Render(settled, nil)
		if err != nil {
			t.Fatalf("Render(ParseHeader(Render(ParseHeader(Render(ParseHeader(%q)))))) error: %v", data, err)
		}
		if !bytes.Equal(third, second) {
			t.Fatalf("render not byte-stable for %q:\n cycle 2 = %q\n cycle 3 = %q", data, second, third)
		}
	})
}
