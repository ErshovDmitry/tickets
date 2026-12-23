package domain

// T-0256: message helpers for the legacy-store diagnostics and the
// `ticket stores migrate` command — the stderr hint, the dry-run plan, the
// conflict abort, the applied line and the two failure reports. The strings
// live on the shared dict (i18n_types.go) and are loaded from the same
// embedded langs/*.json documents as the rest of the dictionary; the rules
// below check them (non-empty, placeholder counts). Runtime access goes
// through getDict, so RU/EN rendering and the EN fallback for an unknown
// language mirror every other message; stay aligned with other languages'
// rules. This block sits in its own file so i18n_dict_rules.go keeps its
// historical order untouched — it joins the validation table through the
// append below (the i18n_registry_messages.go precedent).

import "fmt"

// Field getters for the legacy-store and migration keys: one closure per
// dictJSON field, shared by the rules below.
var (
	getWarnLegacyStoreFound       = func(dj dictJSON) string { return dj.WarnLegacyStoreFound }
	getStoresMigrateNothing       = func(dj dictJSON) string { return dj.StoresMigrateNothing }
	getStoresMigratePlanLine      = func(dj dictJSON) string { return dj.StoresMigratePlanLine }
	getStoresMigratePlanSummary   = func(dj dictJSON) string { return dj.StoresMigratePlanSummary }
	getStoresMigrateConflictLine  = func(dj dictJSON) string { return dj.StoresMigrateConflictLine }
	getStoresMigrateConflictAbort = func(dj dictJSON) string { return dj.StoresMigrateConflictAbort }
	getStoresMigrateApplied       = func(dj dictJSON) string { return dj.StoresMigrateApplied }
	getErrMigrateLegacy           = func(dj dictJSON) string { return dj.ErrMigrateLegacy }
	getErrMigrateApply            = func(dj dictJSON) string { return dj.ErrMigrateApply }
	getErrMigrateConfigDirUnsafe  = func(dj dictJSON) string { return dj.ErrMigrateConfigDirUnsafe }
)

// WarnLegacyStoreFound returns the stderr hint naming the pre-T-0249 store.
// It is diagnostics only: the resolution tiers and every exit code are
// unchanged by it.
func WarnLegacyStoreFound(lang Lang, path string) string {
	return fmt.Sprintf(getDict(lang).warnLegacyStoreFound, path)
}

// StoresMigrateNothing returns the "nothing to migrate" line of a run that
// found no legacy store or no transferable ticket in it (exit 0).
func StoresMigrateNothing(lang Lang) string { return getDict(lang).storesMigrateNothing }

// StoresMigratePlanLine returns one dry-run plan row: the file name and the
// action token that would be taken for it.
func StoresMigratePlanLine(lang Lang, file, action string) string {
	return fmt.Sprintf(getDict(lang).storesMigratePlanLine, file, action)
}

// StoresMigratePlanSummary closes the plan with the number of transferable
// files and the target store path.
func StoresMigratePlanSummary(lang Lang, count, dir string) string {
	return fmt.Sprintf(getDict(lang).storesMigratePlanSummary, count, dir)
}

// StoresMigrateConflictLine returns one conflict report: the file name whose
// target copy holds different bytes.
func StoresMigrateConflictLine(lang Lang, name string) string {
	return fmt.Sprintf(getDict(lang).storesMigrateConflictLine, name)
}

// StoresMigrateConflictAbort returns the all-or-nothing abort report with the
// number of conflicts; nothing was written and the legacy store is untouched.
func StoresMigrateConflictAbort(lang Lang, count string) string {
	return fmt.Sprintf(getDict(lang).storesMigrateConflictAbort, count)
}

// StoresMigrateApplied returns the success line: the number of published
// files and the backup path the legacy store was moved to.
func StoresMigrateApplied(lang Lang, count, backup string) string {
	return fmt.Sprintf(getDict(lang).storesMigrateApplied, count, backup)
}

// ErrMigrateLegacy returns the localized report of an unreadable or
// non-directory legacy store, naming its path.
func ErrMigrateLegacy(lang Lang, path string) string {
	return fmt.Sprintf(getDict(lang).errMigrateLegacy, path)
}

// ErrMigrateApply returns the localized report of a failed migration step:
// the stage token and the underlying detail.
func ErrMigrateApply(lang Lang, stage, detail string) string {
	return fmt.Sprintf(getDict(lang).errMigrateApply, stage, detail)
}

// ErrMigrateConfigDirUnsafe returns the localized refusal when a migration
// directory (config dir, target store or backup parent) is a symlink or a file.
func ErrMigrateConfigDirUnsafe(lang Lang, path string) string {
	return fmt.Sprintf(getDict(lang).errMigrateConfigDirUnsafe, path)
}

// migrateDictRules is the ordered validation block for the legacy-store and
// migration keys. It joins the validation table after every block that is
// already there, so the existing entries keep their order and their
// precedence (T-0146).
var migrateDictRules = []dictRule{
	nonEmpty("warnLegacyStoreFound", getWarnLegacyStoreFound),
	count("warnLegacyStoreFound", "s", 1, getWarnLegacyStoreFound),
	nonEmpty("storesMigrateNothing", getStoresMigrateNothing),
	count("storesMigrateNothing", "s", 0, getStoresMigrateNothing),
	nonEmpty("storesMigratePlanLine", getStoresMigratePlanLine),
	count("storesMigratePlanLine", "s", 2, getStoresMigratePlanLine),
	nonEmpty("storesMigratePlanSummary", getStoresMigratePlanSummary),
	count("storesMigratePlanSummary", "s", 2, getStoresMigratePlanSummary),
	nonEmpty("storesMigrateConflictLine", getStoresMigrateConflictLine),
	count("storesMigrateConflictLine", "s", 1, getStoresMigrateConflictLine),
	nonEmpty("storesMigrateConflictAbort", getStoresMigrateConflictAbort),
	count("storesMigrateConflictAbort", "s", 1, getStoresMigrateConflictAbort),
	nonEmpty("storesMigrateApplied", getStoresMigrateApplied),
	count("storesMigrateApplied", "s", 2, getStoresMigrateApplied),
	nonEmpty("errMigrateLegacy", getErrMigrateLegacy),
	count("errMigrateLegacy", "s", 1, getErrMigrateLegacy),
	nonEmpty("errMigrateApply", getErrMigrateApply),
	count("errMigrateApply", "s", 2, getErrMigrateApply),
	nonEmpty("errMigrateConfigDirUnsafe", getErrMigrateConfigDirUnsafe),
	count("errMigrateConfigDirUnsafe", "s", 1, getErrMigrateConfigDirUnsafe),
}

// The block joins the validation table from a variable initializer (the
// i18n_registry_messages.go precedent): every init() runs after all
// initializers, and the dictionaries are loaded from init(), which must
// already validate against the appended block.
var _ = appendMigrateRules()

func appendMigrateRules() bool {
	dictValidationRules = append(dictValidationRules, migrateDictRules...)
	return true
}
