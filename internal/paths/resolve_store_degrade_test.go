package paths

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestResolveStoreBrokenRegistryDegrade pins the broken-registry degrade in
// the registry tier (plan §3): a localized-warning marker in Warning plus
// the byte-exact legacy notResolved error — never a new error text.
func TestResolveStoreBrokenRegistryDegrade(t *testing.T) {
	configDir := withConfigDir(t)
	writeRegistryFile(t, configDir, `{"version":1,"projects":`)
	cwd := t.TempDir()

	r, err := ResolveStore(map[string]string{}, cwd, "")
	if err == nil || err.Error() != notResolvedWant(map[string]string{}, cwd, "") {
		t.Fatalf("err = %v, want byte-exact %q", err, notResolvedWant(map[string]string{}, cwd, ""))
	}
	if r.Dir != "" {
		t.Errorf("Dir = %q, want empty on degrade", r.Dir)
	}
	if !strings.Contains(r.Warning, ErrRegistryInvalid.Error()) {
		t.Errorf("Warning = %q, want the %q marker", r.Warning, ErrRegistryInvalid)
	}
}

// TestResolveStoreConfigDirUnavailableDegrade covers the os.UserConfigDir
// failure seam (plan §2): the registry tier degrades exactly like a broken
// registry — byte-exact notResolved plus the ErrRegistryUnavailable marker.
func TestResolveStoreConfigDirUnavailableDegrade(t *testing.T) {
	breakConfigDir(t)
	cwd := t.TempDir()

	r, err := ResolveStore(map[string]string{}, cwd, "")
	if err == nil || err.Error() != notResolvedWant(map[string]string{}, cwd, "") {
		t.Fatalf("err = %v, want byte-exact %q", err, notResolvedWant(map[string]string{}, cwd, ""))
	}
	if !strings.Contains(r.Warning, ErrRegistryUnavailable.Error()) {
		t.Errorf("Warning = %q, want the %q marker", r.Warning, ErrRegistryUnavailable)
	}
}

// TestAttributeExplicitKeepsStoreOnRegistryError pins plan §2: a registry
// load error never replaces an already chosen explicit store — attribution
// falls back to the legacy basename and the error is a Warning marker.
func TestAttributeExplicitKeepsStoreOnRegistryError(t *testing.T) {
	breakConfigDir(t)
	store := mkdirTemp(t, filepath.Join(t.TempDir(), "legacyproj", dirName))

	r := mustResolved(t, map[string]string{}, t.TempDir(), store)
	if r.Dir != mustEvalSymlinks(t, store) || r.Tier != srcFlag {
		t.Errorf("got %+v, want the explicit store kept with Tier=%q", r, srcFlag)
	}
	if r.Project != "legacyproj" {
		t.Errorf("Project = %q, want legacy basename %q", r.Project, "legacyproj")
	}
	if !strings.Contains(r.Warning, ErrRegistryUnavailable.Error()) {
		t.Errorf("Warning = %q, want the %q marker", r.Warning, ErrRegistryUnavailable)
	}
}

// TestResolveStoreAttribution pins Project = general / registry name /
// legacy basename uniformly across ALL tiers (plan §2/§3).
func TestResolveStoreAttribution(t *testing.T) {
	configDir := withConfigDir(t)
	root := t.TempDir()
	general := mkdirTemp(t, filepath.Join(configDir, registryConfigDir, generalStoreDirName))
	regStore := mkdirTemp(t, filepath.Join(root, "proj", "store"))
	scanRegStore := mkdirTemp(t, filepath.Join(root, "scanproj", dirName))
	legacyStore := mkdirTemp(t, filepath.Join(root, "legacyproj", dirName))
	writeRegistryFile(t, configDir, registryJSON(t, []map[string]string{
		entry("alpha", regStore),
		entry("scanname", scanRegStore),
	}))

	tests := []struct {
		name        string
		env         map[string]string
		cwd         string
		flagDir     string
		wantProject string
		wantTier    string
	}{
		{"flag general", map[string]string{}, t.TempDir(), general, GeneralProjectName, srcFlag},
		{"flag registered", map[string]string{}, t.TempDir(), regStore, "alpha", srcFlag},
		{"flag unregistered", map[string]string{}, t.TempDir(), legacyStore, "legacyproj", srcFlag},
		{"env registered", map[string]string{envTicketsDir: regStore}, t.TempDir(), "", "alpha", srcEnv},
		{"env general", map[string]string{envTicketsDir: general}, t.TempDir(), "", GeneralProjectName, srcEnv},
		{"scan registered", map[string]string{}, mkdirTemp(t, filepath.Join(root, "scanproj", "sub")), "", "scanname", srcScan},
		{"scan general", map[string]string{}, filepath.Join(configDir, registryConfigDir), "", GeneralProjectName, srcScan},
		{"scan unregistered", map[string]string{}, mkdirTemp(t, filepath.Join(root, "legacyproj", "sub")), "", "legacyproj", srcScan},
		{"registry tier", map[string]string{}, mkdirTemp(t, filepath.Join(root, "proj", "sub")), "", "alpha", srcRegistry},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := mustResolved(t, tt.env, tt.cwd, tt.flagDir)
			if r.Project != tt.wantProject {
				t.Errorf("Project = %q, want %q", r.Project, tt.wantProject)
			}
			if r.Tier != tt.wantTier {
				t.Errorf("Tier = %q, want %q", r.Tier, tt.wantTier)
			}
			if r.Warning != "" {
				t.Errorf("Warning = %q, want empty", r.Warning)
			}
		})
	}
}

