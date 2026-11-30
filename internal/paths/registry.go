// registry.go implements the strict project registry (plan §2): the
// on-disk schema at os.UserConfigDir()/ticket/ticket.json, its validation
// and the built-in general store location. An absent registry file is an
// empty registry, never an error; schema violations are config errors.
package paths

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

var (
	// ErrRegistryUnavailable marks an os.UserConfigDir failure: the registry
	// location cannot be determined at all (no %AppData%/$HOME). Resolve
	// treats it exactly like a broken registry (degrade rules, plan §2/§3).
	ErrRegistryUnavailable = errors.New("paths: registry unavailable")

	// ErrRegistryInvalid marks a registry file that cannot be read or
	// violates the strict schema (plan §2).
	ErrRegistryInvalid = errors.New("paths: registry invalid")

	// ErrRegistryAmbiguous marks two different registry entries matching the
	// same ancestor level during the registry resolve tier (plan §3).
	ErrRegistryAmbiguous = errors.New("paths: ambiguous registry")
)

const (
	registryConfigDir = "ticket"
	registryFileName  = "ticket.json"
	// registryVersionV1 is the pre-audit schema: name/path/description only.
	registryVersionV1 = 1
	// registryVersionV2 adds created_at/updated_at and the history trail.
	registryVersionV2   = 2
	generalStoreDirName = "tickets"
)

// registryVersions lists every schema version LoadRegistry accepts. Reads
// accept both so a registry written by an older binary stays readable (a
// v1 file has no timestamps: they render as "unknown", never backfilled);
// writes always produce registryWriteVersion (registry_write.go).
var registryVersions = [...]int{registryVersionV1, registryVersionV2}

// GeneralProjectName is the reserved attribution name of the built-in
// general store (plan §2); registry entries must not use it. It is the
// single owner constant — every other package references it here.
const GeneralProjectName = "general"

// userConfigDir is the os.UserConfigDir seam for tests.
var userConfigDir = os.UserConfigDir

// Project is one registry entry: a case-sensitive name and the full
// absolute path to the tickets directory (not the project root). The path
// is stored verbatim: no tilde/env expansion and no automatic Clean.
// CreatedAt/UpdatedAt are RFC3339 UTC audit timestamps; both are empty for
// an entry loaded from a v1 registry, which has no timestamps at all.
type Project struct {
	Name        string
	Path        string
	Description string
	CreatedAt   string
	UpdatedAt   string
}

// Registry is the loaded project registry. An absent registry file loads
// as an empty Registry, not an error. History is the append-only audit
// trail; a v1 registry loads with no history at all.
type Registry struct {
	Projects []Project
	History  []HistoryEntry
}

// RegistryPath returns the registry file location:
// os.UserConfigDir()/ticket/ticket.json. An os.UserConfigDir failure is
// reported as ErrRegistryUnavailable.
func RegistryPath() (string, error) {
	dir, err := userConfigDir()
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrRegistryUnavailable, err)
	}
	return filepath.Join(dir, registryConfigDir, registryFileName), nil
}

// GeneralStoreDir returns the built-in general store location:
// os.UserConfigDir()/ticket/tickets. An os.UserConfigDir failure is
// reported as ErrRegistryUnavailable.
func GeneralStoreDir() (string, error) {
	dir, err := userConfigDir()
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrRegistryUnavailable, err)
	}
	return filepath.Join(dir, registryConfigDir, generalStoreDirName), nil
}

// registryFile is the strict on-disk schema. Projects stays a RawMessage
// so that an absent key, an explicit null and a non-array can be told
// apart: all three are config errors, while [] is an empty registry.
type registryFile struct {
	Version  int             `json:"version"`
	Projects json.RawMessage `json:"projects"`
	History  json.RawMessage `json:"history"`
}

// projectJSON is the on-disk entry. The timestamps carry omitempty on
// purpose: an entry that came from a v1 registry has none and must not gain
// an invented one when the file is rewritten (plan C4/Q5).
type projectJSON struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	Description string `json:"description"`
	CreatedAt   string `json:"created_at,omitempty"`
	UpdatedAt   string `json:"updated_at,omitempty"`
}

