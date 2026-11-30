package domain

// T-0249: message helpers for the project registry (ticket projects /
// ticket stores / list --all-projects and --stores / show --project). The
// strings live on the shared dict (i18n_types.go): loadDict unmarshals them
// from the same embedded langs/*.json documents as the rest of the dictionary
// and the rules below check them (non-empty, placeholder counts). Runtime
// access goes through getDict, so RU/EN rendering and the EN fallback for
// unknown languages mirror every other message. The missing-value refusal of
// --project reuses the existing ErrFlagRequiresValue key: it names the flag
// and says the same thing.

import (
	"fmt"
)

// Field getters for the registry keys: one closure per dictJSON field,
// shared by the registry validation rules.
var (
	getErrRegistryBadVersion         = func(dj dictJSON) string { return dj.ErrRegistryBadVersion }
	getErrRegistryProjectsMissing    = func(dj dictJSON) string { return dj.ErrRegistryProjectsMissing }
	getErrRegistryProjectsNull       = func(dj dictJSON) string { return dj.ErrRegistryProjectsNull }
	getErrRegistryProjectsNotArray   = func(dj dictJSON) string { return dj.ErrRegistryProjectsNotArray }
	getErrRegistryUnknownField       = func(dj dictJSON) string { return dj.ErrRegistryUnknownField }
	getErrRegistryTrailingJSON       = func(dj dictJSON) string { return dj.ErrRegistryTrailingJSON }
	getErrRegistryInvalidName        = func(dj dictJSON) string { return dj.ErrRegistryInvalidName }
	getErrRegistryNameNewline        = func(dj dictJSON) string { return dj.ErrRegistryNameNewline }
	getErrRegistryReservedName       = func(dj dictJSON) string { return dj.ErrRegistryReservedName }
	getErrRegistryDuplicateName      = func(dj dictJSON) string { return dj.ErrRegistryDuplicateName }
	getErrRegistryDuplicatePath      = func(dj dictJSON) string { return dj.ErrRegistryDuplicatePath }
	getErrRegistryPathRelative       = func(dj dictJSON) string { return dj.ErrRegistryPathRelative }
	getErrRegistryDescriptionNewline = func(dj dictJSON) string { return dj.ErrRegistryDescriptionNewline }
	getErrRegistryRead               = func(dj dictJSON) string { return dj.ErrRegistryRead }
	getErrRegistryAmbiguousMatch     = func(dj dictJSON) string { return dj.ErrRegistryAmbiguousMatch }
	getWarnProjectStale              = func(dj dictJSON) string { return dj.WarnProjectStale }
	getWarnRegistryBroken            = func(dj dictJSON) string { return dj.WarnRegistryBroken }
	getErrUserConfigDir              = func(dj dictJSON) string { return dj.ErrUserConfigDir }
	getErrScopeFlagsConflict         = func(dj dictJSON) string { return dj.ErrScopeFlagsConflict }
	getErrFlagRepeated               = func(dj dictJSON) string { return dj.ErrFlagRepeated }
	getErrStoreNameEmpty             = func(dj dictJSON) string { return dj.ErrStoreNameEmpty }
	getErrStoreNameDuplicate         = func(dj dictJSON) string { return dj.ErrStoreNameDuplicate }
	getErrStoreNameUnknown           = func(dj dictJSON) string { return dj.ErrStoreNameUnknown }
	getErrMultiListJSON              = func(dj dictJSON) string { return dj.ErrMultiListJSON }
	getWarnStoreUnavailable          = func(dj dictJSON) string { return dj.WarnStoreUnavailable }
	getErrProjectFlagGlued           = func(dj dictJSON) string { return dj.ErrProjectFlagGlued }
	getErrProjectUnknown             = func(dj dictJSON) string { return dj.ErrProjectUnknown }
	getErrProjectStale               = func(dj dictJSON) string { return dj.ErrProjectStale }
	getHdrProject                    = func(dj dictJSON) string { return dj.HdrProject }
	getHdrPath                       = func(dj dictJSON) string { return dj.HdrPath }
	getHdrExists                     = func(dj dictJSON) string { return dj.HdrExists }
	getHdrTickets                    = func(dj dictJSON) string { return dj.HdrTickets }
	getHdrStale                      = func(dj dictJSON) string { return dj.HdrStale }
	getHdrDescription                = func(dj dictJSON) string { return dj.HdrDescription }
	getHdrStore                      = func(dj dictJSON) string { return dj.HdrStore }
	getStoresLine                    = func(dj dictJSON) string { return dj.StoresLine }
)

