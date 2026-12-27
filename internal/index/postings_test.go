package index

import (
	"reflect"
	"testing"
)

func TestPostingsTokenize(t *testing.T) {
	cases := map[string][]string{
		"ТИКЕТ":             {"тикет"},
		"тикет-тикеты":      {"тикет", "тикеты"},
		"foo_bar Baz42 qux": {"foo", "bar", "baz42", "qux"},
		"  /// __ \t\n":     nil,
		"":                  nil,
		"Привет, мир! ЁЖ и ёжики.": {"привет", "мир", "ёж", "и", "ёжики"},
	}
	for in, want := range cases {
		if got := tokenize(in); !reflect.DeepEqual(got, want) {
			t.Fatalf("tokenize(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestPostingsBuildAndPrefix(t *testing.T) {
	records := []Record{
		{
			Number: "T-0001", Title: "Тикет",
			Sections: []Section{
				{ID: "title", Lines: []string{"# T-0001 · ENH: Тикет"}},
				{ID: "details", Lines: []string{"", "ТИКЕТы и ticket_data"}},
				{ID: "other", Lines: []string{"custom: тикет"}},
			},
		},
		{
			Number: "T-0001", Title: "Repeat",
			Sections: []Section{
				{ID: "title", Lines: []string{"# T-0001 · BUG: Repeat"}},
				{ID: "details", Lines: []string{""}},
				{ID: "details", Lines: []string{"тикет again"}},
			},
		},
	}
	p := BuildPostings(records)
	wantWords := []string{"0001", "again", "bug", "custom", "data", "enh", "repeat", "t", "ticket", "и", "тикет", "тикеты"}
	if !reflect.DeepEqual(p.Words, wantWords) {
		t.Fatalf("Words = %v, want %v", p.Words, wantWords)
	}
	wantPostings := []Posting{
		{Record: 0, Section: 0, Line: 0},
		{Record: 0, Section: 2, Line: 0},
		{Record: 1, Section: 2, Line: 0},
		{Record: 0, Section: 1, Line: 1},
	}
	if got := p.Prefix("ТИКЕТ"); !reflect.DeepEqual(got, wantPostings) {
		t.Fatalf("Prefix(ТИКЕТ) = %v, want %v", got, wantPostings)
	}
	if got := p.Prefix("тикеты"); !reflect.DeepEqual(got, []Posting{{Record: 0, Section: 1, Line: 1}}) {
		t.Fatalf("Prefix(тикеты) = %v", got)
	}
	if got := p.Prefix("ticket"); !reflect.DeepEqual(got, []Posting{{Record: 0, Section: 1, Line: 1}}) {
		t.Fatalf("Prefix(ticket) = %v", got)
	}
	if got := p.Prefix(""); got != nil {
		t.Fatalf("Prefix(empty) = %v, want nil", got)
	}
	if got := p.Prefix("missing"); got != nil {
		t.Fatalf("Prefix(missing) = %v, want nil", got)
	}
	if got := p.Prefix("zzz"); len(got) != 0 {
		t.Fatalf("Prefix(zzz) = %v, want empty", got)
	}
}

func TestPostingsEmpty(t *testing.T) {
	p := BuildPostings(nil)
	if len(p.Words) != 0 || len(p.Prefix("x")) != 0 {
		t.Fatalf("empty index: words=%v prefix=%v", p.Words, p.Prefix("x"))
	}
	blank := BuildPostings([]Record{{Sections: []Section{{ID: "details", Lines: []string{"", "  "}}}}})
	if len(blank.Words) != 0 {
		t.Fatalf("blank lines produced words: %v", blank.Words)
	}
}
