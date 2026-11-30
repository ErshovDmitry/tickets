package paths

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// notResolvedWant builds the byte-exact legacy notResolved error text
// (plan §3: the registry tier must never change it).
func notResolvedWant(env map[string]string, cwd, flagDir string) string {
	return fmt.Sprintf("%s (pass --tickets-dir/-C <path>, set TICKETS_DIR, or run from the project tree); tried: --tickets-dir=%s, $TICKETS_DIR=%s, cwd=%s",
		ErrNotResolved, flagDir, env[envTicketsDir], cwd)
}

// mustResolved runs ResolveStore and fails the test on error.
func mustResolved(t *testing.T, env map[string]string, cwd, flagDir string) Resolved {
	t.Helper()
	r, err := ResolveStore(env, cwd, flagDir)
	if err != nil {
		t.Fatalf("ResolveStore(env=%v, cwd=%q, flag=%q): %v", env, cwd, flagDir, err)
	}
	return r
}

// TestResolveStoreTierPriority pins the tier order flag → env → scan →
// registry (plan §3): each upper tier wins over every lower one.
func TestResolveStoreTierPriority(t *testing.T) {
	configDir := withConfigDir(t)
	root := t.TempDir()
	projRoot := mkdirTemp(t, filepath.Join(root, "proj"))
	regStore := mkdirTemp(t, filepath.Join(projRoot, "store"))
	scanStore := mkdirTemp(t, filepath.Join(projRoot, dirName))
	envStore := mkdirTemp(t, filepath.Join(root, "envstore"))
	flagStore := mkdirTemp(t, filepath.Join(root, "flagstore"))
	cwd := mkdirTemp(t, filepath.Join(projRoot, "sub"))
	// A second project without a scan-visible "tickets" dir exercises the
	// registry tier itself.
	proj2 := mkdirTemp(t, filepath.Join(root, "proj2"))
	regStore2 := mkdirTemp(t, filepath.Join(proj2, "store"))
	cwd2 := mkdirTemp(t, filepath.Join(proj2, "sub"))
	writeRegistryFile(t, configDir, registryJSON(t, []map[string]string{
		entry("alpha", regStore),
		entry("beta", regStore2),
	}))

	tests := []struct {
		name     string
		env      map[string]string
		cwd      string
		flagDir  string
		wantDir  string
		wantTier string
	}{
		{"flag beats env, scan and registry", map[string]string{envTicketsDir: envStore}, cwd, flagStore, mustEvalSymlinks(t, flagStore), srcFlag},
		{"env beats scan and registry", map[string]string{envTicketsDir: envStore}, cwd, "", mustEvalSymlinks(t, envStore), srcEnv},
		{"scan beats registry", map[string]string{}, cwd, "", mustEvalSymlinks(t, scanStore), srcScan},
		{"registry when nothing else", map[string]string{}, cwd2, "", mustEvalSymlinks(t, regStore2), srcRegistry},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := mustResolved(t, tt.env, tt.cwd, tt.flagDir)
			if r.Dir != tt.wantDir {
				t.Errorf("Dir = %q, want %q", r.Dir, tt.wantDir)
			}
			if r.Tier != tt.wantTier {
				t.Errorf("Tier = %q, want %q", r.Tier, tt.wantTier)
			}
		})
	}
}

// TestResolveStoreRegistryMatch covers the registry tier match shapes
// (plan §3): cwd at the project root, a nested cwd and cwd inside the
// store itself all select the entry.
func TestResolveStoreRegistryMatch(t *testing.T) {
	configDir := withConfigDir(t)
	projRoot := t.TempDir()
	store := mkdirTemp(t, filepath.Join(projRoot, "store"))
	nested := mkdirTemp(t, filepath.Join(projRoot, "deep", "nested"))
	writeRegistryFile(t, configDir, registryJSON(t, []map[string]string{entry("alpha", store)}))
	want := mustEvalSymlinks(t, store)

	for _, cwd := range []string{projRoot, nested, store} {
		r := mustResolved(t, map[string]string{}, cwd, "")
		if r.Dir != want || r.Tier != srcRegistry || r.Project != "alpha" {
			t.Errorf("cwd=%q: got %+v, want Dir=%q Tier=%q Project=alpha", cwd, r, want, srcRegistry)
		}
	}
}

// TestResolveStoreNearestAncestor pins the walk order (plan §3): the
// nearest matching ancestor wins and the walk never continues to farther
// ancestors after a match.
func TestResolveStoreNearestAncestor(t *testing.T) {
	configDir := withConfigDir(t)
	outer := t.TempDir()
	outerStore := mkdirTemp(t, filepath.Join(outer, "store"))
	inner := mkdirTemp(t, filepath.Join(outer, "inner"))
	innerStore := mkdirTemp(t, filepath.Join(inner, "store"))
	cwd := mkdirTemp(t, filepath.Join(inner, "sub"))
	writeRegistryFile(t, configDir, registryJSON(t, []map[string]string{
		entry("outer", outerStore),
		entry("inner", innerStore),
	}))
	r := mustResolved(t, map[string]string{}, cwd, "")
	if r.Project != "inner" || r.Dir != mustEvalSymlinks(t, innerStore) {
		t.Errorf("got %+v, want the nearest ancestor entry inner", r)
	}
}

