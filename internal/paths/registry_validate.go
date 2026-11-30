// registry_validate.go holds the plan §2 entry rules: name, path and
// description shape for one registry entry, plus the cross-entry duplicate
// checks. LoadRegistry applies them to every file it reads and every write
// path applies them through ValidateProjects before the file is replaced.
package paths

import (
	"fmt"
	"path/filepath"
	"strings"
)

// ValidateProjects enforces plan §2: duplicate names are rejected on the
// normalized value; duplicate physical paths are detected only via sameDir
// (no string-prefix comparison); the built-in general store path
// participates in the sameDir duplicate check. It is the single validation
// entry point shared by LoadRegistry and the write path.
func ValidateProjects(projects []Project) error {
	general, err := GeneralStoreDir()
	if err != nil {
		return err
	}
	for i, p := range projects {
		if err := validateEntry(i, p); err != nil {
			return err
		}
		if sameDir(p.Path, general) {
			return &RegistryError{Kind: ErrRegistryDuplicatePath, Path: p.Path,
				reason: fmt.Sprintf("projects[%d]: path %s is the built-in general store", i, p.Path)}
		}
		for j := range i {
			if projects[j].Name == p.Name {
				return &RegistryError{Kind: ErrRegistryDuplicateName, Name: p.Name,
					reason: fmt.Sprintf("projects[%d]: duplicate name %q", i, p.Name)}
			}
			if sameDir(projects[j].Path, p.Path) {
				return &RegistryError{Kind: ErrRegistryDuplicatePath, Path: p.Path,
					reason: fmt.Sprintf("projects[%d]: path %s duplicates projects[%d]", i, p.Path, j)}
			}
		}
	}
	return nil
}

// entryReason formats one validation detail with the index of the offending
// entry. The index stays in the technical text only: the write path reports
// it as the cause, the localized message never shows it.
func entryReason(i int, format string, args ...any) string {
	return fmt.Sprintf("projects[%d]: ", i) + fmt.Sprintf(format, args...)
}

// validateEntry checks one entry: nonempty TrimSpace-normalized name without
// CR/LF or comma ("general" is reserved by exact case), a nonempty absolute
// path (filepath.IsAbs; no tilde/env expansion, no auto-Clean) and an
// optional description without CR/LF. The index is carried into reason so a
// refusal names the entry it came from.
func validateEntry(i int, p Project) error {
	if p.Name == "" {
		return &RegistryError{Kind: ErrRegistryInvalidName, Name: p.Name,
			reason: entryReason(i, "name is empty after TrimSpace")}
	}
	if strings.ContainsAny(p.Name, "\r\n") {
		return &RegistryError{Kind: ErrRegistryNameNewline, Name: p.Name,
			reason: entryReason(i, "name %q contains CR/LF", p.Name)}
	}
	if strings.Contains(p.Name, ",") {
		return &RegistryError{Kind: ErrRegistryNameNewline, Name: p.Name,
			reason: entryReason(i, "name %q contains a comma", p.Name)}
	}
	if p.Name == GeneralProjectName {
		return &RegistryError{Kind: ErrRegistryReservedName, Name: p.Name,
			reason: entryReason(i, "name %q is reserved", p.Name)}
	}
	if p.Path == "" {
		return &RegistryError{Kind: ErrRegistryPathRelative, Path: p.Path,
			reason: entryReason(i, "path is empty")}
	}
	if !filepath.IsAbs(p.Path) {
		return &RegistryError{Kind: ErrRegistryPathRelative, Path: p.Path,
			reason: entryReason(i, "path is not absolute: %s", p.Path)}
	}
	if strings.ContainsAny(p.Description, "\r\n") {
		return &RegistryError{Kind: ErrRegistryDescriptionNewline, Desc: p.Description,
			reason: entryReason(i, "description contains CR/LF")}
	}
	return nil
}
