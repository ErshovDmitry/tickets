package index

import (
	"reflect"
	"strings"
	"testing"
)

const head = "# T-0001 · ENH: Title\n\n- Status: open\n- Priority: normal\n\n"

var splitCases = []struct {
	name string
	raw  string
	want []Section
}{
	{
		name: "ru bilingual headers and order",
		raw: head +
			"## Summary (Кратко)\n\nbrief\n\n" +
			"## Details (Подробности)\n\ndetail\n\n" +
			"## User comments (Комментарии от пользователя)\n\nuser\n\n" +
			"## Comments (Комментарии)\n\nagent\n\n" +
			"## Journal\n\n2026\n",
		want: []Section{
			{ID: "title", Lines: []string{"# T-0001 · ENH: Title"}},
			{ID: "summary", Lines: []string{"", "brief", ""}},
			{ID: "details", Lines: []string{"", "detail", ""}},
			{ID: "user-comments", Lines: []string{"", "user", ""}},
			{ID: "comments", Lines: []string{"", "agent", ""}},
			{ID: "journal", Lines: []string{"", "2026"}},
		},
	},
	{
		name: "plain EN and free suffix",
		raw:  head + "## Summary\n\na\n## Details (notes)\n\nb\n## Custom (x)\n\nc\n",
		want: []Section{
			{ID: "title", Lines: []string{"# T-0001 · ENH: Title"}},
			{ID: "summary", Lines: []string{"", "a"}},
			{ID: "details", Lines: []string{"", "b"}},
			{ID: "other", Lines: []string{"", "c"}},
		},
	},
	{
		name: "empty and repeated sections kept separate",
		raw:  head + "## Comments\n\n## Comments\n\nx\n## Summary\n",
		want: []Section{{ID: "title", Lines: []string{"# T-0001 · ENH: Title"}}, {ID: "comments", Lines: []string{""}}, {ID: "comments", Lines: []string{"", "x"}}, {ID: "summary", Lines: []string{}}},
	},
	{
		name: "h1 not on first line and metadata omitted",
		raw:  "\nmeta - Status: open\n\n" + head + "## Summary\n\ns\n",
		want: []Section{{ID: "title", Lines: []string{"# T-0001 · ENH: Title"}}, {ID: "summary", Lines: []string{"", "s"}}},
	},
	{
		name: "no h1",
		raw:  "- Status: open\n\n## Details\n\nd\n",
		want: []Section{{ID: "details", Lines: []string{"", "d"}}},
	},
	{
		name: "crlf",
		raw:  "# T-0001 · ENH: Title\r\n\r\n## Details\r\n\r\nd\r\n",
		want: []Section{{ID: "title", Lines: []string{"# T-0001 · ENH: Title"}}, {ID: "details", Lines: []string{"", "d"}}},
	},
	{
		name: "unknown header before first known section",
		raw:  head + "## Stray\n\nbody\n## Summary\n\ns\n",
		want: []Section{{ID: "title", Lines: []string{"# T-0001 · ENH: Title"}}, {ID: "other", Lines: []string{"", "body"}}, {ID: "summary", Lines: []string{"", "s"}}},
	},
	{
		name: "duplicate h1 and bare header marker",
		raw:  "# T-0001 · ENH: One\n# T-0002 · ENH: Two\nmeta\n## \n\n## Summary\n\na\n## \n\nx\n",
		want: []Section{{ID: "title", Lines: []string{"# T-0001 · ENH: One"}}, {ID: "other", Lines: []string{""}}, {ID: "summary", Lines: []string{"", "a"}}, {ID: "other", Lines: []string{"", "x"}}},
	},
	{name: "empty input", raw: "", want: nil},
}

func TestSplitSections(t *testing.T) {
	for _, tt := range splitCases {
		t.Run(tt.name, func(t *testing.T) {
			orig := []byte(tt.raw)
			got := SplitSections(orig)
			if string(orig) != tt.raw {
				t.Fatalf("input modified")
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %#v, want %#v", got, tt.want)
			}
			assertBodiesClean(t, got)
		})
	}
}

func assertBodiesClean(t *testing.T, got []Section) {
	t.Helper()
	for _, sec := range got {
		for _, line := range sec.Lines {
			if strings.HasPrefix(line, "## ") {
				t.Fatalf("section %q contains header line %q", sec.ID, line)
			}
			if strings.HasPrefix(line, "# T-") && sec.ID != "title" {
				t.Fatalf("section %q contains h1 line %q", sec.ID, line)
			}
		}
	}
}