// ErrRegistryBadVersion returns the localized refusal for an unsupported registry version.
func ErrRegistryBadVersion(lang Lang, version int) string {
	return fmt.Sprintf(getDict(lang).errRegistryBadVersion, version)
}

// ErrRegistryProjectsMissing returns the localized refusal for a registry without the projects key.
func ErrRegistryProjectsMissing(lang Lang) string { return getDict(lang).errRegistryProjectsMissing }

// ErrRegistryProjectsNull returns the localized refusal for a null projects key.
func ErrRegistryProjectsNull(lang Lang) string { return getDict(lang).errRegistryProjectsNull }

// ErrRegistryProjectsNotArray returns the localized refusal for a non-array projects key.
func ErrRegistryProjectsNotArray(lang Lang) string { return getDict(lang).errRegistryProjectsNotArray }

// ErrRegistryUnknownField returns the localized refusal for an unknown registry field.
func ErrRegistryUnknownField(lang Lang, field string) string {
	return fmt.Sprintf(getDict(lang).errRegistryUnknownField, field)
}

// ErrRegistryTrailingJSON returns the localized refusal for content after the registry object.
func ErrRegistryTrailingJSON(lang Lang) string { return getDict(lang).errRegistryTrailingJSON }

// ErrRegistryInvalidName returns the localized refusal for an empty project name.
func ErrRegistryInvalidName(lang Lang, name string) string {
	return fmt.Sprintf(getDict(lang).errRegistryInvalidName, name)
}

// ErrRegistryNameNewline returns the localized refusal for a name with a line break or a comma.
func ErrRegistryNameNewline(lang Lang, name string) string {
	return fmt.Sprintf(getDict(lang).errRegistryNameNewline, name)
}

// ErrRegistryReservedName returns the localized refusal for the reserved project name.
func ErrRegistryReservedName(lang Lang, name string) string {
	return fmt.Sprintf(getDict(lang).errRegistryReservedName, name)
}

// ErrRegistryDuplicateName returns the localized refusal for a repeated project name.
func ErrRegistryDuplicateName(lang Lang, name string) string {
	return fmt.Sprintf(getDict(lang).errRegistryDuplicateName, name)
}

// ErrRegistryDuplicatePath returns the localized refusal for two projects on one directory.
func ErrRegistryDuplicatePath(lang Lang, path string) string {
	return fmt.Sprintf(getDict(lang).errRegistryDuplicatePath, path)
}

// ErrRegistryPathRelative returns the localized refusal for a relative project path.
func ErrRegistryPathRelative(lang Lang, path string) string {
	return fmt.Sprintf(getDict(lang).errRegistryPathRelative, path)
}

// ErrRegistryDescriptionNewline returns the localized refusal for a description with a line break.
func ErrRegistryDescriptionNewline(lang Lang, description string) string {
	return fmt.Sprintf(getDict(lang).errRegistryDescriptionNewline, description)
}

// ErrRegistryRead returns the localized report for an unreadable registry file.
func ErrRegistryRead(lang Lang, path string, cause error) string {
	return fmt.Sprintf(getDict(lang).errRegistryRead, path, cause)
}

// ErrRegistryAmbiguousMatch returns the localized refusal for a store matching several projects.
func ErrRegistryAmbiguousMatch(lang Lang, path string) string {
	return fmt.Sprintf(getDict(lang).errRegistryAmbiguousMatch, path)
}

// WarnProjectStale returns the localized diagnostic for a project whose directory is gone.
func WarnProjectStale(lang Lang, name, path string) string {
	return fmt.Sprintf(getDict(lang).warnProjectStale, name, path)
}

// WarnRegistryBroken returns the localized warning for an unusable registry file.
func WarnRegistryBroken(lang Lang, configPath string) string {
	return fmt.Sprintf(getDict(lang).warnRegistryBroken, configPath)
}

// ErrUserConfigDir returns the localized report for a failing os.UserConfigDir call.
func ErrUserConfigDir(lang Lang, cause error) string {
	return fmt.Sprintf(getDict(lang).errUserConfigDir, cause)
}

// ErrScopeFlagsConflict returns the localized refusal for --all-projects with --stores.
func ErrScopeFlagsConflict(lang Lang) string { return getDict(lang).errScopeFlagsConflict }

// ErrFlagRepeated returns the localized refusal for a repeated scope flag.
func ErrFlagRepeated(lang Lang, flag string) string {
	return fmt.Sprintf(getDict(lang).errFlagRepeated, flag)
}

