package index

import (
	"time"

	"ticket/internal/store"
)

// WHY: replaceable clock keeps snapshot build timestamps deterministic in tests.
var buildNow = time.Now

// BuildResult carries the snapshot produced by Build or Reconcile together with
// the included sources, warnings and reconciliation counters.
type BuildResult struct {
	Snapshot   *Snapshot
	Sources    []Source
	Warnings   []Warning
	Pending    int
	Unreadable int
}

// Build walks dir once and builds a fresh snapshot from every readable source.
// A source whose record cannot be built is excluded with a warning.
func Build(dir string) BuildResult {
	sources, warnings := Walk(dir)
	records := make([]Record, 0, len(sources))
	kept := make([]Source, 0, len(sources))
	for _, src := range sources {
		rec, err := BuildRecord(src.Name, src.Where, src.Raw, src.Size, src.ModTime)
		if err != nil {
			warnings = append(warnings, Warning{Name: src.Name, Where: src.Where, Reason: store.ReadWarningReason(err), Err: err})
			continue
		}
		records = append(records, rec)
		kept = append(kept, src)
	}
	snap := &Snapshot{Records: records, Postings: BuildPostings(records), Built: buildNow()}
	return BuildResult{Snapshot: snap, Sources: kept, Warnings: warnings, Unreadable: countNotReadable(warnings)}
}

// Reconcile reuses previous records whose Where, Name, Size and ModTime still
// match; new, changed and missing sources are counted in Pending.
func Reconcile(prev *Snapshot, dir string) BuildResult {
	if prev == nil {
		return Build(dir)
	}
	byKey := make(map[string]Record, len(prev.Records))
	for _, rec := range prev.Records {
		byKey[sourceKey(rec.Where, rec.Name)] = rec
	}
	sources, warnings := Walk(dir)
	records := make([]Record, 0, len(prev.Records))
	kept := make([]Source, 0, len(sources))
	seen := make(map[string]bool, len(prev.Records))
	pending := 0
	for _, src := range sources {
		key := sourceKey(src.Where, src.Name)
		seen[key] = true
		// WHY: metadata-only reuse is intentional — a same-size edit with a preserved mtime stays invisible until a full rebuild (acceptance 18).
		if old, ok := byKey[key]; ok && old.Size == src.Size && old.ModTime.Equal(src.ModTime) {
			records = append(records, old)
			kept = append(kept, src)
			continue
		}
		pending++
		rec, err := BuildRecord(src.Name, src.Where, src.Raw, src.Size, src.ModTime)
		if err != nil {
			warnings = append(warnings, Warning{Name: src.Name, Where: src.Where, Reason: store.ReadWarningReason(err), Err: err})
			continue
		}
		records = append(records, rec)
		kept = append(kept, src)
	}
	for _, rec := range prev.Records {
		if !seen[sourceKey(rec.Where, rec.Name)] {
			pending++
		}
	}
	built := prev.Built
	if pending > 0 {
		built = buildNow()
	}
	snap := &Snapshot{Records: records, Postings: BuildPostings(records), Built: built}
	return BuildResult{Snapshot: snap, Sources: kept, Warnings: warnings, Pending: pending, Unreadable: countNotReadable(warnings)}
}

func sourceKey(where, name string) string {
	return where + "\x00" + name
}

func countNotReadable(warnings []Warning) int {
	count := 0
	for _, w := range warnings {
		if w.Reason == store.ReasonNotReadable {
			count++
		}
	}
	return count
}
