package index

import (
	"encoding/json"
	"reflect"
	"testing"
)

func sec(id string, lines ...string) Section {
	return Section{ID: id, Lines: lines}
}

func TestSearchSectionsSnippetAndDedup(t *testing.T) {
	recs := []Record{{
		Number: "T-0010", Status: "open", Where: "main", Type: "ENH", Title: "Тикет",
		Sections: []Section{
			sec("title", "# T-0010 · ENH: titleword"),
			sec("summary", "summaryword dup"),
			sec("details", "  shared first  ", "detailsword: тикеты second"),
			sec("user-comments", "userword"),
			sec("comments", "agentword"),
			sec("journal", "journalword dup"),
			sec("other", "otherword"),
			sec("details", "shared second"),
		},
	}}
	p := BuildPostings(recs)
	cases := map[string][]string{
		"TITLEWORD": {"title"}, "SUMMARYWORD": {"summary"}, "detailsword": {"details"},
		"userword": {"user-comments"}, "agentword": {"comments"}, "JournalWord": {"journal"}, "otherword": {"other"},
	}
	for term, want := range cases {
		hits := Search(recs, p, Query{Terms: []string{term}})
		if len(hits) != 1 || !reflect.DeepEqual(hits[0].Sections, want) {
			t.Fatalf("term %q: hits %#v, want sections %v", term, hits, want)
		}
	}
	if hits := Search(recs, p, Query{Terms: []string{"ТИК"}}); !reflect.DeepEqual(hits[0].Sections, []string{"details"}) || hits[0].Snippet != "detailsword: тикеты second" {
		t.Fatalf("prefix hit %#v", hits[0])
	}
	if hits := Search(recs, p, Query{Terms: []string{"dup"}}); !reflect.DeepEqual(hits[0].Sections, []string{"summary", "journal"}) || hits[0].Snippet != "summaryword dup" {
		t.Fatalf("multi-section hit %#v", hits[0])
	}
	if hits := Search(recs, p, Query{Terms: []string{"shared"}}); !reflect.DeepEqual(hits[0].Sections, []string{"details"}) || hits[0].Snippet != "  shared first  " {
		t.Fatalf("dedup hit %#v", hits[0])
	}
	if got := Search(recs, p, Query{Terms: []string{"tail"}}); len(got) != 0 {
		t.Fatalf("mid-word substring matched: %#v", got)
	}
}

func TestSearchAndAndEmpty(t *testing.T) {
	recs := []Record{
		{Number: "T-0001", Sections: []Section{sec("title", "alpha"), sec("details", "beta")}},
		{Number: "T-0002", Sections: []Section{sec("title", "alpha")}},
	}
	p := BuildPostings(recs)
	hits := Search(recs, p, Query{Terms: []string{"BETA", "alpha"}})
	if len(hits) != 1 || hits[0].Number != "T-0001" || !reflect.DeepEqual(hits[0].Sections, []string{"title", "details"}) || hits[0].Snippet != "alpha" {
		t.Fatalf("AND hits %#v", hits)
	}
	for _, q := range []Query{{Terms: []string{"alpha", "missing"}}, {Terms: []string{}}, {Terms: []string{" !!! ... "}}} {
		got := Search(recs, p, q)
		if got == nil || len(got) != 0 {
			t.Fatalf("query %#v: %#v", q, got)
		}
		data, err := json.Marshal(got)
		if err != nil || string(data) != "[]" {
			t.Fatalf("json %q, err %v", data, err)
		}
	}
}

func TestSearchOrderAndFilters(t *testing.T) {
	recs := []Record{
		{Number: "T-0010", Where: "main", Status: "open", Type: "ENH", Priority: "high", Project: "alpha",
			Sections: []Section{sec("details", "needle")}},
		{Number: "T-0002", Where: "main", Status: "done", Type: "BUG", Priority: "low", Project: "beta",
			Sections: []Section{sec("details", "needle")}},
		{Number: "T-0005", Where: "deleted", Status: "open", Type: "ENH", Priority: "high", Project: "alpha",
			Sections: []Section{sec("details", "needle")}},
		{Number: "T-0003", Where: "archive", Status: "open", Type: "ENH", Priority: "high", Project: "alpha",
			Sections: []Section{sec("details", "needle")}},
	}
	p := BuildPostings(recs)
	var order []string
	for _, hit := range Search(recs, p, Query{Terms: []string{"needle"}}) {
		order = append(order, hit.Where+":"+hit.Number)
	}
	want := []string{"main:T-0002", "main:T-0010", "archive:T-0003", "deleted:T-0005"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("order %v, want %v", order, want)
	}
	filters := []struct {
		name string
		q    Query
		want []string
	}{
		{"status", Query{Terms: []string{"needle"}, Status: "open"}, []string{"T-0010", "T-0003", "T-0005"}},
		{"type", Query{Terms: []string{"needle"}, Type: "BUG"}, []string{"T-0002"}},
		{"priority", Query{Terms: []string{"needle"}, Priority: "low"}, []string{"T-0002"}},
		{"project", Query{Terms: []string{"needle"}, Project: "alpha"}, []string{"T-0010", "T-0003", "T-0005"}},
		{"project case-sensitive", Query{Terms: []string{"needle"}, Project: "Alpha"}, nil},
		{"where archive", Query{Terms: []string{"needle"}, Where: []string{"archive"}}, []string{"T-0003"}},
		{"where repeated", Query{Terms: []string{"needle"}, Where: []string{"main", "main"}}, []string{"T-0002", "T-0010"}},
		{"all where combined", Query{Terms: []string{"needle"}, Status: "open", Project: "alpha", Where: []string{"deleted", "archive"}},
			[]string{"T-0003", "T-0005"}},
	}
	for _, tt := range filters {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, hit := range Search(recs, p, tt.q) {
				got = append(got, hit.Number)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}