// TestResolveStoreAbsentRegistryKeepsLegacyName pins plan §2: an absent
// registry file never changes the legacy basename attribution.
func TestResolveStoreAbsentRegistryKeepsLegacyName(t *testing.T) {
	withConfigDir(t) // no registry file written
	store := mkdirTemp(t, filepath.Join(t.TempDir(), "someproj", dirName))

	r := mustResolved(t, map[string]string{}, t.TempDir(), store)
	if r.Project != "someproj" {
		t.Errorf("Project = %q, want legacy basename %q", r.Project, "someproj")
	}
	if r.Warning != "" {
		t.Errorf("Warning = %q, want empty for an absent registry", r.Warning)
	}
}

// TestResolveStoreTempRootGuard pins the T-0127 temp-root boundary through
// ResolveStore: the scan still refuses <temp-root>/tickets (the registry
// tier then runs and finds nothing), while a registry entry inside the temp
// root resolves normally.
func TestResolveStoreTempRootGuard(t *testing.T) {
	configDir := withConfigDir(t)
	root := t.TempDir() // controlled temp root, never the host one
	mkdirTemp(t, filepath.Join(root, dirName))
	foreign := mkdirTemp(t, filepath.Join(root, "foreign", "nested"))
	projStore := mkdirTemp(t, filepath.Join(root, "proj", "store"))
	projCwd := mkdirTemp(t, filepath.Join(root, "proj", "sub"))

	// t.Setenv is process-wide, so this test must never be made parallel.
	t.Setenv("TMPDIR", root)
	t.Setenv("TMP", root)
	t.Setenv("TEMP", root)
	if !tempRootBoundaryOK(root) {
		t.Fatalf("os.TempDir() = %q, want controlled root %q", os.TempDir(), root)
	}
	writeRegistryFile(t, configDir, registryJSON(t, []map[string]string{entry("proj", projStore)}))

	r, err := ResolveStore(map[string]string{}, foreign, "")
	if err == nil || err.Error() != notResolvedWant(map[string]string{}, foreign, "") {
		t.Fatalf("foreign cwd: err = %v, want byte-exact legacy notResolved (temp-root guard)", err)
	}
	if r.Dir != "" {
		t.Errorf("foreign cwd: Dir = %q, want empty — the scan must not pick <temp-root>/tickets", r.Dir)
	}

	got := mustResolved(t, map[string]string{}, projCwd, "")
	if got.Dir != mustEvalSymlinks(t, projStore) || got.Project != "proj" || got.Tier != srcRegistry {
		t.Errorf("project inside temp root: got %+v, want the registry entry to resolve", got)
	}
}

// TestResolveStoreRegistryAmbiguityStopsWalk pins that the ambiguity error
// is returned immediately: a valid match at a farther ancestor is never
// reached once one level matched two entries.
func TestResolveStoreRegistryAmbiguityStopsWalk(t *testing.T) {
	configDir := withConfigDir(t)
	outer := t.TempDir()
	mkdirTemp(t, filepath.Join(outer, "store"))
	inner := mkdirTemp(t, filepath.Join(outer, "inner"))
	mkdirTemp(t, filepath.Join(inner, "s1"))
	mkdirTemp(t, filepath.Join(inner, "s2"))
	cwd := mkdirTemp(t, filepath.Join(inner, "sub"))
	writeRegistryFile(t, configDir, registryJSON(t, []map[string]string{
		entry("outer", filepath.Join(outer, "store")),
		entry("one", filepath.Join(inner, "s1")),
		entry("two", filepath.Join(inner, "s2")),
	}))
	_, err := ResolveStore(map[string]string{}, cwd, "")
	if !errors.Is(err, ErrRegistryAmbiguous) {
		t.Fatalf("err = %v, want errors.Is ErrRegistryAmbiguous (no walk to the outer match)", err)
	}
}
