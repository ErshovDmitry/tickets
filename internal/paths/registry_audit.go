// registry_audit.go implements the append-only audit trail of the v2
// registry (plan C4): the shape of one history record, the seams that stamp
// it (time, OS user) and the builders the write path uses for the three
// actions. Reading history is covered by decodeHistory.
package paths

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/user"
	"time"
)

// Audit actions, exactly the values stored in history[].action.
const (
	ActionAdd    = "add"
	ActionEdit   = "edit"
	ActionRemove = "remove"
)

// actorUnknown is the actor fallback when os/user.Current fails: an audit
// entry must never make the command itself fail (plan C4/L5).
const actorUnknown = "unknown"

// Change is one field transition of an audit record. For add the transition
// is "" -> value, for remove value -> "", for edit old -> new.
type Change struct {
	Field string `json:"field"`
	From  string `json:"from"`
	To    string `json:"to"`
}

// HistoryEntry is one audit record. At is RFC3339 UTC, Project is the
// project NAME (never the path) and the changes carry no timestamps: those
// live in the entry itself. The struct doubles as the on-disk schema, so
// history records are decoded as strictly as the rest of the file.
type HistoryEntry struct {
	At      string   `json:"at"`
	Action  string   `json:"action"`
	Project string   `json:"project"`
	Reason  string   `json:"reason"`
	Actor   string   `json:"actor"`
	Changes []Change `json:"changes"`
}

// registryNow and registryActor are seams: tests pin the audit timestamp and
// simulate an os/user.Current failure (which also needs the userCurrent seam
// below, since the stdlib result is cached per process).
var (
	registryNow   = time.Now
	registryActor = currentUsername
	userCurrent   = user.Current
)

// currentUsername returns the OS user name recorded as the audit actor. A
// failure or an empty name is not an error for the caller: the entry records
// actorUnknown instead (plan C4/L5).
func currentUsername() string {
	u, err := userCurrent()
	if err != nil || u.Username == "" {
		return actorUnknown
	}
	return u.Username
}

// newEntry stamps one audit record: the RFC3339 UTC timestamp, the action,
// the project name and the actor resolved at call time.
func newEntry(action, project, reason string, changes []Change) HistoryEntry {
	return HistoryEntry{
		At:      registryNow().UTC().Format(time.RFC3339),
		Action:  action,
		Project: project,
		Reason:  reason,
		Actor:   registryActor(),
		Changes: changes,
	}
}

// NewAdd builds the audit record of an added project: all three fields as
// "" -> value, in the fixed order name, path, description.
func NewAdd(p Project, reason string) HistoryEntry {
	return newEntry(ActionAdd, p.Name, reason, []Change{
		{Field: "name", To: p.Name},
		{Field: "path", To: p.Path},
		{Field: "description", To: p.Description},
	})
}

// diffProject returns the fields that differ between old and next, in the
// fixed order path, description. An empty result means nothing changed.
func diffProject(old, next Project) []Change {
	var changes []Change
	if old.Path != next.Path {
		changes = append(changes, Change{Field: "path", From: old.Path, To: next.Path})
	}
	if old.Description != next.Description {
		changes = append(changes, Change{Field: "description", From: old.Description, To: next.Description})
	}
	return changes
}

// NewEdit builds the audit record of an edited project from the diff alone.
// A write that changes nothing is refused with ErrRegistryNoChange before
// the file is touched (plan C4: exit 1, file untouched).
func NewEdit(old, next Project, reason string) (HistoryEntry, error) {
	changes := diffProject(old, next)
	if len(changes) == 0 {
		return HistoryEntry{}, &RegistryError{Kind: ErrRegistryNoChange, Name: next.Name,
			reason: fmt.Sprintf("project %q has no changed fields", next.Name)}
	}
	return newEntry(ActionEdit, next.Name, reason, changes), nil
}

// NewRemove builds the audit record of a removed project: a snapshot of
// name, path and description as value -> "". The removed entry's timestamps
// deliberately stay out of the snapshot (plan C4).
func NewRemove(p Project, reason string) HistoryEntry {
	return newEntry(ActionRemove, p.Name, reason, []Change{
		{Field: "name", From: p.Name},
		{Field: "path", From: p.Path},
		{Field: "description", From: p.Description},
	})
}

// decodeHistory accepts an absent key and an explicit null as "no history" —
// a v1 registry has neither, the trail only exists since v2. A non-array is
// a config error. Entries are decoded strictly (unknown field, non-array,
// trailing data), but their content is NOT validated semantically: the trail
// is append-only, so an action added by a future binary must not stop an
// older one from reading the file.
func decodeHistory(raw json.RawMessage) ([]HistoryEntry, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	if trimmed[0] != '[' {
		return nil, &RegistryError{reason: `"history" must be an array`}
	}
	var entries []HistoryEntry
	if err := decodeStrict(trimmed, &entries); err != nil {
		return nil, fmt.Errorf(`"history": %w`, err)
	}
	return entries, nil
}
