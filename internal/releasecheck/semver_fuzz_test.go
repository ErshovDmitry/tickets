package releasecheck

import (
	"fmt"
	"testing"
)

func FuzzParseVersion(f *testing.F) {
	f.Add("1.2.3")
	f.Add("v1.2.3-rc.1")
	f.Add("1.2.3+build")
	f.Add("0001.02.0003")
	f.Add("1.2")
	f.Add("")
	f.Fuzz(func(t *testing.T, s string) {
		sv, ok := parseVersion(s)
		if !ok {
			return
		}
		if sv.maj < 0 || sv.min < 0 || sv.pat < 0 {
			t.Fatalf("parseVersion(%q) = %+v, want non-negative segments", s, sv)
		}
		if sv.hasPre && sv.pre == "" {
			t.Fatalf("parseVersion(%q) = %+v, want a non-empty prerelease when hasPre", s, sv)
		}
		base := fmt.Sprintf("%d.%d.%d", sv.maj, sv.min, sv.pat)
		again, ok := parseVersion(base)
		if !ok || again.maj != sv.maj || again.min != sv.min || again.pat != sv.pat || again.hasPre {
			t.Fatalf("parseVersion(%q) = %+v; canonical base %q re-parses to %+v (ok=%v)", s, sv, base, again, ok)
		}
	})
}
