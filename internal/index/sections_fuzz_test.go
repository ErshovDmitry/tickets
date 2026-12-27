package index

import (
	"strings"
	"testing"
)

func FuzzSplitSections(f *testing.F) {
	full := "# T-0001 · ENH: Title\n\n- Status: open\n\n## Summary (Кратко)\n\ns\n## Details\n\nd\n## Custom\n\nc\n"
	for _, s := range []string{full, strings.ReplaceAll(full, "\n", "\r\n"), "", "## \n# T-0001 · \n## Summary"} {
		f.Add([]byte(s))
	}
	allowed := map[string]bool{"title": true, "summary": true, "details": true, "user-comments": true, "comments": true, "journal": true, "other": true}
	f.Fuzz(func(t *testing.T, raw []byte) {
		orig := string(raw)
		secs := SplitSections(raw)
		if string(raw) != orig {
			t.Fatal("input modified")
		}
		titles := 0
		for i, sec := range secs {
			if !allowed[sec.ID] || (sec.ID == "title" && (i != 0 || len(sec.Lines) > 1 || titles > 0)) {
				t.Fatalf("bad section at %d: %q", i, sec.ID)
			}
			if sec.ID == "title" {
				titles++
			}
			for _, line := range sec.Lines {
				if strings.HasPrefix(line, "## ") {
					t.Fatal("body contains header line")
				}
			}
		}
	})
}
