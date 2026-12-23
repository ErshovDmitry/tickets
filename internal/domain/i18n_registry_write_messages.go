package domain

// T-0255: message helpers for the registry write path — `ticket projects
// add|edit|remove` refusals, the three success lines and the audit trail
// vocabulary (default reason, unknown timestamp). The strings live on the
// shared dict (i18n_types.go) and are loaded from the same embedded
// langs/*.json documents as the rest of the dictionary; the rules below
// check them (non-empty, placeholder counts). Runtime access goes through
// getDict, so RU/EN rendering and the EN fallback for unknown languages
// mirror every other message.
//
// This block lives in its own file (not in i18n_registry_messages.go) to
// keep both files inside the 300-line budget.

import (
	"fmt"
)

// Field getters for the registry write keys: one closure per dictJSON
// field, shared by the registry write validation rules.
var (
	getErrRegistryReasonRequired  = func(dj dictJSON) string { return dj.ErrRegistryReasonRequired }
	getErrRegistryWriteFailed     = func(dj dictJSON) string { return dj.ErrRegistryWriteFailed }
	getErrRegistryProjectNotFound = func(dj dictJSON) string { return dj.ErrRegistryProjectNotFound }
	getErrRegistryNoFields        = func(dj dictJSON) string { return dj.ErrRegistryNoFields }
	getErrRegistryNoChange        = func(dj dictJSON) string { return dj.ErrRegistryNoChange }
	getErrRegistryConfigDirUnsafe = func(dj dictJSON) string { return dj.ErrRegistryConfigDirUnsafe }
	getMsgRegistryAdded           = func(dj dictJSON) string { return dj.MsgRegistryAdded }
	getMsgRegistryUpdated         = func(dj dictJSON) string { return dj.MsgRegistryUpdated }
	getMsgRegistryRemoved         = func(dj dictJSON) string { return dj.MsgRegistryRemoved }
	getRegistryReasonDefault      = func(dj dictJSON) string { return dj.RegistryReasonDefault }
	getRegistryTimestampUnknown   = func(dj dictJSON) string { return dj.RegistryTimestampUnknown }
)

// ErrRegistryReasonRequired returns the localized refusal for an edit or
// remove without a --reason value, naming the refused subcommand.
func ErrRegistryReasonRequired(lang Lang, sub string) string {
	return fmt.Sprintf(getDict(lang).errRegistryReasonRequired, sub)
}

// ErrRegistryWriteFailed returns the localized report of a failed registry
// write: the config path and the underlying cause.
func ErrRegistryWriteFailed(lang Lang, path string, cause error) string {
	return fmt.Sprintf(getDict(lang).errRegistryWriteFailed, path, cause)
}

// ErrRegistryProjectNotFound returns the localized refusal for a name that
// no registry entry carries.
func ErrRegistryProjectNotFound(lang Lang, name string) string {
	return fmt.Sprintf(getDict(lang).errRegistryProjectNotFound, name)
}

// ErrRegistryNoFields returns the localized refusal for an edit without a
// single --path/--description flag.
func ErrRegistryNoFields(lang Lang) string { return getDict(lang).errRegistryNoFields }

// ErrRegistryNoChange returns the localized refusal for an edit whose
// values equal the stored ones (the file is not touched).
func ErrRegistryNoChange(lang Lang, name string) string {
	return fmt.Sprintf(getDict(lang).errRegistryNoChange, name)
}

// ErrRegistryConfigDirUnsafe returns the localized refusal for a registry
// write when the config directory path is a symlink or a regular file.
func ErrRegistryConfigDirUnsafe(lang Lang, path string) string {
	return fmt.Sprintf(getDict(lang).errRegistryConfigDirUnsafe, path)
}

// MsgRegistryAdded returns the localized success line of an add, with the
// created/updated timestamps already rendered.
func MsgRegistryAdded(lang Lang, name, created, updated string) string {
	return fmt.Sprintf(getDict(lang).msgRegistryAdded, name, created, updated)
}

