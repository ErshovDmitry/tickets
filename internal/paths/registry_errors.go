package paths

// Granular registry error kinds (T-0249): LoadRegistry wraps every read or
// schema failure in a *RegistryError carrying one of these sentinels, so
// callers can errors.As the typed error and render a specific localized
// message instead of the internal wrap text. The sentinels are
// classification only — they never appear in user-facing output.

import "errors"

var (
	// ErrRegistryBadVersion marks an unsupported registry version.
	ErrRegistryBadVersion = errors.New("registry: unsupported version")

	// ErrRegistryProjectsMissing marks a registry without the projects key.
	ErrRegistryProjectsMissing = errors.New(`registry: "projects" missing`)

	// ErrRegistryProjectsNull marks a null projects key.
	ErrRegistryProjectsNull = errors.New(`registry: "projects" is null`)

	// ErrRegistryProjectsNotArray marks a non-array projects key.
	ErrRegistryProjectsNotArray = errors.New(`registry: "projects" is not an array`)

	// ErrRegistryUnknownField marks an unknown registry object field.
	ErrRegistryUnknownField = errors.New("registry: unknown field")

	// ErrRegistryTrailingJSON marks content after the registry JSON value.
	ErrRegistryTrailingJSON = errors.New("registry: trailing JSON")

	// ErrRegistryInvalidName marks an empty project name.
	ErrRegistryInvalidName = errors.New("registry: invalid project name")

	// ErrRegistryNameNewline marks a name with a line break or a comma.
	ErrRegistryNameNewline = errors.New("registry: name with line break or comma")

	// ErrRegistryReservedName marks the reserved project name.
	ErrRegistryReservedName = errors.New("registry: reserved project name")

	// ErrRegistryDuplicateName marks a repeated project name.
	ErrRegistryDuplicateName = errors.New("registry: duplicate project name")

	// ErrRegistryDuplicatePath marks two projects on one directory.
	ErrRegistryDuplicatePath = errors.New("registry: duplicate project path")

	// ErrRegistryPathRelative marks an empty or relative project path.
	ErrRegistryPathRelative = errors.New("registry: project path is not absolute")

	// ErrRegistryDescriptionNewline marks a description with a line break.
	ErrRegistryDescriptionNewline = errors.New("registry: description with line break")

	// ErrRegistryRead marks a registry file read failure.
	ErrRegistryRead = errors.New("registry: read failed")

	// ErrRegistryWrite marks a registry write failure: an unusable config
	// directory, a lock failure, a temp-file failure or a failed rename. The
	// target file is never left half-written (registry_write.go).
	ErrRegistryWrite = errors.New("registry: write failed")

	// ErrRegistryNoChange marks an edit that would change no field; the write
	// is refused before the file is touched.
	ErrRegistryNoChange = errors.New("registry: no changed fields")
)

// RegistryError is the typed registry failure. Kind is one of the granular
// ErrRegistry* sentinels (nil for an unclassified JSON decode failure, e.g.
// a syntax error); the remaining fields carry the offending value for
// localized rendering; reason is the exact technical detail text (kept
// byte-identical to the pre-typed errors, so the wrapped chain text does
// not change).
type RegistryError struct {
	Kind    error
	Version int
	Field   string
	Name    string
	Path    string
	Desc    string
	Cause   error
	reason  string
}

// Error returns the technical detail text.
func (e *RegistryError) Error() string { return e.reason }

// Unwrap returns the granular kind sentinel, so errors.Is(err, kind) works
// through the LoadRegistry wrap.
func (e *RegistryError) Unwrap() error { return e.Kind }
