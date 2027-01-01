package domain

import (
	"encoding/json"
)

// dictJSON mirrors one langs/*.json document. Field names and json tags
// match the on-disk dictionary format exactly.
type dictJSON struct {
	Headers                     json.RawMessage `json:"headers"`
	StatusFmt                   string          `json:"statusFmt"`
	PriorityFmt                 string          `json:"priorityFmt"`
	ProjectFmt                  string          `json:"projectFmt"`
	ToolFmt                     string          `json:"toolFmt"`
	CreatedFmt                  string          `json:"createdFmt"`
	DetailsStub                 string          `json:"detailsStub"`
	DetailsFormat               string          `json:"detailsFormat"`
	UserCommentsStub            string          `json:"userCommentsStub"`
	JournalCreation             string          `json:"journalCreation"`
	JournalTransition           string          `json:"journalTransition"`
	JournalArchive              string          `json:"journalArchive"`
	WarnNewProject              string          `json:"warnNewProject"`
	NoTickets                   string          `json:"noTickets"`
	ErrTitleCTL                 string          `json:"errTitleCTL"`
	ErrJournalNewline           string          `json:"errJournalNewline"`
	ErrTicketArgNonNumeric      string          `json:"errTicketArgNonNumeric"`
	ErrUnknownFlag              string          `json:"errUnknownFlag"`
	ErrNoClosedTicketsToArchive string          `json:"errNoClosedTicketsToArchive"`
	ErrAlreadyArchived          string          `json:"errAlreadyArchived"`
	ErrArchiveOnlyDoneClosed    string          `json:"errArchiveOnlyDoneClosed"`
	ErrFileAlreadyExists        string          `json:"errFileAlreadyExists"`
	MsgInitialized              string          `json:"msgInitialized"`
	ErrInitError                string          `json:"errInitError"`
	ErrConflict                 string          `json:"errConflict"`
	ErrFlagPRequiresValue       string          `json:"errFlagPRequiresValue"`
	ErrFlagPRequiresNonEmpty    string          `json:"errFlagPRequiresNonEmpty"`
	ErrRepeatedFlagJson         string          `json:"errRepeatedFlagJson"`
	ErrUnknownFlagList          string          `json:"errUnknownFlagList"`
	ErrListOneArgMax            string          `json:"errListOneArgMax"`
	ErrListFilterInvalid        string          `json:"errListFilterInvalid"`
	ErrTitleStartsWithDash      string          `json:"errTitleStartsWithDash"`
	ErrTitleEmpty               string          `json:"errTitleEmpty"`
	ErrTypeInvalid              string          `json:"errTypeInvalid"`
	ErrPriorityInvalid          string          `json:"errPriorityInvalid"`
	WarnTicketsSavedTo          string          `json:"warnTicketsSavedTo"`
	ErrUnknownArgument          string          `json:"errUnknownArgument"`
	ErrFlagRequiresValue        string          `json:"errFlagRequiresValue"`
	ErrStatusInvalid            string          `json:"errStatusInvalid"`
	ErrTicketAlreadyStatus      string          `json:"errTicketAlreadyStatus"`
	ErrDetailsAtBare            string          `json:"errDetailsAtBare"`
	ErrDetailsFileRead          string          `json:"errDetailsFileRead"`
	ErrDetailsStdinRead         string          `json:"errDetailsStdinRead"`
	WarnExtraArgsIgnored        string          `json:"warnExtraArgsIgnored"`
	ErrTicketNotFound           string          `json:"errTicketNotFound"`
	HintUseList                 string          `json:"hintUseList"`
	HintNumbersStartAtOne       string          `json:"hintNumbersStartAtOne"`
	HintStoreEmpty              string          `json:"hintStoreEmpty"`
	HintNumbersUpTo             string          `json:"hintNumbersUpTo"`
	ErrAmbiguousNumber          string          `json:"errAmbiguousNumber"`
	WarnAmbiguousNumber         string          `json:"warnAmbiguousNumber"`
	WarnAmbiguousNumberSkipped  string          `json:"warnAmbiguousNumberSkipped"`
	UpdateCheckUpToDate         string          `json:"updateCheckUpToDate"`
	UpdateCheckAvailable        string          `json:"updateCheckAvailable"`
	UpdateCheckNoReleases       string          `json:"updateCheckNoReleases"`
	UpdateCheckDev              string          `json:"updateCheckDev"`
	ErrUpdateCheck              string          `json:"errUpdateCheck"`

	// T-0187: `ticket edit` messages. Ride the same langs/*.json documents
	// through the validation pipeline in i18n_dict_rules.go and land on the
	// shared dict; runtime access lives in i18n_edit_messages.go via getDict.
	ErrEditUnknownFlag  string `json:"errEditUnknownFlag"`
	ErrEditFieldNewline string `json:"errEditFieldNewline"`
	ErrEditAlreadyField string `json:"errEditAlreadyField"`
	ErrProjectEmpty     string `json:"errProjectEmpty"`

	// T-0189: `ticket delete` messages. Same pipeline as the edit keys:
	// loadDict unmarshals them from langs/*.json, validateDictJSON checks them
	// (i18n_dict_rules.go); runtime access lives in i18n_delete_messages.go.
	ErrDeleteOnlyOpen       string `json:"errDeleteOnlyOpen"`
	ErrDeleteAlreadyDeleted string `json:"errDeleteAlreadyDeleted"`
	ErrDeleteInvalidRef     string `json:"errDeleteInvalidRef"`
	DeletePromptFmt         string `json:"deletePromptFmt"`
	DeleteAsk               string `json:"deleteAsk"`
	DeleteRefused           string `json:"deleteRefused"`
	DeleteCancelled         string `json:"deleteCancelled"`

	// T-0189 W3: terminal/read-only refusal (set/edit/reopen on a deleted
	// ticket). Same pipeline as the delete keys.
	ErrTicketDeletedReadOnly string `json:"errTicketDeletedReadOnly"`

	// T-0192: store-wide read-only refusal (rights/mount of TICKETS_DIR).
	// No placeholders — the message names the store, not one ticket.
	ErrReadOnly string `json:"errReadOnly"`

	// T-0241: `ticket show --section/--json` modes. Same pipeline as the edit
	// and delete keys; runtime access lives in i18n_show_messages.go.
	ErrRepeatedFlagSection string `json:"errRepeatedFlagSection"`
	ErrUnknownSection      string `json:"errUnknownSection"`
	ErrFlagsConflictShow   string `json:"errFlagsConflictShow"`
	ErrShowExtraArgsModes  string `json:"errShowExtraArgsModes"`
	ErrJSONEncodeShow      string `json:"errJSONEncodeShow"`
	ErrJSONShortWriteShow  string `json:"errJSONShortWriteShow"`

	// T-0240 A2: text write path (comment / section set) messages. Same
	// pipeline as the show keys; runtime access lives in i18n_write_messages.go.
	ErrWriteOneSource          string `json:"errWriteOneSource"`
	ErrWriteSchemaConflict     string `json:"errWriteSchemaConflict"`
	ErrWriteUnknownFlag        string `json:"errWriteUnknownFlag"`
	ErrWriteFileRead           string `json:"errWriteFileRead"`
	ErrWriteStdinRead          string `json:"errWriteStdinRead"`
	ErrWriteJSONInvalid        string `json:"errWriteJSONInvalid"`
	ErrWriteJSONUnknownFields  string `json:"errWriteJSONUnknownFields"`
	ErrWriteEmptyComment       string `json:"errWriteEmptyComment"`
	ErrWritePayloadHeading     string `json:"errWritePayloadHeading"`
	ErrWriteSectionNotEditable string `json:"errWriteSectionNotEditable"`

	// T-0249: project registry messages. Same pipeline as the write keys;
	// runtime access lives in i18n_registry_messages.go.
	ErrRegistryBadVersion         string `json:"errRegistryBadVersion"`
	ErrRegistryProjectsMissing    string `json:"errRegistryProjectsMissing"`
	ErrRegistryProjectsNull       string `json:"errRegistryProjectsNull"`
	ErrRegistryProjectsNotArray   string `json:"errRegistryProjectsNotArray"`
	ErrRegistryUnknownField       string `json:"errRegistryUnknownField"`
	ErrRegistryTrailingJSON       string `json:"errRegistryTrailingJSON"`
	ErrRegistryInvalidName        string `json:"errRegistryInvalidName"`
	ErrRegistryNameNewline        string `json:"errRegistryNameNewline"`
	ErrRegistryReservedName       string `json:"errRegistryReservedName"`
	ErrRegistryDuplicateName      string `json:"errRegistryDuplicateName"`
	ErrRegistryDuplicatePath      string `json:"errRegistryDuplicatePath"`
	ErrRegistryPathRelative       string `json:"errRegistryPathRelative"`
	ErrRegistryDescriptionNewline string `json:"errRegistryDescriptionNewline"`
	ErrRegistryRead               string `json:"errRegistryRead"`
	ErrRegistryAmbiguousMatch     string `json:"errRegistryAmbiguousMatch"`
	WarnProjectStale              string `json:"warnProjectStale"`
	WarnRegistryBroken            string `json:"warnRegistryBroken"`
	ErrUserConfigDir              string `json:"errUserConfigDir"`
	ErrScopeFlagsConflict         string `json:"errScopeFlagsConflict"`
	ErrFlagRepeated               string `json:"errFlagRepeated"`
	ErrStoreNameEmpty             string `json:"errStoreNameEmpty"`
	ErrStoreNameDuplicate         string `json:"errStoreNameDuplicate"`
	ErrStoreNameUnknown           string `json:"errStoreNameUnknown"`
	ErrMultiListJSON              string `json:"errMultiListJSON"`
	WarnStoreUnavailable          string `json:"warnStoreUnavailable"`
	ErrProjectFlagGlued           string `json:"errProjectFlagGlued"`
	ErrProjectUnknown             string `json:"errProjectUnknown"`
	ErrProjectStale               string `json:"errProjectStale"`
	HdrProject                    string `json:"hdrProject"`
	HdrPath                       string `json:"hdrPath"`
	HdrExists                     string `json:"hdrExists"`
	HdrTickets                    string `json:"hdrTickets"`
	HdrStale                      string `json:"hdrStale"`
	HdrDescription                string `json:"hdrDescription"`
	HdrStore                      string `json:"hdrStore"`
	StoresLine                    string `json:"storesLine"`

	// T-0255: registry write path and audit messages. Same pipeline as the
	// registry read keys; runtime access lives in
	// i18n_registry_write_messages.go.
	ErrRegistryReasonRequired  string `json:"errRegistryReasonRequired"`
	ErrRegistryWriteFailed     string `json:"errRegistryWriteFailed"`
	ErrRegistryProjectNotFound string `json:"errRegistryProjectNotFound"`
	ErrRegistryNoFields        string `json:"errRegistryNoFields"`
	ErrRegistryNoChange        string `json:"errRegistryNoChange"`
	ErrRegistryConfigDirUnsafe string `json:"errRegistryConfigDirUnsafe"`
	MsgRegistryAdded           string `json:"msgRegistryAdded"`
	MsgRegistryUpdated         string `json:"msgRegistryUpdated"`
	MsgRegistryRemoved         string `json:"msgRegistryRemoved"`
	RegistryReasonDefault      string `json:"registryReasonDefault"`
	RegistryTimestampUnknown   string `json:"registryTimestampUnknown"`

	WarnLegacyStoreFound       string `json:"warnLegacyStoreFound"`
	StoresMigrateNothing       string `json:"storesMigrateNothing"`
	StoresMigratePlanLine      string `json:"storesMigratePlanLine"`
	StoresMigratePlanSummary   string `json:"storesMigratePlanSummary"`
	StoresMigrateConflictLine  string `json:"storesMigrateConflictLine"`
	StoresMigrateConflictAbort string `json:"storesMigrateConflictAbort"`
	StoresMigrateApplied       string `json:"storesMigrateApplied"`
	ErrMigrateLegacy           string `json:"errMigrateLegacy"`
	ErrMigrateApply            string `json:"errMigrateApply"`
	ErrMigrateConfigDirUnsafe  string `json:"errMigrateConfigDirUnsafe"`
	WarnLockRaced              string `json:"warnLockRaced"`

	ErrSearchNoTerms       string `json:"errSearchNoTerms"`
	ErrSearchStatusInvalid string `json:"errSearchStatusInvalid"`
	ErrSearchWhereInvalid  string `json:"errSearchWhereInvalid"`
	ErrSearchLimitInvalid  string `json:"errSearchLimitInvalid"`
	SearchNoMatches        string `json:"searchNoMatches"`
	SearchTruncated        string `json:"searchTruncated"`

	DbStatusPlainFmt        string `json:"dbStatusPlainFmt"`
	DbStatusMismatchFmt     string `json:"dbStatusMismatchFmt"`
	DbStatusMissingParamFmt string `json:"dbStatusMissingParamFmt"`
	DbStatusMissingRowFmt   string `json:"dbStatusMissingRowFmt"`
	DbBannerFmt             string `json:"dbBannerFmt"`
	DbSchemaVersionFmt      string `json:"dbSchemaVersionFmt"`
	DbInitializedFmt        string `json:"dbInitializedFmt"`
	DbUnknownSubcommandFmt  string `json:"dbUnknownSubcommandFmt"`
	DbEnvInvalidFmt         string `json:"dbEnvInvalidFmt"`
	DbStatusLabelNotSet     string `json:"dbStatusLabelNotSet"`
	DbPingOK                string `json:"dbPingOK"`
	DbLabelNotWritable      string `json:"dbLabelNotWritable"`
	DbMigrateNeedsOwner     string `json:"dbMigrateNeedsOwner"`
	DbPrincipalMissing      string `json:"dbPrincipalMissing"`
	DbModeNotImplemented    string `json:"dbModeNotImplemented"`
	DbNoSubcommand          string `json:"dbNoSubcommand"`
	DbUsage                 string `json:"dbUsage"`
	DbConfigError           string `json:"dbConfigError"`
	DbInitProdRefused       string `json:"dbInitProdRefused"`
	DbInitNeedsReset        string `json:"dbInitNeedsReset"`
}

// loadDict parses JSON data into a dict, with validation.
func loadDict(data []byte) (*dict, error) {
	var dj dictJSON
	if err := json.Unmarshal(data, &dj); err != nil {
		return nil, err
	}

	headers, err := validateDictJSON(dj)
	if err != nil {
		return nil, err
	}

	return dictFromJSON(dj, headers), nil
}
