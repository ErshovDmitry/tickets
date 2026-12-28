package index

import (
	"fmt"
	"testing"
	"time"
)

func TestScale_WarnThreshold(t *testing.T) {
	cases := []struct {
		name string
		snap *Snapshot
		want bool
	}{
		{"nil", nil, false},
		{"empty", &Snapshot{}, false},
		{"10000", &Snapshot{Records: make([]Record, 10000)}, false},
		{"10001", &Snapshot{Records: make([]Record, 10001)}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ExceedsScale(tc.snap); got != tc.want {
				t.Fatalf("ExceedsScale = %v, want %v", got, tc.want)
			}
		})
	}
}

func BenchmarkIndexSearch9999(b *testing.B) {
	const count = 9999
	mod := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	records := make([]Record, count)
	for i := range records {
		records[i] = Record{
			Number:   fmt.Sprintf("T-%04d", i+1),
			Status:   "open",
			Where:    "main",
			Type:     "ENH",
			Priority: "P2",
			Project:  "proj",
			Title:    fmt.Sprintf("benchmark ticket %d", i+1),
			Sections: []Section{{ID: "details", Lines: []string{"needle body line"}}},
			Snippet:  "needle body line",
			Name:     fmt.Sprintf("T-%04d-open.md", i+1),
			Size:     128,
			ModTime:  mod,
		}
	}
	postings := BuildPostings(records)
	query := Query{Terms: []string{"needle"}}
	b.ReportAllocs()
	b.ResetTimer()
	var hits []Hit
	for i := 0; i < b.N; i++ {
		hits = Search(records, postings, query)
	}
	b.StopTimer()
	if len(hits) != count {
		b.Fatalf("hits = %d, want %d", len(hits), count)
	}
}
