package index

import (
	"bytes"
	"reflect"
	"testing"
)

func FuzzDecode(f *testing.F) {
	for _, seed := range decodeSeeds(f) {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		orig := bytes.Clone(data)
		snap, err := Decode(data)
		if !bytes.Equal(data, orig) {
			t.Fatal("input modified")
		}
		if err != nil {
			if snap != nil {
				t.Fatal(err)
			}
			return
		}
		again, err := reencodeDecode(snap)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(normalize(snap), normalize(again)) {
			t.Fatal("roundtrip changed snapshot")
		}
	})
}