// LoadRegistry reads and strictly validates the registry file. Absent file
// = empty registry; read/schema errors wrap ErrRegistryInvalid plus a typed
// *RegistryError carrying the granular kind (registry_errors.go); an
// os.UserConfigDir failure wraps ErrRegistryUnavailable.
func LoadRegistry() (*Registry, error) {
	path, err := RegistryPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path) // #nosec G304 -- the path comes from RegistryPath() = os.UserConfigDir()/ticket/ticket.json (a fixed filename in the user config dir, not user input); the CLI has no elevated privileges
	if errors.Is(err, fs.ErrNotExist) {
		return &Registry{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRegistryInvalid, &RegistryError{
			Kind: ErrRegistryRead, Path: path, Cause: err,
			reason: fmt.Sprintf("read %s: %v", path, err),
		})
	}
	var file registryFile
	if err := decodeStrict(data, &file); err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrRegistryInvalid, path, err)
	}
	if !isRegistryVersion(file.Version) {
		return nil, fmt.Errorf("%w: %s: %w", ErrRegistryInvalid, path, &RegistryError{
			Kind: ErrRegistryBadVersion, Version: file.Version,
			reason: fmt.Sprintf("unsupported version %d", file.Version),
		})
	}
	projects, err := decodeProjects(file.Projects)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrRegistryInvalid, path, err)
	}
	if err := ValidateProjects(projects); err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrRegistryInvalid, path, err)
	}
	history, err := decodeHistory(file.History)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrRegistryInvalid, path, err)
	}
	return &Registry{Projects: projects, History: history}, nil
}

// isRegistryVersion reports whether v is a schema version this binary can
// read (registryVersions).
func isRegistryVersion(v int) bool {
	for _, accepted := range registryVersions {
		if v == accepted {
			return true
		}
	}
	return false
}

// decodeStrict decodes exactly one JSON value: unknown object fields are
// rejected (Decoder.DisallowUnknownFields) and any trailing data after the
// first value is a config error. Trailing data is detected with a second
// Decode that must return io.EOF: Decoder.More alone misses a trailing
// ']' or '}' (stdlib stream.go: More only peeks inside an array/object).
func decodeStrict(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		if rest, ok := strings.CutPrefix(err.Error(), `json: unknown field "`); ok {
			return &RegistryError{Kind: ErrRegistryUnknownField, Field: strings.TrimSuffix(rest, `"`), reason: err.Error()}
		}
		return &RegistryError{reason: err.Error()}
	}
	var extra json.RawMessage
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return &RegistryError{Kind: ErrRegistryTrailingJSON, reason: "trailing data after JSON value"}
	}
	return nil
}

// decodeProjects strictly decodes the raw projects value: an absent key
// (nil RawMessage), an explicit null and any non-array are config errors;
// [] decodes to an empty registry. Names are TrimSpace-normalized here and
// the normalized value is used for validation, attribution and output.
func decodeProjects(raw json.RawMessage) ([]Project, error) {
	trimmed := bytes.TrimSpace(raw)
	switch {
	case len(trimmed) == 0:
		return nil, &RegistryError{Kind: ErrRegistryProjectsMissing, reason: `"projects" is required and must be an array`}
	case bytes.Equal(trimmed, []byte("null")):
		return nil, &RegistryError{Kind: ErrRegistryProjectsNull, reason: `"projects" is required and must be an array, got null`}
	case trimmed[0] != '[':
		return nil, &RegistryError{Kind: ErrRegistryProjectsNotArray, reason: `"projects" is required and must be an array, got non-array`}
	}
	var entries []projectJSON
	if err := decodeStrict(trimmed, &entries); err != nil {
		return nil, fmt.Errorf(`"projects": %w`, err)
	}
	projects := make([]Project, 0, len(entries))
	for _, e := range entries {
		projects = append(projects, Project{
			Name:        strings.TrimSpace(e.Name),
			Path:        e.Path,
			Description: e.Description,
			CreatedAt:   e.CreatedAt,
			UpdatedAt:   e.UpdatedAt,
		})
	}
	return projects, nil
}
