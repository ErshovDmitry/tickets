package paths

import (
	"errors"
	"fmt"
	"os/user"
	"path/filepath"
	"testing"
	"time"
)

// pinAudit fixes the audit seams for one test: a constant timestamp and a
// constant actor. The seams are process-global, so tests using them must
// stay sequential (no t.Parallel).
func pinAudit(t *testing.T) {
	t.Helper()
	prevNow, prevActor := registryNow, registryActor
	registryNow = func() time.Time { return time.Date(2026, 12, 1, 9, 15, 4, 0, time.UTC) }
	registryActor = func() string { return "erdmitry" }
	t.Cleanup(func() { registryNow, registryActor = prevNow, prevActor })
}

// TestNewAddRecord pins the add record (plan C4/AC4.1): three changes in the
// order name, path, description, each as "" -> value.
func TestNewAddRecord(t *testing.T) {
	pinAudit(t)
	project := Project{Name: "alpha", Path: "/srv/a", Description: "первый"}
	entry := NewAdd(project, "начало")
	if entry.Action != ActionAdd || entry.Project != "alpha" || entry.Reason != "начало" || entry.Actor != "erdmitry" {
		t.Errorf("entry = %+v, want the add record of alpha by erdmitry", entry)
	}
	if entry.At != "2026-12-01T09:15:04Z" {
		t.Errorf("At = %q, want the pinned RFC3339 UTC stamp", entry.At)
	}
	want := []Change{
		{Field: "name", To: "alpha"},
		{Field: "path", To: "/srv/a"},
		{Field: "description", To: "первый"},
	}
	if len(entry.Changes) != len(want) {
		t.Fatalf("changes = %+v, want %+v", entry.Changes, want)
	}
	for i := range want {
		if entry.Changes[i] != want[i] {
			t.Errorf("changes[%d] = %+v, want %+v", i, entry.Changes[i], want[i])
		}
	}
}