// MsgRegistryUpdated returns the localized success line of an edit, with
// the created/updated timestamps already rendered.
func MsgRegistryUpdated(lang Lang, name, created, updated string) string {
	return fmt.Sprintf(getDict(lang).msgRegistryUpdated, name, created, updated)
}

// MsgRegistryRemoved returns the localized success line of a remove.
func MsgRegistryRemoved(lang Lang, name string) string {
	return fmt.Sprintf(getDict(lang).msgRegistryRemoved, name)
}

// RegistryReasonDefault returns the audit reason stored when an add carries
// no --reason value. It is data, not a diagnostic: it becomes part of the
// registry file and of every reader's output.
func RegistryReasonDefault(lang Lang) string { return getDict(lang).registryReasonDefault }

// RegistryTimestamp renders one audit timestamp for output. An empty value
// means the entry predates the v2 schema (a v1 registry has no timestamps,
// and backfilling them would falsify the history), so it renders as the
// localized "unknown" instead of an empty gap or a zero date.
func RegistryTimestamp(lang Lang, stamp string) string {
	if stamp == "" {
		return getDict(lang).registryTimestampUnknown
	}
	return stamp
}

// registryWriteDictRules is the ordered validation block for the registry
// write keys. It joins the validation table after the registry read block,
// so the entries that are already there keep their order and their
// precedence (T-0146).
var registryWriteDictRules = []dictRule{
	nonEmpty("errRegistryReasonRequired", getErrRegistryReasonRequired),
	count("errRegistryReasonRequired", "s", 1, getErrRegistryReasonRequired),
	nonEmpty("errRegistryWriteFailed", getErrRegistryWriteFailed),
	count("errRegistryWriteFailed", "s", 1, getErrRegistryWriteFailed),
	count("errRegistryWriteFailed", "v", 1, getErrRegistryWriteFailed),
	nonEmpty("errRegistryProjectNotFound", getErrRegistryProjectNotFound),
	count("errRegistryProjectNotFound", "s", 1, getErrRegistryProjectNotFound),
	nonEmpty("errRegistryNoFields", getErrRegistryNoFields),
	count("errRegistryNoFields", "s", 0, getErrRegistryNoFields),
	nonEmpty("errRegistryNoChange", getErrRegistryNoChange),
	count("errRegistryNoChange", "s", 1, getErrRegistryNoChange),
	nonEmpty("errRegistryConfigDirUnsafe", getErrRegistryConfigDirUnsafe),
	count("errRegistryConfigDirUnsafe", "s", 1, getErrRegistryConfigDirUnsafe),
	nonEmpty("msgRegistryAdded", getMsgRegistryAdded),
	count("msgRegistryAdded", "s", 3, getMsgRegistryAdded),
	nonEmpty("msgRegistryUpdated", getMsgRegistryUpdated),
	count("msgRegistryUpdated", "s", 3, getMsgRegistryUpdated),
	nonEmpty("msgRegistryRemoved", getMsgRegistryRemoved),
	count("msgRegistryRemoved", "s", 1, getMsgRegistryRemoved),
	nonEmpty("registryReasonDefault", getRegistryReasonDefault),
	count("registryReasonDefault", "s", 0, getRegistryReasonDefault),
	nonEmpty("registryTimestampUnknown", getRegistryTimestampUnknown),
	count("registryTimestampUnknown", "s", 0, getRegistryTimestampUnknown),
}

// The block joins the validation table from a variable initializer (the
// i18n_registry_messages.go precedent): every init() runs after all
// initializers, and the dictionaries are loaded from init(), which must
// already validate against the appended block.
var _ = appendRegistryWriteRules()

func appendRegistryWriteRules() bool {
	dictValidationRules = append(dictValidationRules, registryWriteDictRules...)
	return true
}
