package index

import (
	"bytes"
	"encoding/binary"
	"encoding/gob"
	"errors"
	"fmt"
	"hash/crc32"
	"reflect"
	"time"
)

const (
	FormatVersion uint32 = 1
	formatMagic          = "TKTIDX\x00\x00"
	formatHeader         = 24
)

var (
	ErrEncode   = errors.New("index encode failed")
	ErrMagic    = errors.New("index magic mismatch")
	ErrVersion  = errors.New("index format version mismatch")
	ErrLength   = errors.New("index length mismatch")
	ErrChecksum = errors.New("index checksum mismatch")
	ErrDecode   = errors.New("index decode failed")
)

// Snapshot is the serialized index: records, their inverted postings and the
// build timestamp.
type Snapshot struct {
	Records  []Record
	Postings *Postings
	Built    time.Time
}

// Encode serializes a snapshot behind the 24-byte big-endian header and rejects
// snapshots whose postings are absent or do not match the records.
func Encode(s *Snapshot) ([]byte, error) {
	if !validSnapshot(s) {
		return nil, fmt.Errorf("%w: snapshot postings do not match records", ErrEncode)
	}
	var payload bytes.Buffer
	if err := gob.NewEncoder(&payload).Encode(s); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrEncode, err)
	}
	body := payload.Bytes()
	out := make([]byte, formatHeader+len(body))
	copy(out, formatMagic)
	binary.BigEndian.PutUint32(out[8:12], FormatVersion)
	binary.BigEndian.PutUint64(out[12:20], uint64(len(body)))
	binary.BigEndian.PutUint32(out[20:24], crc32.ChecksumIEEE(body))
	copy(out[formatHeader:], body)
	return out, nil
}

// Decode parses and verifies a snapshot. WHY: a partially decoded snapshot is
// never returned and postings are not trusted from the file — positions are
// recomputed from the records, so corrupted coordinates cannot panic search.
func Decode(b []byte) (*Snapshot, error) {
	if len(b) < formatHeader {
		return nil, ErrLength
	}
	if string(b[:8]) != formatMagic {
		return nil, ErrMagic
	}
	if v := binary.BigEndian.Uint32(b[8:12]); v != FormatVersion {
		return nil, fmt.Errorf("%w: %d", ErrVersion, v)
	}
	body := b[formatHeader:]
	if binary.BigEndian.Uint64(b[12:20]) != uint64(len(body)) {
		return nil, ErrLength
	}
	if crc32.ChecksumIEEE(body) != binary.BigEndian.Uint32(b[20:24]) {
		return nil, ErrChecksum
	}
	var snap Snapshot
	r := bytes.NewReader(body)
	if err := gob.NewDecoder(r).Decode(&snap); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDecode, err)
	}
	if r.Len() != 0 || !validSnapshot(&snap) {
		return nil, fmt.Errorf("%w: trailing bytes or inconsistent snapshot", ErrDecode)
	}
	return &snap, nil
}

func validSnapshot(s *Snapshot) bool {
	if s == nil || s.Postings == nil {
		return false
	}
	return reflect.DeepEqual(BuildPostings(s.Records), s.Postings)
}