// ErrStoreNameEmpty returns the localized refusal for an empty store name.
func ErrStoreNameEmpty(lang Lang) string { return getDict(lang).errStoreNameEmpty }

// ErrStoreNameDuplicate returns the localized refusal for a store name given twice.
func ErrStoreNameDuplicate(lang Lang, name string) string {
	return fmt.Sprintf(getDict(lang).errStoreNameDuplicate, name)
}

// ErrStoreNameUnknown returns the localized refusal for an unknown store name.
func ErrStoreNameUnknown(lang Lang, name string) string {
	return fmt.Sprintf(getDict(lang).errStoreNameUnknown, name)
}

// ErrMultiListJSON returns the localized refusal for --json in a multi-store listing.
func ErrMultiListJSON(lang Lang) string { return getDict(lang).errMultiListJSON }

// WarnStoreUnavailable returns the localized warning for an unreadable store.
func WarnStoreUnavailable(lang Lang, store string) string {
	return fmt.Sprintf(getDict(lang).warnStoreUnavailable, store)
}

// ErrProjectFlagGlued returns the localized refusal for the --project=<name> form.
func ErrProjectFlagGlued(lang Lang) string { return getDict(lang).errProjectFlagGlued }

// ErrProjectUnknown returns the localized refusal for an unknown project name.
func ErrProjectUnknown(lang Lang, name string) string {
	return fmt.Sprintf(getDict(lang).errProjectUnknown, name)
}

// ErrProjectStale returns the localized refusal for a project whose directory is gone.
func ErrProjectStale(lang Lang, name, path string) string {
	return fmt.Sprintf(getDict(lang).errProjectStale, name, path)
}

// HdrProject returns the localized column header of the project name column.
func HdrProject(lang Lang) string { return getDict(lang).hdrProject }

// HdrPath returns the localized column header of the path column.
func HdrPath(lang Lang) string { return getDict(lang).hdrPath }

// HdrExists returns the localized column header of the exists column.
func HdrExists(lang Lang) string { return getDict(lang).hdrExists }

// HdrTickets returns the localized column header of the ticket count column.
func HdrTickets(lang Lang) string { return getDict(lang).hdrTickets }

// HdrStale returns the localized column header of the stale column.
func HdrStale(lang Lang) string { return getDict(lang).hdrStale }

// HdrDescription returns the localized column header of the description column.
func HdrDescription(lang Lang) string { return getDict(lang).hdrDescription }

// HdrStore returns the localized column header of the store column.
func HdrStore(lang Lang) string { return getDict(lang).hdrStore }

// StoresLine returns the localized one-line summary of the stores command.
func StoresLine(lang Lang, selected, tier, path string) string {
	return fmt.Sprintf(getDict(lang).storesLine, selected, tier, path)
}