// TestNewEditDiff pins the edit record (plan C4/AC4.2): only the changed
// fields, in the order path, description; an unchanged write is refused.
func TestNewEditDiff(t *testing.T) {
	pinAudit(t)
	old := Project{Name: "alpha", Path: "/old", Description: "было"}
	tests := []struct {
		name string
		next Project
		want []Change
	}{
		{"path only", Project{Name: "alpha", Path: "/new", Description: "было"},
			[]Change{{Field: "path", From: "/old", To: "/new"}}},
		{"description only", Project{Name: "alpha", Path: "/old", Description: "стало"},
			[]Change{{Field: "description", From: "было", To: "стало"}}},
		{"both", Project{Name: "alpha", Path: "/new", Description: "стало"},
			[]Change{{Field: "path", From: "/old", To: "/new"}, {Field: "description", From: "было", To: "стало"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entry, err := NewEdit(old, tt.next, "переезд")
			if err != nil {
				t.Fatalf("NewEdit: %v", err)
			}
			if entry.Action != ActionEdit || entry.Project != "alpha" || entry.Reason != "переезд" {
				t.Errorf("entry = %+v, want the edit record of alpha", entry)
			}
			if len(entry.Changes) != len(tt.want) {
				t.Fatalf("changes = %+v, want %+v", entry.Changes, tt.want)
			}
			for i := range tt.want {
				if entry.Changes[i] != tt.want[i] {
					t.Errorf("changes[%d] = %+v, want %+v", i, entry.Changes[i], tt.want[i])
				}
			}
		})
	}
}

// TestNewEditNoChange pins AC4.2: an edit touching nothing reports
// ErrRegistryNoChange and produces no record.
func TestNewEditNoChange(t *testing.T) {
	pinAudit(t)
	old := Project{Name: "alpha", Path: "/old", Description: "было"}
	entry, err := NewEdit(old, old, "переезд")
	if !errors.Is(err, ErrRegistryNoChange) {
		t.Fatalf("err = %v, want ErrRegistryNoChange", err)
	}
	if entry.At != "" || entry.Action != "" || entry.Changes != nil {
		t.Errorf("entry = %+v, want the zero value", entry)
	}
}

// TestNewRemoveSnapshot pins AC4.3: removal records a snapshot of name, path
// and description as value -> "", and no timestamps.
func TestNewRemoveSnapshot(t *testing.T) {
	pinAudit(t)
	project := Project{Name: "alpha", Path: "/srv/a", Description: "первый",
		CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-02-02T00:00:00Z"}
	entry := NewRemove(project, "удаление")
	if entry.Action != ActionRemove || entry.Project != "alpha" || entry.Reason != "удаление" {
		t.Errorf("entry = %+v, want the remove record of alpha", entry)
	}
	want := []Change{
		{Field: "name", From: "alpha"},
		{Field: "path", From: "/srv/a"},
		{Field: "description", From: "первый"},
	}
	if len(entry.Changes) != len(want) {
		t.Fatalf("changes = %+v, want %+v", entry.Changes, want)
	}
	for i := range want {
		if entry.Changes[i] != want[i] {
			t.Errorf("changes[%d] = %+v (timestamps must stay out of the snapshot), want %+v", i, entry.Changes[i], want[i])
		}
	}
}

// TestCurrentUsernameFallback pins AC4.5: a failing os/user.Current yields
// the "unknown" actor instead of an error.
func TestCurrentUsernameFallback(t *testing.T) {
	prev := userCurrent
	t.Cleanup(func() { userCurrent = prev })
	userCurrent = func() (*user.User, error) { return nil, errors.New("no user database") }
	if got := currentUsername(); got != actorUnknown {
		t.Errorf("currentUsername = %q, want %q", got, actorUnknown)
	}
	userCurrent = func() (*user.User, error) { return &user.User{Username: ""}, nil }
	if got := currentUsername(); got != actorUnknown {
		t.Errorf("currentUsername with an empty name = %q, want %q", got, actorUnknown)
	}
	userCurrent = func() (*user.User, error) { return &user.User{Username: "erdmitry"}, nil }
	if got := currentUsername(); got != "erdmitry" {
		t.Errorf("currentUsername = %q, want the OS user name", got)
	}
}

// TestAuditTimestampFormat pins AC4.4: the stamped time parses as RFC3339
// and ends with Z, whatever the local time zone is.
func TestAuditTimestampFormat(t *testing.T) {
	prevNow, prevActor := registryNow, registryActor
	t.Cleanup(func() { registryNow, registryActor = prevNow, prevActor })
	registryNow = func() time.Time {
		return time.Date(2026, 12, 1, 12, 15, 4, 98765, time.FixedZone("MSK", 3*60*60))
	}
	registryActor = func() string { return "erdmitry" }
	entry := NewAdd(Project{Name: "alpha", Path: "/srv/a"}, "начало")
	if _, err := time.Parse(time.RFC3339, entry.At); err != nil {
		t.Errorf("At = %q does not parse as RFC3339: %v", entry.At, err)
	}
	if entry.At != "2026-12-01T09:15:04Z" {
		t.Errorf("At = %q, want the UTC second-precision stamp", entry.At)
	}
}

// TestSaveRegistryKeepsFullHistory pins AC4.6: the audit trail is
// append-only and never truncated. A registry written with 120 records
// keeps all of them in order, and the next write appends to the trail
// without touching the earlier records.
func TestSaveRegistryKeepsFullHistory(t *testing.T) {
	pinAudit(t)
	const total = 120
	withConfigDir(t)
	root := t.TempDir()
	created, err := SaveRegistry(func(registry *Registry) error {
		for i := range total {
			name := fmt.Sprintf("p%03d", i)
			registry.Projects = append(registry.Projects,
				Project{Name: name, Path: filepath.Join(root, name)})
			registry.History = append(registry.History,
				newEntry(ActionAdd, name, fmt.Sprintf("step %03d", i), nil))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("SaveRegistry: %v", err)
	}
	assertHistory(t, created, total)

	appended, err := SaveRegistry(func(registry *Registry) error {
		registry.History = append(registry.History, newEntry(ActionEdit, "p000", "второй цикл", nil))
		return nil
	})
	if err != nil {
		t.Fatalf("SaveRegistry (second cycle): %v", err)
	}
	assertHistory(t, appended, total+1)
	assertHistory(t, mustLoadRegistry(t), total+1)
}

// mustLoadRegistry reads the registry the test just wrote.
func mustLoadRegistry(t *testing.T) *Registry {
	t.Helper()
	registry, err := LoadRegistry()
	if err != nil {
		t.Fatalf("LoadRegistry: %v", err)
	}
	return registry
}

// assertHistory checks the trail length and the order of the records: entry
// i of the first batch must still carry "step i" and sit at index i, so a
// dropped, reordered or truncated record fails the test.
func assertHistory(t *testing.T, registry *Registry, want int) {
	t.Helper()
	if len(registry.History) != want {
		t.Fatalf("history = %d records, want %d (the trail must not be truncated)", len(registry.History), want)
	}
	for i := range want - 1 {
		if registry.History[i].Project != fmt.Sprintf("p%03d", i) ||
			registry.History[i].Reason != fmt.Sprintf("step %03d", i) {
			t.Errorf("history[%d] = %+v, want p%03d/step %03d at that index", i, registry.History[i], i, i)
		}
	}
}