// TestResolveStoreAmbiguous covers two different entries matching the same
// ancestor level: an ambiguous-registry error, never a silent pick.
func TestResolveStoreAmbiguous(t *testing.T) {
	configDir := withConfigDir(t)
	proj := t.TempDir()
	mkdirTemp(t, filepath.Join(proj, "store1"))
	mkdirTemp(t, filepath.Join(proj, "store2"))
	cwd := mkdirTemp(t, filepath.Join(proj, "sub"))
	writeRegistryFile(t, configDir, registryJSON(t, []map[string]string{
		entry("one", filepath.Join(proj, "store1")),
		entry("two", filepath.Join(proj, "store2")),
	}))
	r, err := ResolveStore(map[string]string{}, cwd, "")
	if !errors.Is(err, ErrRegistryAmbiguous) {
		t.Fatalf("err = %v, want errors.Is ErrRegistryAmbiguous", err)
	}
	if r != (Resolved{}) {
		t.Errorf("ResolveStore = %+v, want zero Resolved on ambiguity", r)
	}
}

// TestResolveStoreStaleFailLoud pins plan §3: a chosen stale registry path
// fails loud through resolveExplicit(path, "registry") byte-exact and the
// walk never skips to another matching entry.
func TestResolveStoreStaleFailLoud(t *testing.T) {
	configDir := withConfigDir(t)
	outer := t.TempDir()
	mkdirTemp(t, filepath.Join(outer, "store")) // valid farther entry: must NOT be picked
	inner := mkdirTemp(t, filepath.Join(outer, "inner"))
	stale := filepath.Join(inner, "gone") // never created
	cwd := mkdirTemp(t, filepath.Join(inner, "sub"))
	writeRegistryFile(t, configDir, registryJSON(t, []map[string]string{
		entry("outer", filepath.Join(outer, "store")),
		entry("inner", stale),
	}))
	r, err := ResolveStore(map[string]string{}, cwd, "")
	if !errors.Is(err, ErrInvalidDir) {
		t.Fatalf("err = %v, want errors.Is ErrInvalidDir", err)
	}
	want := fmt.Sprintf("%s (%s): path does not exist: %s", ErrInvalidDir, srcRegistry, stale)
	if err.Error() != want {
		t.Errorf("err = %q, want byte-exact %q", err, want)
	}
	if r != (Resolved{}) {
		t.Errorf("ResolveStore = %+v, want zero Resolved on stale path", r)
	}
}

// TestResolveStoreNoMatchKeepsLegacyError pins the byte-exact legacy
// notResolved text when nothing matches — an existing general store and an
// absent (or empty) registry must not change it (plan §3 п.5).
func TestResolveStoreNoMatchKeepsLegacyError(t *testing.T) {
	configDir := withConfigDir(t)
	mkdirTemp(t, filepath.Join(configDir, registryConfigDir, generalStoreDirName))
	cwd := t.TempDir()

	r, err := ResolveStore(map[string]string{}, cwd, "")
	if err == nil || err.Error() != notResolvedWant(map[string]string{}, cwd, "") {
		t.Fatalf("absent registry: err = %v, want byte-exact %q", err, notResolvedWant(map[string]string{}, cwd, ""))
	}
	if r.Warning != "" || r.Dir != "" {
		t.Errorf("absent registry: got %+v, want no warning and no dir", r)
	}

	writeRegistryFile(t, configDir, registryJSON(t, []map[string]string{}))
	r, err = ResolveStore(map[string]string{}, cwd, "")
	if err == nil || err.Error() != notResolvedWant(map[string]string{}, cwd, "") {
		t.Fatalf("empty registry: err = %v, want byte-exact legacy notResolved", err)
	}
	if r.Warning != "" {
		t.Errorf("empty registry: Warning = %q, want empty", r.Warning)
	}
}

// TestResolveStoreSymlinkSameDir covers the sameDir linkage (plan §6): a
// registry path spelled through a directory symlink matches a cwd spelled
// through the real path (and vice versa for attribution). Skipped where
// directory symlinks cannot be created.
func TestResolveStoreSymlinkSameDir(t *testing.T) {
	configDir := withConfigDir(t)
	root := t.TempDir()
	real := mkdirTemp(t, filepath.Join(root, "real"))
	store := mkdirTemp(t, filepath.Join(real, "store"))
	link := filepath.Join(root, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlink unavailable on this host: %v", err)
	}
	writeRegistryFile(t, configDir, registryJSON(t, []map[string]string{
		entry("alpha", filepath.Join(link, "store")),
	}))
	want := mustEvalSymlinks(t, store)

	// Registry tier: cwd is the real spelling, the entry the link spelling.
	r := mustResolved(t, map[string]string{}, real, "")
	if r.Dir != want || r.Project != "alpha" || r.Tier != srcRegistry {
		t.Errorf("registry tier via symlink: got %+v, want Dir=%q Project=alpha Tier=%q", r, want, srcRegistry)
	}

	// Explicit tier: the flag uses the link spelling; attribution still
	// finds the registry entry through sameDir on the resolved dir.
	r = mustResolved(t, map[string]string{}, t.TempDir(), filepath.Join(link, "store"))
	if r.Dir != want || r.Project != "alpha" || r.Tier != srcFlag {
		t.Errorf("flag tier via symlink: got %+v, want Dir=%q Project=alpha Tier=%q", r, want, srcFlag)
	}
}
