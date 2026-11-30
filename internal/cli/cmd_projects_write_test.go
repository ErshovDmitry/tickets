package cli_test

// T-0255: success paths of `ticket projects add|edit|remove` (plan C3/C5).
// Every fixture lives in the regSandbox temp tree: the registry is located
// through the userConfigDir seam (HOME/XDG_CONFIG_HOME/APPDATA), never the
// real HOME, and no test touches a real tickets dir.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// regDoc is the on-disk v2 document as the tests read it back.
type regDoc struct {
	Version  int `json:"version"`
	Projects []struct {
		Name        string `json:"name"`
		Path        string `json:"path"`
		Description string `json:"description"`
		CreatedAt   string `json:"created_at"`
		UpdatedAt   string `json:"updated_at"`
	} `json:"projects"`
	History []struct {
		At      string `json:"at"`
		Action  string `json:"action"`
		Project string `json:"project"`
		Reason  string `json:"reason"`
		Actor   string `json:"actor"`
		Changes []struct {
			Field string `json:"field"`
			From  string `json:"from"`
			To    string `json:"to"`
		} `json:"changes"`
	} `json:"history"`
}

// regRawRegistry returns the registry file bytes (empty when absent).
func regRawRegistry(t *testing.T, root string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(regTicketConfigDir(root), "ticket.json"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

// regLoadDoc decodes the registry file into regDoc.
func regLoadDoc(t *testing.T, root string) regDoc {
	t.Helper()
	var doc regDoc
	raw := regRawRegistry(t, root)
	if raw == "" {
		t.Fatalf("registry file %s is missing", filepath.Join(regTicketConfigDir(root), "ticket.json"))
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatalf("registry is not valid JSON: %v (raw=%s)", err, raw)
	}
	return doc
}

// assertRFC3339Z pins the L5 timestamp format: RFC3339, second precision,
// UTC ("Z").
func assertRFC3339Z(t *testing.T, what, stamp string) {
	t.Helper()
	if !strings.HasSuffix(stamp, "Z") {
		t.Errorf("%s = %q, want a UTC RFC3339 stamp ending in Z", what, stamp)
	}
	if _, err := time.Parse(time.RFC3339, stamp); err != nil {
		t.Errorf("%s = %q, not RFC3339: %v", what, stamp, err)
	}
}

// TestProjectsAddWritesV2 covers AC2/AC4.1: add appends the entry and the
// audit record, writes version 2 and stamps both timestamps with one clock
// read.
func TestProjectsAddWritesV2(t *testing.T) {
	root := regSandbox(t)
	store := filepath.Join(root, "alpha", "tickets")
	code, stdout, stderr := runRegCLI(t, []string{
		"projects", "add", "alpha", store, "--description", "Alpha tracker", "--reason", "первый",
	}, map[string]string{"TICKET_LANG": "en"})
	if code != 0 {
		t.Fatalf("projects add = %d, want 0 (stderr=%q)", code, stderr)
	}
	if !strings.Contains(stdout, "ticket: project alpha added (created ") {
		t.Errorf("stdout = %q, want the Q4 success line", stdout)
	}
	doc := regLoadDoc(t, root)
	if doc.Version != 2 {
		t.Errorf("version = %d, want 2", doc.Version)
	}
	if len(doc.Projects) != 1 {
		t.Fatalf("projects = %d, want 1", len(doc.Projects))
	}
	p := doc.Projects[0]
	if p.Name != "alpha" || p.Path != store || p.Description != "Alpha tracker" {
		t.Errorf("entry = %+v, want alpha/%s/Alpha tracker", p, store)
	}
	assertRFC3339Z(t, "created_at", p.CreatedAt)
	if p.UpdatedAt != p.CreatedAt {
		t.Errorf("updated_at = %q, want the created_at value %q", p.UpdatedAt, p.CreatedAt)
	}
	if len(doc.History) != 1 {
		t.Fatalf("history = %d entries, want 1", len(doc.History))
	}
	h := doc.History[0]
	if h.Action != "add" || h.Project != "alpha" || h.Reason != "первый" {
		t.Errorf("audit = %+v, want action=add project=alpha reason=первый", h)
	}
	if h.Actor == "" {
		t.Error("audit actor is empty")
	}
	assertRFC3339Z(t, "history at", h.At)
	if h.At != p.CreatedAt {
		t.Errorf("history at = %q, want the entry stamp %q", h.At, p.CreatedAt)
	}
	wantFields := []string{"name", "path", "description"}
	if len(h.Changes) != len(wantFields) {
		t.Fatalf("changes = %d, want %d", len(h.Changes), len(wantFields))
	}
	for i, field := range wantFields {
		if h.Changes[i].Field != field || h.Changes[i].From != "" {
			t.Errorf("changes[%d] = %+v, want field=%s from=\"\"", i, h.Changes[i], field)
		}
	}
}

// TestProjectsAddDefaultReason covers L4: an add without --reason stores the
// localized default reason instead of an empty string.
func TestProjectsAddDefaultReason(t *testing.T) {
	root := regSandbox(t)
	code, _, stderr := runRegCLI(t, []string{
		"projects", "add", "alpha", filepath.Join(root, "alpha"), "--description", "Alpha tracker",
	}, map[string]string{"TICKET_LANG": "en"})
	if code != 0 {
		t.Fatalf("projects add = %d, want 0 (stderr=%q)", code, stderr)
	}
	doc := regLoadDoc(t, root)
	if doc.History[0].Reason != "no reason given" {
		t.Errorf("reason = %q, want the EN default", doc.History[0].Reason)
	}
}

// TestProjectsEditUpgradesV1 covers AC1/AC4.7: a v1 entry keeps its empty
// created_at (no backfill), gains updated_at, and the file becomes v2 with
// exactly one edit record carrying only the changed field.
func TestProjectsEditUpgradesV1(t *testing.T) {
	root := regSandbox(t)
	regWriteRegistry(t, root, regProjectJSON("alpha", filepath.Join(root, "alpha"), "Alpha tracker"))
	code, stdout, stderr := runRegCLI(t, []string{
		"projects", "edit", "alpha", "--description", "Renamed tracker", "--reason", "уточнение",
	}, map[string]string{"TICKET_LANG": "en"})
	if code != 0 {
		t.Fatalf("projects edit = %d, want 0 (stderr=%q)", code, stderr)
	}
	if !strings.Contains(stdout, "ticket: project alpha updated (created unknown, updated ") {
		t.Errorf("stdout = %q, want the v1 created_at rendered as unknown", stdout)
	}
	doc := regLoadDoc(t, root)
	if doc.Version != 2 {
		t.Errorf("version = %d, want 2", doc.Version)
	}
	p := doc.Projects[0]
	if p.Description != "Renamed tracker" {
		t.Errorf("description = %q, want the edited value", p.Description)
	}
	if p.CreatedAt != "" {
		t.Errorf("created_at = %q, want empty (v1 entry is not backfilled)", p.CreatedAt)
	}
	assertRFC3339Z(t, "updated_at", p.UpdatedAt)
	if len(doc.History) != 1 {
		t.Fatalf("history = %d entries, want 1", len(doc.History))
	}
	h := doc.History[0]
	if h.Action != "edit" || h.Reason != "уточнение" {
		t.Errorf("audit = %+v, want action=edit reason=уточнение", h)
	}
	if len(h.Changes) != 1 || h.Changes[0].Field != "description" {
		t.Fatalf("changes = %+v, want only the description transition", h.Changes)
	}
	if h.Changes[0].From != "Alpha tracker" || h.Changes[0].To != "Renamed tracker" {
		t.Errorf("change = %+v, want Alpha tracker -> Renamed tracker", h.Changes[0])
	}
}

// TestProjectsRemoveWritesSnapshot covers AC4.3: remove drops the entry and
// records the snapshot of its name/path/description.
func TestProjectsRemoveWritesSnapshot(t *testing.T) {
	root := regSandbox(t)
	alpha := filepath.Join(root, "alpha")
	beta := filepath.Join(root, "beta")
	regWriteRegistry(t, root, regProjectJSON("alpha", alpha, "")+","+regProjectJSON("beta", beta, "Beta tracker"))
	code, stdout, stderr := runRegCLI(t, []string{
		"projects", "remove", "beta", "--reason", "архив",
	}, map[string]string{"TICKET_LANG": "en"})
	if code != 0 {
		t.Fatalf("projects remove = %d, want 0 (stderr=%q)", code, stderr)
	}
	if strings.TrimSpace(stdout) != "ticket: project beta removed" {
		t.Errorf("stdout = %q, want the removal line", stdout)
	}
	doc := regLoadDoc(t, root)
	if len(doc.Projects) != 1 || doc.Projects[0].Name != "alpha" {
		t.Fatalf("projects = %+v, want only alpha", doc.Projects)
	}
	h := doc.History[0]
	if h.Action != "remove" || h.Project != "beta" || h.Reason != "архив" {
		t.Errorf("audit = %+v, want action=remove project=beta", h)
	}
	if len(h.Changes) != 3 {
		t.Fatalf("changes = %d, want the 3-field snapshot", len(h.Changes))
	}
	if h.Changes[2].Field != "description" || h.Changes[2].From != "Beta tracker" || h.Changes[2].To != "" {
		t.Errorf("changes[2] = %+v, want description Beta tracker -> \"\"", h.Changes[2])
	}
}

// TestProjectsSubcommandHelp covers the C3 help rule: -h/--help as the first
// token after the subcommand prints usage and exits 0 without touching the
// registry.
func TestProjectsSubcommandHelp(t *testing.T) {
	for _, args := range [][]string{{"projects", "-h"}, {"projects", "add", "-h"}, {"projects", "edit", "--help"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			root := regSandbox(t)
			code, stdout, _ := runRegCLI(t, args, map[string]string{})
			if code != 0 {
				t.Fatalf("%v = %d, want 0", args, code)
			}
			if !strings.Contains(stdout, "ticket projects") {
				t.Errorf("stdout = %q, want the usage document", stdout)
			}
			if raw := regRawRegistry(t, root); raw != "" {
				t.Errorf("registry was created by a help invocation: %q", raw)
			}
		})
	}
}
