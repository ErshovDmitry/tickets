package index

import (
	"time"

	"ticket/internal/store"
)

// Status is the non-writing diagnostic view of the index and store.
type Status struct {
	State         State
	Tickets       int
	Built         time.Time
	FormatVersion uint32
	ReadOnly      bool
	Pending       int
	Unreadable    int
}

// WHY: replaceable writability check keeps Inspect tests independent of host permissions.
var statusWritable = func(dir string) (bool, error) {
	if _, err := store.NewReadOnly(dir); err != nil {
		return false, err
	}
	if _, err := store.New(dir); err != nil {
		return false, nil
	}
	return true, nil
}

// Inspect reports index state and reconciliation counters without writing the index.
// WHY: diagnostics never call Save, so the index bytes and build timestamp stay untouched.
func Inspect(dir string) (Status, []Warning, error) {
	writable, err := statusWritable(dir)
	if err != nil {
		return Status{}, nil, err
	}
	status := Status{State: StateUnavailable, FormatVersion: FormatVersion, ReadOnly: !writable}
	snap, state, _ := Load(dir)
	status.State = state
	var res BuildResult
	if state == StateOK {
		status.Tickets = len(snap.Records)
		status.Built = snap.Built
		res = Reconcile(snap, dir)
	} else {
		res = Build(dir)
	}
	status.Pending = res.Pending
	status.Unreadable = res.Unreadable
	return status, res.Warnings, nil
}

// DumpRecord is one `index dump --json` row; the alias reuses Hit's JSON tags.
type DumpRecord = Hit

// Dump returns every record in snapshot order without filtering or sorting.
func Dump(s *Snapshot) []DumpRecord {
	out := []DumpRecord{}
	if s == nil {
		return out
	}
	for _, rec := range s.Records {
		out = append(out, dumpRecord(rec))
	}
	return out
}

func dumpRecord(rec Record) DumpRecord {
	ids := make([]string, len(rec.Sections))
	for i, sec := range rec.Sections {
		ids[i] = sec.ID
	}
	return DumpRecord{
		Number:   rec.Number,
		Status:   rec.Status,
		Where:    rec.Where,
		Type:     rec.Type,
		Title:    rec.Title,
		Sections: ids,
		Snippet:  rec.Snippet,
	}
}
