package paths

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
)

// TestLoadRegistryV2 pins the v2 document (plan C2/C4): created_at and
// updated_at per entry, plus the history trail with its full record shape.
func TestLoadRegistryV2(t *testing.T) {
	configDir := withConfigDir(t)
	root := t.TempDir()
	alpha := root + "/alpha"
	beta := root + "/beta"
	writeRegistryFile(t, configDir, `{
	  "version": 2,
	  "projects": [
	    {"name": "alpha", "path": `+strconv.Quote(alpha)+`, "description": "first",
	     "created_at": "2026-12-01T09:15:04Z", "updated_at": "2026-12-02T10:00:00Z"},
	    {"name": "beta", "path": `+strconv.Quote(beta)+`}
	  ],
	  "history": [
	    {"at": "2026-12-01T09:15:04Z", "action": "add", "project": "alpha",
	     "reason": "начало", "actor": "erdmitry",
	     "changes": [{"field": "name", "from": "", "to": "alpha"}]}
	  ]
	}`)
	reg, err := LoadRegistry()
	if err != nil {
		t.Fatalf("LoadRegistry: %v", err)
	}
	if len(reg.Projects) != 2 {
		t.Fatalf("projects = %d, want 2", len(reg.Projects))
	}
	if got := reg.Projects[0]; got.CreatedAt != "2026-12-01T09:15:04Z" || got.UpdatedAt != "2026-12-02T10:00:00Z" {
		t.Errorf("alpha timestamps = %q/%q, want the file values", got.CreatedAt, got.UpdatedAt)
	}
	if got := reg.Projects[1]; got.CreatedAt != "" || got.UpdatedAt != "" {
		t.Errorf("beta timestamps = %q/%q, want empty (absent keys)", got.CreatedAt, got.UpdatedAt)
	}
	if len(reg.History) != 1 {
		t.Fatalf("history = %d, want 1", len(reg.History))
	}
	entry := reg.History[0]
	if entry.At != "2026-12-01T09:15:04Z" || entry.Action != ActionAdd || entry.Project != "alpha" ||
		entry.Reason != "начало" || entry.Actor != "erdmitry" {
		t.Errorf("history entry = %+v, want the file values", entry)
	}
	if len(entry.Changes) != 1 || entry.Changes[0] != (Change{Field: "name", To: "alpha"}) {
		t.Errorf("changes = %+v, want one name change", entry.Changes)
	}
}

// TestLoadRegistryV1HasNoAudit pins the v1 read path (plan C2/AC2.1): a file
// without timestamps and without history loads with empty values and the
// values are never invented on read.
func TestLoadRegistryV1HasNoAudit(t *testing.T) {
	configDir := withConfigDir(t)
	writeRegistryFile(t, configDir, registryJSON(t, []map[string]string{entry("alpha", t.TempDir())}))
	reg, err := LoadRegistry()
	if err != nil {
		t.Fatalf("LoadRegistry: %v", err)
	}
	if len(reg.History) != 0 {
		t.Errorf("history = %+v, want empty for a v1 file", reg.History)
	}
	if p := reg.Projects[0]; p.CreatedAt != "" || p.UpdatedAt != "" {
		t.Errorf("timestamps = %q/%q, want empty for a v1 entry", p.CreatedAt, p.UpdatedAt)
	}
}

// TestLoadRegistryHistoryEmpty pins the accepted spellings of "no history":
// an absent key, an explicit null and an empty array all load as no history.
func TestLoadRegistryHistoryEmpty(t *testing.T) {
	configDir := withConfigDir(t)
	cases := map[string]string{
		"absent": `{"version":2,"projects":[]}`,
		"null":   `{"version":2,"projects":[],"history":null}`,
		"empty":  `{"version":2,"projects":[],"history":[]}`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			writeRegistryFile(t, configDir, content)
			reg, err := LoadRegistry()
			if err != nil {
				t.Fatalf("LoadRegistry: %v", err)
			}
			if len(reg.History) != 0 {
				t.Errorf("history = %+v, want empty", reg.History)
			}
		})
	}
}

// TestLoadRegistryHistoryInvalid pins the rejected history documents: a
// non-array, an unknown field inside a record and trailing data all stay
// config errors (strict decoding is unchanged by v2).
func TestLoadRegistryHistoryInvalid(t *testing.T) {
	configDir := withConfigDir(t)
	tests := []struct {
		name    string
		history string
		hint    string
	}{
		{"object", `{}`, `"history" must be an array`},
		{"string", `"nope"`, `"history" must be an array`},
		{"unknown field", `[{"at":"2026-12-01T09:15:04Z","extra":1}]`, "unknown field"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			writeRegistryFile(t, configDir, `{"version":2,"projects":[],"history":`+tt.history+`}`)
			reg, err := LoadRegistry()
			if reg != nil {
				t.Errorf("LoadRegistry = %+v, want nil", reg)
			}
			if !errors.Is(err, ErrRegistryInvalid) {
				t.Fatalf("err = %v, want ErrRegistryInvalid", err)
			}
			if !strings.Contains(err.Error(), tt.hint) {
				t.Errorf("err = %q, want hint %q", err, tt.hint)
			}
		})
	}
}

// TestDecodeHistoryTrailingData covers what a document test cannot: the raw
// history value itself carrying data after its JSON array (the outer document
// decoder stops at the end of the whole object, so this branch is only
// reachable through decodeHistory).
func TestDecodeHistoryTrailingData(t *testing.T) {
	_, err := decodeHistory(json.RawMessage(`[{"at":"x"}] []`))
	if err == nil {
		t.Fatal("decodeHistory = nil error, want trailing-data rejection")
	}
	if !strings.Contains(err.Error(), "trailing data") {
		t.Errorf("err = %q, want trailing-data hint", err)
	}
}
