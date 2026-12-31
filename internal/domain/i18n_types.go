package domain

import (
	"errors"
)

// This file holds the i18n value types: the language identifier, the
// per-language dictionary shape, the init error classes and the canonical
// section identifiers shared by the parser and renderer.

// Lang identifies the language of a ticket file's format (section headers,
// meta labels, stubs, journal templates). It affects only: (1) emission of
// new journal lines, (2) stub choice for empty sections, (3) default forms
// for absent components. It does NOT affect preserved raw templates (LOCK
// D1): recognized lines re-emit byte-identically, free suffixes intact.
type Lang string

const (
	LangRU Lang = "ru"
	LangEN Lang = "en"
)

// dict holds all emission and recognition templates for one language.
type dict struct {
	// Section headers: full emission strings "## Name" or "## Name (suffix)".
	// Index order: Summary, Details, UserComments, Comments, Journal.
	headers [5]string

	// Meta emission forms with %s placeholder(s). Status/Priority/Project/
	// Tool have one slot; Created has two (timestamp · by author).
	statusFmt   string
	priorityFmt string
	projectFmt  string
	toolFmt     string
	createdFmt  string

	// Stubs for empty Details and UserComments. No stub for Comments (by
	// design: Comments section has no stub, T-0035).
	detailsStub      string
	userCommentsStub string

	// T-0109: detailsFormat is the NEW empty-Details block (a multiline
	// HTML comment carrying the numbered-list rule). detailsStub stays the
	// LEGACY stub, emitted by Render for legacy tickets.
	detailsFormat string

	// Journal templates for emission (also used for parsing). Three forms:
	// creation "- TS — ticket created (who).", transition "- TS — status:
	// from → to[ · comment] (who)", archive "- TS — moved to archive (who)".
	journalCreation   string
	journalTransition string
	journalArchive    string

	// T-0040: multi-project support
	warnNewProject string // 1 %s: project name
	noTickets      string // 1 %s: filter description

	// T-0075: verbatim CLI error message (no placeholders).
	errTitleCTL string

	// T-0065: rejection for journal inputs (comment/who) carrying CR/LF.
	errJournalNewline string

	// T-0072: rejection for a `show` argument with no digits (1 %s: the
	// offending argument).
	errTicketArgNonNumeric string

	// T-0068: rejection for a flag-like arg in `set`'s number/status
	// position (1 %s: the offending flag argument).
	errUnknownFlag string

	// T-0080: CLI error/message keys (foundation layer; CLI call-site
	// wiring is a follow-up). Placeholder counts are validated in loadDict.
	errNoClosedTicketsToArchive string
	errAlreadyArchived          string
	errArchiveOnlyDoneClosed    string // 1 %s: current status
	errFileAlreadyExists        string // 1 %s: file path
	msgInitialized              string // 1 %s: path
	errInitError                string // 1 %v: error
	errConflict                 string // 1 %s: path
	errFlagPRequiresValue       string
	errFlagPRequiresNonEmpty    string
	errRepeatedFlagJson         string
	errUnknownFlagList          string // 1 %s: flag
	errListOneArgMax            string
	errListFilterInvalid        string
	errTitleStartsWithDash      string
	errTitleEmpty               string
	errTypeInvalid              string
	errPriorityInvalid          string
	warnTicketsSavedTo          string // 1 %s: directory
	errUnknownArgument          string // 1 %s: argument
	errFlagRequiresValue        string // 1 %s: flag
	errStatusInvalid            string
	errTicketAlreadyStatus      string // 1 %d: number, 1 %s: status

	// T-0109: details resolver errors (file reference / stdin).
	errDetailsAtBare      string // no placeholders
	errDetailsFileRead    string // 1 %s: path, 1 %v: cause
	errDetailsStdinRead   string // 1 %v: error
	warnExtraArgsIgnored  string // 1 %s: extra args
	errTicketNotFound     string // 1 %s: argument
	hintUseList           string
	hintNumbersStartAtOne string
	hintStoreEmpty        string
	hintNumbersUpTo       string // 1 %d: max number

	// T-0157: a ticket number owned by more than one file.
	errAmbiguousNumber         string // 1 %d: number
	warnAmbiguousNumber        string // 1 %d: number, 1 %s: conflicting absolute paths
	warnAmbiguousNumberSkipped string // 1 %d: number, 1 %s: conflicting absolute paths

	// T-0173: explicit `ticket update-check` messages.
	updateCheckUpToDate   string // 1 %s: current version
	updateCheckAvailable  string // 2 %s: new version, release page URL
	updateCheckNoReleases string // no placeholders
	updateCheckDev        string // 1 %s: current version
	errUpdateCheck        string // 1 %v: error

	// T-0187: `ticket edit` messages. Placeholder counts are validated in
	// loadDict (i18n_dict_rules.go); runtime access goes through getDict.
	errEditUnknownFlag  string // 1 %s: the offending flag argument
	errEditFieldNewline string // no placeholders (project/journal field line breaks or control chars)
	errEditAlreadyField string // 1 %d: number; 2 %s: field name, quoted value
	errProjectEmpty     string // no placeholders (whitespace-only project)

	// T-0189: `ticket delete` messages. Placeholder counts are validated in
	// loadDict (i18n_dict_rules.go); runtime access goes through getDict.
	errDeleteOnlyOpen       string // 1 %s: current filename-derived status
	errDeleteAlreadyDeleted string // no placeholders (terminal deleted state)
	errDeleteInvalidRef     string // 1 %s: the offending ref argument
	deletePromptFmt         string // 1 %s: absolute candidate path
	deleteAsk               string // no placeholders (yes/no prompt)
	deleteRefused           string // no placeholders (non-TTY without --yes)
	deleteCancelled         string // no placeholders (no/EOF/invalid answer)

	// T-0189 W3: terminal/read-only refusal for a set/edit/reopen targeted
	// at a ticket whose file lives in tickets/deleted/.
	errTicketDeletedReadOnly string // 1 %d: number

	// T-0192: store-wide read-only refusal; no placeholders.
	errReadOnly string // no placeholders (store-level, not per-ticket)

	// T-0241: `ticket show --section/--json` modes. Runtime access lives in
	// i18n_show_messages.go via getDict.
	errRepeatedFlagSection string // no placeholders
	errUnknownSection      string // 3 %s: offending name, canonical tokens, aliases
	errFlagsConflictShow   string // no placeholders
	errShowExtraArgsModes  string // 1 %s: extra positional arguments
	errJSONEncodeShow      string // 1 %v: the marshalling error
	errJSONShortWriteShow  string // 2 %d: bytes written, bytes expected

	// T-0240 A2: text write path (comment / section set) messages. Runtime
	// access lives in i18n_write_messages.go via getDict.
	errWriteOneSource          string // no placeholders (exactly one source required)
	errWriteSchemaConflict     string // no placeholders (--schema vs a source)
	errWriteUnknownFlag        string // 2 %s: command name, offending flag argument
	errWriteFileRead           string // 1 %s: path, 1 %v: cause
	errWriteStdinRead          string // 1 %v: cause
	errWriteJSONInvalid        string // 1 %d: byte offset, 1 %v: cause
	errWriteJSONUnknownFields  string // 1 %s: comma-separated found fields
	errWriteEmptyComment       string // no placeholders (empty comment payload)
	errWritePayloadHeading     string // 1 %d: offending payload line number
	errWriteSectionNotEditable string // 2 %s: offending name, editable token list

	// T-0249: project registry messages (registry config errors, store
	// diagnostics, scope-flag and --project refusals, table labels). Runtime
	// access lives in i18n_registry_messages.go via getDict.
	errRegistryBadVersion         string // 1 %d: the version found in the file
	errRegistryProjectsMissing    string // no placeholders
	errRegistryProjectsNull       string // no placeholders
	errRegistryProjectsNotArray   string // no placeholders
	errRegistryUnknownField       string // 1 %s: the offending field name
	errRegistryTrailingJSON       string // no placeholders
	errRegistryInvalidName        string // 1 %s: the offending project name
	errRegistryNameNewline        string // 1 %s: the offending project name
	errRegistryReservedName       string // 1 %s: the reserved name
	errRegistryDuplicateName      string // 1 %s: the duplicated name
	errRegistryDuplicatePath      string // 1 %s: the duplicated path
	errRegistryPathRelative       string // 1 %s: the relative path
	errRegistryDescriptionNewline string // 1 %s: the offending description
	errRegistryRead               string // 1 %s: path, 1 %v: cause
	errRegistryAmbiguousMatch     string // 1 %s: the ambiguous path
	warnProjectStale              string // 2 %s: project name, project path
	warnRegistryBroken            string // 1 %s: registry config path
	errUserConfigDir              string // 1 %v: cause
	errScopeFlagsConflict         string // no placeholders
	errFlagRepeated               string // 1 %s: the repeated flag
	errStoreNameEmpty             string // no placeholders
	errStoreNameDuplicate         string // 1 %s: the repeated store name
	errStoreNameUnknown           string // 1 %s: the unknown store name
	errMultiListJSON              string // no placeholders
	warnStoreUnavailable          string // 1 %s: the unavailable store name
	errProjectFlagGlued           string // no placeholders
	errProjectUnknown             string // 1 %s: the unknown project name
	errProjectStale               string // 2 %s: the stale project name and its path
	hdrProject                    string // no placeholders (table header)
	hdrPath                       string // no placeholders (table header)
	hdrExists                     string // no placeholders (table header)
	hdrTickets                    string // no placeholders (table header)
	hdrStale                      string // no placeholders (table header)
	hdrDescription                string // no placeholders (table header)
	hdrStore                      string // no placeholders (table header)
	storesLine                    string // 3 %s: selected project, tier, path

	// T-0255: registry write path and audit messages (add/edit/remove, the
	// audit reason and the timestamp fallback). Runtime access lives in
	// i18n_registry_write_messages.go via getDict.
	errRegistryReasonRequired  string // 1 %s: the subcommand name
	errRegistryWriteFailed     string // 1 %s: config path, 1 %v: cause
	errRegistryProjectNotFound string // 1 %s: the unknown project name
	errRegistryNoFields        string // no placeholders
	errRegistryNoChange        string // 1 %s: the unchanged project name
	errRegistryConfigDirUnsafe string // 1 %s: the refused config path
	msgRegistryAdded           string // 3 %s: name, created_at, updated_at
	msgRegistryUpdated         string // 3 %s: name, created_at, updated_at
	msgRegistryRemoved         string // 1 %s: the removed project name
	registryReasonDefault      string // no placeholders (stored audit reason)
	registryTimestampUnknown   string // no placeholders (empty timestamp)

	// T-0256: legacy-store diagnostics and `ticket stores migrate`.
	warnLegacyStoreFound       string // 1 %s: legacy store path
	storesMigrateNothing       string // no placeholders
	storesMigratePlanLine      string // 2 %s: file name, action
	storesMigratePlanSummary   string // 2 %s: file count, target store path
	storesMigrateConflictLine  string // 1 %s: conflicting file name
	storesMigrateConflictAbort string // 1 %s: conflict count
	storesMigrateApplied       string // 2 %s: file count, backup path
	errMigrateLegacy           string // 1 %s: legacy store path
	errMigrateApply            string // 2 %s: stage, detail
	errMigrateConfigDirUnsafe  string // 1 %s: the refused config path
	warnLockRaced              string // no placeholders

	errSearchNoTerms       string // no placeholders
	errSearchStatusInvalid string // no placeholders
	errSearchWhereInvalid  string // no placeholders
	errSearchLimitInvalid  string // no placeholders
	searchNoMatches        string // no placeholders
	searchTruncated        string // 2 %d: shown count, total count

	dbStatusPlainFmt        string
	dbStatusMismatchFmt     string
	dbStatusMissingParamFmt string
	dbStatusMissingRowFmt   string
	dbBannerFmt             string
	dbSchemaVersionFmt      string
	dbInitializedFmt        string
	dbUnknownSubcommandFmt  string
	dbEnvInvalidFmt         string
	dbStatusLabelNotSet     string
	dbPingOK                string
	dbLabelNotWritable      string
	dbMigrateNeedsOwner     string
	dbPrincipalMissing      string
	dbModeNotImplemented    string
	dbNoSubcommand          string
	dbUsage                 string
	dbConfigError           string
	dbInitProdRefused       string
	dbInitNeedsReset        string
}

// Init error classes returned (wrapped) by loadFromFS and stored by the
// package initialisation for domain.Init.
// ErrInitFatal means no dictionary was published at all: the package keeps
// its safe empty state (empty registry, dictRU nil, dictEN a non-nil EMPTY
// dict, empty allDicts/patterns), so callers must abort.
// ErrInitDegraded means the mandatory EN dictionary is usable but at least
// one optional dictionary failed to load: the partial candidate is published
// and the broken language is simply unknown (getDict falls back to EN,
// IsKnownLang reports false).
var (
	ErrInitFatal    = errors.New("ticket: i18n initialization failed")
	ErrInitDegraded = errors.New("ticket: i18n initialization degraded")
)

// sectionName is the canonical section identifier used internally and in raw
// template storage.
type sectionName string

const (
	secNameSummary      sectionName = "Summary"
	secNameDetails      sectionName = "Details"
	secNameUserComments sectionName = "User comments"
	secNameComments     sectionName = "Comments"
	secNameJournal      sectionName = "Journal"
)
