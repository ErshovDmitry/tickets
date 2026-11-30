// resolve_store.go implements the detailed four-tier resolver (plan §3):
// --tickets-dir, TICKETS_DIR, upward scan, registry. Resolve stays a
// wrapper returning only the directory; every pre-registry error text,
// label and tier order is byte-exact unchanged.
package paths

import (
	"fmt"
	"path/filepath"
)

// srcRegistry is the Tier label of the registry resolve tier (plan §3).
const srcRegistry = "registry"

// Resolved is the detailed resolve result: the tickets directory, the
// attributed project name and the tier that selected the directory.
type Resolved struct {
	Dir     string
	Project string
	Tier    string
	// Warning carries a non-fatal registry diagnostic as technical error
	// text (NOT localized user text): a broken-registry degrade or an
	// attribution fallback. The CLI localizes and prints it to stderr.
	Warning string
}

// StaleProjectError wraps the resolveExplicit failure of a matched but
// stale registry entry (plan §3): Error delegates unchanged, keeping the
// paths-layer text byte-exact; Name/Path let the CLI layer add the
// localized moved/deleted diagnostic on top.
type StaleProjectError struct {
	Name string
	Path string
	Err  error
}

func (e *StaleProjectError) Error() string { return e.Err.Error() }
func (e *StaleProjectError) Unwrap() error { return e.Err }

// ResolveStore resolves the tickets directory through the tiers
// --tickets-dir > TICKETS_DIR > scan > registry (plan §3). The registry
// tier runs only after the scan found nothing; general is excluded from
// registry matches and is never a fallback.
func ResolveStore(env map[string]string, cwd, flagDir string) (Resolved, error) {
	t := sourceTier(env, flagDir)
	// A tier with a nonempty value is an explicit tier (flag or env); the
	// label is only diagnostics text and never decides the branch.
	if t.value != "" {
		dir, err := resolveExplicit(t.value, t.label)
		if err != nil {
			return Resolved{}, err
		}
		return attribute(dir, t.label), nil
	}
	if d, ok := scanUpward(cwd); ok {
		return attribute(d, srcScan), nil
	}
	return resolveRegistryTier(env, cwd, flagDir)
}

// resolveRegistryTier is tier 4 (registry). A broken registry degrades to
// the byte-exact notResolved error plus a warning marker; a matched stale
// path fails loud through resolveExplicit(path, "registry") unchanged; no
// match yields the plain notResolved error without registry hints.
func resolveRegistryTier(env map[string]string, cwd, flagDir string) (Resolved, error) {
	reg, err := LoadRegistry()
	if err != nil {
		return Resolved{Warning: err.Error()}, notResolved(env, cwd, flagDir)
	}
	entry, err := matchRegistry(reg, cwd)
	if err != nil {
		return Resolved{}, err
	}
	if entry == nil {
		return Resolved{}, notResolved(env, cwd, flagDir)
	}
	dir, err := resolveExplicit(entry.Path, srcRegistry)
	if err != nil {
		return Resolved{}, &StaleProjectError{Name: entry.Name, Path: entry.Path, Err: err}
	}
	return Resolved{Dir: dir, Project: entry.Name, Tier: srcRegistry}, nil
}

// matchRegistry walks the ancestors of cwd from cwd to the filesystem root
// and returns the entry matching the nearest level: sameDir(ancestor,
// entry.Path) (cwd inside the store itself) or sameDir(ancestor,
// filepath.Dir(entry.Path)) (cwd inside the project root). Two different
// entries matching the same level are an ambiguous-registry error; the
// walk never continues to farther ancestors after a match.
func matchRegistry(reg *Registry, cwd string) (*Project, error) {
	for dir := cwd; ; {
		var found *Project
		for i := range reg.Projects {
			p := &reg.Projects[i]
			if !sameDir(dir, p.Path) && !sameDir(dir, filepath.Dir(p.Path)) {
				continue
			}
			if found != nil {
				return nil, fmt.Errorf("%w: %q and %q both match %s", ErrRegistryAmbiguous, found.Name, p.Name, dir)
			}
			found = p
		}
		if found != nil {
			return found, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, nil
		}
		dir = parent
	}
}

// attribute builds the Resolved for an already chosen explicit/scan store.
// A registry load error never replaces an explicit/scan store: attribution
// falls back to the legacy name and the error is reported in Warning with
// the exit code unchanged (plan §2).
func attribute(dir, tier string) Resolved {
	res := Resolved{Dir: dir, Tier: tier}
	reg, err := LoadRegistry()
	if err != nil {
		res.Project = legacyProjectName(dir)
		res.Warning = err.Error()
		return res
	}
	res.Project = attributeName(dir, reg)
	return res
}

// attributeName picks the project name for dir, uniformly for all tiers:
// the built-in general store first, then registry entries, then the legacy
// fallback. String-prefix comparison is forbidden; sameDir is the only
// mechanism. An absent registry never changes the legacy name.
func attributeName(dir string, reg *Registry) string {
	if general, err := GeneralStoreDir(); err == nil && sameDir(dir, general) {
		return GeneralProjectName
	}
	for i := range reg.Projects {
		if sameDir(dir, reg.Projects[i].Path) {
			return reg.Projects[i].Name
		}
	}
	return legacyProjectName(dir)
}

// legacyProjectName is the pre-registry attribution: the basename of the
// store's parent directory.
func legacyProjectName(dir string) string {
	return filepath.Base(filepath.Dir(dir))
}