// registryDictRules is the ordered validation block for the registry keys.
// It joins the validation table after the write block, so the entries that
// are already there keep their order and their precedence (T-0146).
var registryDictRules = []dictRule{
	nonEmpty("errRegistryBadVersion", getErrRegistryBadVersion),
	count("errRegistryBadVersion", "d", 1, getErrRegistryBadVersion),
	nonEmpty("errRegistryProjectsMissing", getErrRegistryProjectsMissing),
	count("errRegistryProjectsMissing", "s", 0, getErrRegistryProjectsMissing),
	nonEmpty("errRegistryProjectsNull", getErrRegistryProjectsNull),
	count("errRegistryProjectsNull", "s", 0, getErrRegistryProjectsNull),
	nonEmpty("errRegistryProjectsNotArray", getErrRegistryProjectsNotArray),
	count("errRegistryProjectsNotArray", "s", 0, getErrRegistryProjectsNotArray),
	nonEmpty("errRegistryUnknownField", getErrRegistryUnknownField),
	count("errRegistryUnknownField", "s", 1, getErrRegistryUnknownField),
	nonEmpty("errRegistryTrailingJSON", getErrRegistryTrailingJSON),
	count("errRegistryTrailingJSON", "s", 0, getErrRegistryTrailingJSON),
	nonEmpty("errRegistryInvalidName", getErrRegistryInvalidName),
	count("errRegistryInvalidName", "s", 1, getErrRegistryInvalidName),
	nonEmpty("errRegistryNameNewline", getErrRegistryNameNewline),
	count("errRegistryNameNewline", "s", 1, getErrRegistryNameNewline),
	nonEmpty("errRegistryReservedName", getErrRegistryReservedName),
	count("errRegistryReservedName", "s", 1, getErrRegistryReservedName),
	nonEmpty("errRegistryDuplicateName", getErrRegistryDuplicateName),
	count("errRegistryDuplicateName", "s", 1, getErrRegistryDuplicateName),
	nonEmpty("errRegistryDuplicatePath", getErrRegistryDuplicatePath),
	count("errRegistryDuplicatePath", "s", 1, getErrRegistryDuplicatePath),
	nonEmpty("errRegistryPathRelative", getErrRegistryPathRelative),
	count("errRegistryPathRelative", "s", 1, getErrRegistryPathRelative),
	nonEmpty("errRegistryDescriptionNewline", getErrRegistryDescriptionNewline),
	count("errRegistryDescriptionNewline", "s", 1, getErrRegistryDescriptionNewline),
	nonEmpty("errRegistryRead", getErrRegistryRead),
	count("errRegistryRead", "s", 1, getErrRegistryRead),
	count("errRegistryRead", "v", 1, getErrRegistryRead),
	nonEmpty("errRegistryAmbiguousMatch", getErrRegistryAmbiguousMatch),
	count("errRegistryAmbiguousMatch", "s", 1, getErrRegistryAmbiguousMatch),
	nonEmpty("warnProjectStale", getWarnProjectStale),
	count("warnProjectStale", "s", 2, getWarnProjectStale),
	nonEmpty("warnRegistryBroken", getWarnRegistryBroken),
	count("warnRegistryBroken", "s", 1, getWarnRegistryBroken),
	nonEmpty("errUserConfigDir", getErrUserConfigDir),
	count("errUserConfigDir", "v", 1, getErrUserConfigDir),
	nonEmpty("errScopeFlagsConflict", getErrScopeFlagsConflict),
	count("errScopeFlagsConflict", "s", 0, getErrScopeFlagsConflict),
	nonEmpty("errFlagRepeated", getErrFlagRepeated),
	count("errFlagRepeated", "s", 1, getErrFlagRepeated),
	nonEmpty("errStoreNameEmpty", getErrStoreNameEmpty),
	count("errStoreNameEmpty", "s", 0, getErrStoreNameEmpty),
	nonEmpty("errStoreNameDuplicate", getErrStoreNameDuplicate),
	count("errStoreNameDuplicate", "s", 1, getErrStoreNameDuplicate),
	nonEmpty("errStoreNameUnknown", getErrStoreNameUnknown),
	count("errStoreNameUnknown", "s", 1, getErrStoreNameUnknown),
	nonEmpty("errMultiListJSON", getErrMultiListJSON),
	count("errMultiListJSON", "s", 0, getErrMultiListJSON),
	nonEmpty("warnStoreUnavailable", getWarnStoreUnavailable),
	count("warnStoreUnavailable", "s", 1, getWarnStoreUnavailable),
	nonEmpty("errProjectFlagGlued", getErrProjectFlagGlued),
	count("errProjectFlagGlued", "s", 0, getErrProjectFlagGlued),
	nonEmpty("errProjectUnknown", getErrProjectUnknown),
	count("errProjectUnknown", "s", 1, getErrProjectUnknown),
	nonEmpty("errProjectStale", getErrProjectStale),
	count("errProjectStale", "s", 2, getErrProjectStale),
	nonEmpty("hdrProject", getHdrProject),
	count("hdrProject", "s", 0, getHdrProject),
	nonEmpty("hdrPath", getHdrPath),
	count("hdrPath", "s", 0, getHdrPath),
	nonEmpty("hdrExists", getHdrExists),
	count("hdrExists", "s", 0, getHdrExists),
	nonEmpty("hdrTickets", getHdrTickets),
	count("hdrTickets", "s", 0, getHdrTickets),
	nonEmpty("hdrStale", getHdrStale),
	count("hdrStale", "s", 0, getHdrStale),
	nonEmpty("hdrDescription", getHdrDescription),
	count("hdrDescription", "s", 0, getHdrDescription),
	nonEmpty("hdrStore", getHdrStore),
	count("hdrStore", "s", 0, getHdrStore),
	nonEmpty("storesLine", getStoresLine),
	count("storesLine", "s", 3, getStoresLine),
}

// The registry block joins the validation table from a variable initializer,
// not from an init() function: every init() runs after all initializers, and
// the embedded dictionaries are loaded from i18n_registry.go's init(), which
// must already validate against the appended block.
var _ = appendRegistryRules()

func appendRegistryRules() bool {
	dictValidationRules = append(dictValidationRules, registryDictRules...)
	return true
}
