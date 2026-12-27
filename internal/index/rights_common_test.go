package index

import "testing"

func TestRightsCommon_Inheritance(t *testing.T) {
	a := indexACE{aceType: 0, mask: 0x1f01ff, sid: "S-1-5-18"}
	b := indexACE{aceType: 0, mask: 0x1f01ff, sid: "S-1-5-19"}
	cases := []struct {
		name    string
		root    []indexACE
		sources [][]indexACE
		want    bool
	}{
		{"equal", []indexACE{a}, [][]indexACE{{a}}, true},
		{"empty sources", []indexACE{a}, nil, true},
		{"empty both", nil, [][]indexACE{nil}, true},
		{"other mask", []indexACE{a}, [][]indexACE{{indexACE{aceType: 0, mask: 1, sid: a.sid}}}, false},
		{"other sid", []indexACE{a}, [][]indexACE{{indexACE{aceType: 0, mask: a.mask, sid: b.sid}}}, false},
		{"other type", []indexACE{a}, [][]indexACE{{indexACE{aceType: 1, mask: a.mask, sid: a.sid}}}, false},
		{"extra ace", []indexACE{a}, [][]indexACE{{a, b}}, false},
		{"missing ace", []indexACE{a, b}, [][]indexACE{{a}}, false},
		{"order", []indexACE{a, b}, [][]indexACE{{b, a}}, false},
		{"second source differs", []indexACE{a}, [][]indexACE{{a}, {b}}, false},
	}
	for _, tc := range cases {
		if got := indexInheritanceAllowed(tc.root, tc.sources); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
	if equalIndexACEs([]indexACE{a}, []indexACE{a}) != true || equalIndexACEs([]indexACE{a}, []indexACE{b}) != false {
		t.Error("equalIndexACEs mismatch")
	}
}
