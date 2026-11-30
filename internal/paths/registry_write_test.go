package paths

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// readRegistryBytes returns the raw registry file content.
func readRegistryBytes(t *testing.T, configDir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(configDir, registryConfigDir, registryFileName))
	if err != nil {
		t.Fatalf("read registry: %v", err)
	}
	return string(data)
}

// registryTempFiles lists leftover temp files in the registry directory.
func registryTempFiles(t *testing.T, configDir string) []string {
	t.Helper()
	dir := filepath.Join(configDir, registryConfigDir)
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read dir: %v", err)
	}
	var leftovers []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			leftovers = append(leftovers, e.Name())
		}
	}
	return leftovers
}

// addProject appends one project and its audit record to the registry.
func addProject(registry *Registry, project Project, reason string) {
	registry.Projects = append(registry.Projects, project)
	registry.History = append(registry.History, NewAdd(project, reason))
}

// TestSaveRegistryCreatesV2 pins the whole write contract (plan C2): a
// missing registry is created, always as schema v2 with the audit record,
// and the result is readable by LoadRegistry (round-trip, AC2.8).
func TestSaveRegistryCreatesV2(t *testing.T) {
	configDir := withConfigDir(t)
	path, err := RegistryPath()
	if err != nil {
		t.Fatalf("RegistryPath: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("registry exists before the write: %v", err)
	}
	alpha := Project{Name: "alpha", Path: t.TempDir(), Description: "первый"}
	saved, err := SaveRegistry(func(registry *Registry) error {
		addProject(registry, alpha, "начало")
		return nil
	})
	if err != nil {
		t.Fatalf("SaveRegistry: %v", err)
	}
	if len(saved.Projects) != 1 || len(saved.History) != 1 {
		t.Fatalf("saved = %+v, want 1 project and 1 history entry", saved)
	}
	if got := readRegistryBytes(t, configDir); !strings.HasPrefix(got, "{\n  \"version\": 2,") {
		t.Errorf("document = %q, want the v2 header first", got)
	}
	reloaded, err := LoadRegistry()
	if err != nil {
		t.Fatalf("LoadRegistry after write: %v", err)
	}
	if len(reloaded.Projects) != 1 || reloaded.Projects[0].Name != "alpha" {
		t.Errorf("reloaded projects = %+v, want alpha", reloaded.Projects)
	}
	if len(reloaded.History) != 1 || reloaded.History[0].Action != ActionAdd {
		t.Errorf("reloaded history = %+v, want one add", reloaded.History)
	}
	if leftovers := registryTempFiles(t, configDir); len(leftovers) != 0 {
		t.Errorf("temp files left behind: %v", leftovers)
	}
}

// TestSaveRegistryV1BecomesV2 pins the migration on write (plan C2/Q5): a v1
// file is rewritten as v2, the loaded entries keep empty timestamps (no
// backfill) and the read did not rewrite the file on its own.
func TestSaveRegistryV1BecomesV2(t *testing.T) {
	configDir := withConfigDir(t)
	root := t.TempDir()
	writeRegistryFile(t, configDir, registryJSON(t, []map[string]string{entry("alpha", filepath.Join(root, "a"))}))
	before := readRegistryBytes(t, configDir)
	if _, err := LoadRegistry(); err != nil {
		t.Fatalf("LoadRegistry: %v", err)
	}
	if after := readRegistryBytes(t, configDir); after != before {
		t.Errorf("a plain read rewrote the file: %q -> %q", before, after)
	}
	if _, err := SaveRegistry(func(registry *Registry) error {
		registry.Projects[0].UpdatedAt = "2026-12-01T09:15:04Z"
		registry.History = append(registry.History, NewRemove(registry.Projects[0], "переезд"))
		return nil
	}); err != nil {
		t.Fatalf("SaveRegistry: %v", err)
	}
	reloaded, err := LoadRegistry()
	if err != nil {
		t.Fatalf("LoadRegistry after write: %v", err)
	}
	if got := reloaded.Projects[0]; got.CreatedAt != "" || got.UpdatedAt != "2026-12-01T09:15:04Z" {
		t.Errorf("timestamps after v1->v2 = %q/%q, want empty created_at (no backfill)", got.CreatedAt, got.UpdatedAt)
	}
	if !strings.Contains(readRegistryBytes(t, configDir), `"version": 2`) {
		t.Errorf("document = %q, want version 2", readRegistryBytes(t, configDir))
	}
}

// TestSaveRegistryBrokenRegistryUntouched pins AC2.7/AC5: a broken registry
// aborts before anything is written and stays byte-identical.
func TestSaveRegistryBrokenRegistryUntouched(t *testing.T) {
	configDir := withConfigDir(t)
	const broken = `{"version":2,"projects":`
	writeRegistryFile(t, configDir, broken)
	_, err := SaveRegistry(func(registry *Registry) error {
		t.Error("mutate ran on a broken registry")
		return nil
	})
	if err == nil {
		t.Fatal("SaveRegistry = nil error, want a read failure")
	}
	if !errors.Is(err, ErrRegistryInvalid) {
		t.Errorf("err = %v, want ErrRegistryInvalid", err)
	}
	if got := readRegistryBytes(t, configDir); got != broken {
		t.Errorf("broken registry was modified: %q", got)
	}
	if leftovers := registryTempFiles(t, configDir); len(leftovers) != 0 {
		t.Errorf("temp files left behind: %v", leftovers)
	}
}

// TestSaveRegistryAborts pins the two pre-write aborts: a mutate error and a
// validation failure both leave the existing bytes untouched.
func TestSaveRegistryAborts(t *testing.T) {
	configDir := withConfigDir(t)
	writeRegistryFile(t, configDir, registryJSON(t, []map[string]string{}))
	before := readRegistryBytes(t, configDir)
	wantErr := errors.New("muтатор отказался")
	if _, err := SaveRegistry(func(*Registry) error { return wantErr }); !errors.Is(err, wantErr) {
		t.Errorf("err = %v, want the mutate error", err)
	}
	_, err := SaveRegistry(func(registry *Registry) error {
		registry.Projects = append(registry.Projects, Project{Name: "rel", Path: "relative/path"})
		return nil
	})
	if !errors.Is(err, ErrRegistryPathRelative) {
		t.Errorf("err = %v, want ErrRegistryPathRelative", err)
	}
	if got := readRegistryBytes(t, configDir); got != before {
		t.Errorf("registry changed on an aborted cycle: %q", got)
	}
}

// TestSaveRegistryRenameFailure pins the temp-file cleanup (AC2.6): a failed
// rename reports a write error, leaves the previous bytes intact and removes
// the temp file.
func TestSaveRegistryRenameFailure(t *testing.T) {
	configDir := withConfigDir(t)
	writeRegistryFile(t, configDir, registryJSON(t, []map[string]string{}))
	before := readRegistryBytes(t, configDir)
	prev := renameFile
	renameFile = func(string, string) error { return errors.New("rename denied") }
	t.Cleanup(func() { renameFile = prev })
	_, err := SaveRegistry(func(registry *Registry) error {
		addProject(registry, Project{Name: "alpha", Path: t.TempDir()}, "начало")
		return nil
	})
	if !errors.Is(err, ErrRegistryWrite) {
		t.Fatalf("err = %v, want ErrRegistryWrite", err)
	}
	if got := readRegistryBytes(t, configDir); got != before {
		t.Errorf("registry changed on a failed rename: %q", got)
	}
	if leftovers := registryTempFiles(t, configDir); len(leftovers) != 0 {
		t.Errorf("temp files left behind: %v", leftovers)
	}
}

// TestSaveRegistryLockLifecycle pins the lock contract (plan C2/Q7, AC9):
// the lock file lives next to the registry, survives the release and a
// second cycle can lock it again.
func TestSaveRegistryLockLifecycle(t *testing.T) {
	configDir := withConfigDir(t)
	lockPath := filepath.Join(configDir, registryConfigDir, registryLockFileName)
	for round := range 2 {
		if _, err := SaveRegistry(func(registry *Registry) error {
			addProject(registry, Project{Name: fmt.Sprintf("p%d", round), Path: t.TempDir()}, "шаг")
			return nil
		}); err != nil {
			t.Fatalf("SaveRegistry round %d: %v", round, err)
		}
		if _, err := os.Stat(lockPath); err != nil {
			t.Fatalf("round %d: lock file %s: %v", round, lockPath, err)
		}
	}
	registry, err := LoadRegistry()
	if err != nil {
		t.Fatalf("LoadRegistry: %v", err)
	}
	if len(registry.History) != 2 {
		t.Errorf("history = %d, want 2 (both cycles applied)", len(registry.History))
	}
}

// TestSaveRegistryNormalizesName pins the trim that runs before validation:
// a name carrying surrounding whitespace is stored trimmed, so the next
// read/modify cycle sees the same name instead of a phantom duplicate.
func TestSaveRegistryNormalizesName(t *testing.T) {
	withConfigDir(t)
	saved, err := SaveRegistry(func(registry *Registry) error {
		addProject(registry, Project{Name: " alpha ", Path: t.TempDir()}, "начало")
		return nil
	})
	if err != nil {
		t.Fatalf("SaveRegistry: %v", err)
	}
	if got := saved.Projects[0].Name; got != "alpha" {
		t.Errorf("saved name = %q, want %q", got, "alpha")
	}
	reloaded, err := LoadRegistry()
	if err != nil {
		t.Fatalf("LoadRegistry after write: %v", err)
	}
	if got := reloaded.Projects[0].Name; got != "alpha" {
		t.Errorf("reloaded name = %q, want %q", got, "alpha")
	}
	_, err = SaveRegistry(func(registry *Registry) error {
		addProject(registry, Project{Name: "alpha ", Path: t.TempDir()}, "ещё раз")
		return nil
	})
	if !errors.Is(err, ErrRegistryDuplicateName) {
		t.Errorf("second write = %v, want ErrRegistryDuplicateName", err)
	}
}

// read-modify-write cycles lose no update — every concurrent writer's entry
// and audit record survives.
func TestSaveRegistryConcurrentWriters(t *testing.T) {
	withConfigDir(t)
	root := t.TempDir()
	const writers = 10
	var wg sync.WaitGroup
	failures := make(chan error, writers)
	for i := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			project := Project{Name: fmt.Sprintf("p%02d", i), Path: filepath.Join(root, fmt.Sprintf("d%02d", i))}
			_, err := SaveRegistry(func(registry *Registry) error {
				addProject(registry, project, "параллельно")
				return nil
			})
			if err != nil {
				failures <- fmt.Errorf("writer %d: %w", i, err)
			}
		}()
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Fatalf("concurrent write: %v", err)
	}
	registry, err := LoadRegistry()
	if err != nil {
		t.Fatalf("LoadRegistry: %v", err)
	}
	if len(registry.Projects) != writers {
		t.Errorf("projects = %d, want %d (lost update)", len(registry.Projects), writers)
	}
	if len(registry.History) != writers {
		t.Errorf("history = %d, want %d (lost audit record)", len(registry.History), writers)
	}
}
