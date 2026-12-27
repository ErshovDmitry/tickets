package index

import (
	"bytes"
	"encoding/binary"
	"encoding/gob"
	"errors"
	"hash/crc32"
	"reflect"
	"testing"
	"time"
)

func testSnapshot() *Snapshot {
	stamp := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	rec := Record{Number: "T-0001", Status: "open", Where: "main", Type: "ENH", Priority: "P2",
		Project: "MVP", Title: "Тикет", Snippet: "первая строка", Name: "T-0001-open.md", Size: 42, ModTime: stamp,
		Sections: []Section{{ID: "title", Lines: []string{"# T-0001 · ENH: Тикет"}}, {ID: "details", Lines: []string{"первая строка", "вторая"}}}}
	recs := []Record{rec}
	return &Snapshot{Records: recs, Postings: BuildPostings(recs), Built: stamp}
}
func normalize(s *Snapshot) *Snapshot {
	s.Records = append([]Record(nil), s.Records...)
	for i := range s.Records {
		s.Records[i].ModTime = time.Time{}
	}
	return s
}
func reencodeDecode(s *Snapshot) (*Snapshot, error) {
	b, err := Encode(s)
	if err != nil {
		return nil, err
	}
	return Decode(b)
}
func decodeSeeds(tb testing.TB) [][]byte {
	valid, err := Encode(testSnapshot())
	if err != nil {
		tb.Fatal(err)
	}
	bad := bytes.Clone(valid)
	bad[len(bad)-1] ^= 0xff
	return [][]byte{valid, {}, valid[:10], bad}
}
func TestFormat_RoundTrip(t *testing.T) {
	want := testSnapshot()
	got, err := reencodeDecode(want)
	if err != nil {
		t.Fatal(err)
	} else if !got.Built.Equal(want.Built) || !got.Records[0].ModTime.Equal(want.Records[0].ModTime) || !reflect.DeepEqual(normalize(got), normalize(want)) {
		t.Fatalf("snapshot = %+v, want %+v", got, want)
	}
}
func frame(payload []byte) []byte {
	out := make([]byte, formatHeader+len(payload))
	copy(out, formatMagic)
	binary.BigEndian.PutUint32(out[8:12], FormatVersion)
	binary.BigEndian.PutUint64(out[12:20], uint64(len(payload)))
	binary.BigEndian.PutUint32(out[20:24], crc32.ChecksumIEEE(payload))
	copy(out[formatHeader:], payload)
	return out
}
func framed(t *testing.T, v any) []byte {
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(v); err != nil {
		t.Fatal(err)
	}
	return frame(buf.Bytes())
}
func TestFormat_Reject(t *testing.T) {
	valid, err := Encode(testSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	with := func(edit func([]byte) []byte) []byte { return edit(bytes.Clone(valid)) }
	changed := with(func(b []byte) []byte { b[len(b)-1] ^= 0xff; return b })
	big, small := bytes.Clone(valid), bytes.Clone(valid)
	binary.BigEndian.PutUint64(big[12:20], uint64(len(valid)))
	binary.BigEndian.PutUint64(small[12:20], uint64(len(valid)-formatHeader-1))
	check := func(name string, in []byte, want error) {
		if snap, err := Decode(in); !errors.Is(err, want) || snap != nil {
			t.Errorf("%s: Decode = (%v, %v), want (nil, %v)", name, snap, err, want)
		}
	}
	check("empty", nil, ErrLength)
	check("empty-payload", frame(nil), ErrDecode)
	check("short-header", valid[:23], ErrLength)
	check("magic", with(func(b []byte) []byte { b[0] = 'X'; return b }), ErrMagic)
	check("version", with(func(b []byte) []byte { b[11] = 2; return b }), ErrVersion)
	check("payload-truncated", valid[:len(valid)-1], ErrLength)
	check("length-bigger", big, ErrLength)
	check("length-smaller", small, ErrLength)
	check("extra-byte", append(bytes.Clone(valid), 0), ErrLength)
	check("checksum", changed, ErrChecksum)
	check("bad-gob", frame([]byte{1, 2, 3}), ErrDecode)
	check("trailing-gob", frame(append(bytes.Clone(valid[formatHeader:]), 0)), ErrDecode)
	check("nil-postings", framed(t, &Snapshot{Records: testSnapshot().Records}), ErrDecode)
	for _, p := range []Posting{{Record: 9}, {Section: 9}, {Line: 9}} {
		s := testSnapshot()
		s.Postings = &Postings{Words: []string{"x"}, ByWord: map[string][]Posting{"x": {p}}}
		check("posting-oob", framed(t, s), ErrDecode)
	}
	good, bad := testSnapshot(), testSnapshot()
	bad.Postings = BuildPostings(nil)
	for _, s := range []*Snapshot{nil, {Records: good.Records}, bad} {
		if b, err := Encode(s); !errors.Is(err, ErrEncode) || b != nil {
			t.Errorf("Encode(%v) = (%v, %v), want (nil, ErrEncode)", s, b, err)
		}
	}
}
