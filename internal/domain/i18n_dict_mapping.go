package domain

// T-0255: the dictJSON -> dict projection, split out of i18n_dict.go so
// both files stay inside the 300-line budget. It is a pure field copy:
// every key of the strict DTO lands on the runtime dictionary under the
// same name, so a dropped line is a compile error, never a silent empty
// message.

// dictFromJSON projects one validated DTO onto the runtime dictionary.
// headers is the section-header array validateDictJSON returned.
func dictFromJSON(dj dictJSON, headers [5]string) *dict {
	d := &dict{
		headers:                     headers,
		statusFmt:                   dj.StatusFmt,
		priorityFmt:                 dj.PriorityFmt,
		projectFmt:                  dj.ProjectFmt,
		toolFmt:                     dj.ToolFmt,
		createdFmt:                  dj.CreatedFmt,
		detailsStub:                 dj.DetailsStub,
		detailsFormat:               dj.DetailsFormat,
		userCommentsStub:            dj.UserCommentsStub,
		journalCreation:             dj.JournalCreation,
		journalTransition:           dj.JournalTransition,
		journalArchive:              dj.JournalArchive,
		warnNewProject:              dj.WarnNewProject,
		noTickets:                   dj.NoTickets,
		errTitleCTL:                 dj.ErrTitleCTL,
		errJournalNewline:           dj.ErrJournalNewline,
		errTicketArgNonNumeric:      dj.ErrTicketArgNonNumeric,
		errUnknownFlag:              dj.ErrUnknownFlag,
		errNoClosedTicketsToArchive: dj.ErrNoClosedTicketsToArchive,
		errAlreadyArchived:          dj.ErrAlreadyArchived,
		errArchiveOnlyDoneClosed:    dj.ErrArchiveOnlyDoneClosed,
		errFileAlreadyExists:        dj.ErrFileAlreadyExists,
		msgInitialized:              dj.MsgInitialized,
		errInitError:                dj.ErrInitError,
		errConflict:                 dj.ErrConflict,
		errFlagPRequiresValue:       dj.ErrFlagPRequiresValue,
		errFlagPRequiresNonEmpty:    dj.ErrFlagPRequiresNonEmpty,
		errRepeatedFlagJson:         dj.ErrRepeatedFlagJson,
		errUnknownFlagList:          dj.ErrUnknownFlagList,
		errListOneArgMax:            dj.ErrListOneArgMax,
		errListFilterInvalid:        dj.ErrListFilterInvalid,
		errTitleStartsWithDash:      dj.ErrTitleStartsWithDash,
		errTitleEmpty:               dj.ErrTitleEmpty,
		errTypeInvalid:              dj.ErrTypeInvalid,
		errPriorityInvalid:          dj.ErrPriorityInvalid,
		warnTicketsSavedTo:          dj.WarnTicketsSavedTo,
		errUnknownArgument:          dj.ErrUnknownArgument,
		errFlagRequiresValue:        dj.ErrFlagRequiresValue,
		errStatusInvalid:            dj.ErrStatusInvalid,
		errTicketAlreadyStatus:      dj.ErrTicketAlreadyStatus,
		errDetailsAtBare:            dj.ErrDetailsAtBare,
		errDetailsFileRead:          dj.ErrDetailsFileRead,
		errDetailsStdinRead:         dj.ErrDetailsStdinRead,
		warnExtraArgsIgnored:        dj.WarnExtraArgsIgnored,
		errTicketNotFound:           dj.ErrTicketNotFound,
		hintUseList:                 dj.HintUseList,
		hintNumbersStartAtOne:       dj.HintNumbersStartAtOne,
		hintStoreEmpty:              dj.HintStoreEmpty,
		hintNumbersUpTo:             dj.HintNumbersUpTo,
		errAmbiguousNumber:          dj.ErrAmbiguousNumber,
	}
	applyDictCommandMessages(d, dj)
	applyDictRegistryMessages(d, dj)
	applyDictDBMessages(d, dj)
	return d
}

func applyDictDBMessages(d *dict, dj dictJSON) {
	d.dbStatusPlainFmt = dj.DbStatusPlainFmt
	d.dbStatusMismatchFmt = dj.DbStatusMismatchFmt
	d.dbStatusMissingParamFmt = dj.DbStatusMissingParamFmt
	d.dbStatusMissingRowFmt = dj.DbStatusMissingRowFmt
	d.dbBannerFmt = dj.DbBannerFmt
	d.dbSchemaVersionFmt = dj.DbSchemaVersionFmt
	d.dbInitializedFmt = dj.DbInitializedFmt
	d.dbUnknownSubcommandFmt = dj.DbUnknownSubcommandFmt
	d.dbEnvInvalidFmt = dj.DbEnvInvalidFmt
	d.dbStatusLabelNotSet = dj.DbStatusLabelNotSet
	d.dbPingOK = dj.DbPingOK
	d.dbLabelNotWritable = dj.DbLabelNotWritable
	d.dbMigrateNeedsOwner = dj.DbMigrateNeedsOwner
	d.dbPrincipalMissing = dj.DbPrincipalMissing
	d.dbModeNotImplemented = dj.DbModeNotImplemented
	d.dbNoSubcommand = dj.DbNoSubcommand
	d.dbUsage = dj.DbUsage
	d.dbConfigError = dj.DbConfigError
	d.dbInitProdRefused = dj.DbInitProdRefused
	d.dbInitNeedsReset = dj.DbInitNeedsReset
}

// WHY: T-0006 — the projection is an explicit field copy split across
// helpers to keep each function inside the function-size gate;
// TestDictFromJSONCoversEveryDictField pins that every dict field is
// copied by name from its dictJSON counterpart.
func applyDictCommandMessages(d *dict, dj dictJSON) {
	d.warnAmbiguousNumber = dj.WarnAmbiguousNumber
	d.warnAmbiguousNumberSkipped = dj.WarnAmbiguousNumberSkipped
	d.updateCheckUpToDate = dj.UpdateCheckUpToDate
	d.updateCheckAvailable = dj.UpdateCheckAvailable
	d.updateCheckNoReleases = dj.UpdateCheckNoReleases
	d.updateCheckDev = dj.UpdateCheckDev
	d.errUpdateCheck = dj.ErrUpdateCheck
	d.errEditUnknownFlag = dj.ErrEditUnknownFlag
	d.errEditFieldNewline = dj.ErrEditFieldNewline
	d.errEditAlreadyField = dj.ErrEditAlreadyField
	d.errProjectEmpty = dj.ErrProjectEmpty
	d.errDeleteOnlyOpen = dj.ErrDeleteOnlyOpen
	d.errDeleteAlreadyDeleted = dj.ErrDeleteAlreadyDeleted
	d.errDeleteInvalidRef = dj.ErrDeleteInvalidRef
	d.deletePromptFmt = dj.DeletePromptFmt
	d.deleteAsk = dj.DeleteAsk
	d.deleteRefused = dj.DeleteRefused
	d.deleteCancelled = dj.DeleteCancelled
	d.errTicketDeletedReadOnly = dj.ErrTicketDeletedReadOnly
	d.errReadOnly = dj.ErrReadOnly
	d.errRepeatedFlagSection = dj.ErrRepeatedFlagSection
	d.errUnknownSection = dj.ErrUnknownSection
	d.errFlagsConflictShow = dj.ErrFlagsConflictShow
	d.errShowExtraArgsModes = dj.ErrShowExtraArgsModes
	d.errJSONEncodeShow = dj.ErrJSONEncodeShow
	d.errJSONShortWriteShow = dj.ErrJSONShortWriteShow
	d.errWriteOneSource = dj.ErrWriteOneSource
	d.errWriteSchemaConflict = dj.ErrWriteSchemaConflict
	d.errWriteUnknownFlag = dj.ErrWriteUnknownFlag
	d.errWriteFileRead = dj.ErrWriteFileRead
	d.errWriteStdinRead = dj.ErrWriteStdinRead
	d.errWriteJSONInvalid = dj.ErrWriteJSONInvalid
	d.errWriteJSONUnknownFields = dj.ErrWriteJSONUnknownFields
	d.errWriteEmptyComment = dj.ErrWriteEmptyComment
	d.errWritePayloadHeading = dj.ErrWritePayloadHeading
	d.errWriteSectionNotEditable = dj.ErrWriteSectionNotEditable
	d.errRegistryBadVersion = dj.ErrRegistryBadVersion
	d.errRegistryProjectsMissing = dj.ErrRegistryProjectsMissing
	d.errRegistryProjectsNull = dj.ErrRegistryProjectsNull
	d.errRegistryProjectsNotArray = dj.ErrRegistryProjectsNotArray
	d.errRegistryUnknownField = dj.ErrRegistryUnknownField
	d.errRegistryTrailingJSON = dj.ErrRegistryTrailingJSON
	d.errRegistryInvalidName = dj.ErrRegistryInvalidName
	d.errRegistryNameNewline = dj.ErrRegistryNameNewline
	d.errRegistryReservedName = dj.ErrRegistryReservedName
	d.errRegistryDuplicateName = dj.ErrRegistryDuplicateName
	d.errRegistryDuplicatePath = dj.ErrRegistryDuplicatePath
	d.errRegistryPathRelative = dj.ErrRegistryPathRelative
	d.errRegistryDescriptionNewline = dj.ErrRegistryDescriptionNewline
	d.errRegistryRead = dj.ErrRegistryRead
}

// WHY: T-0006 — same projection rule as applyDictCommandMessages: an
// explicit field copy, split only to stay inside the function-size gate.
func applyDictRegistryMessages(d *dict, dj dictJSON) {
	d.errRegistryAmbiguousMatch = dj.ErrRegistryAmbiguousMatch
	d.warnProjectStale = dj.WarnProjectStale
	d.warnRegistryBroken = dj.WarnRegistryBroken
	d.errUserConfigDir = dj.ErrUserConfigDir
	d.errScopeFlagsConflict = dj.ErrScopeFlagsConflict
	d.errFlagRepeated = dj.ErrFlagRepeated
	d.errStoreNameEmpty = dj.ErrStoreNameEmpty
	d.errStoreNameDuplicate = dj.ErrStoreNameDuplicate
	d.errStoreNameUnknown = dj.ErrStoreNameUnknown
	d.errMultiListJSON = dj.ErrMultiListJSON
	d.warnStoreUnavailable = dj.WarnStoreUnavailable
	d.errProjectFlagGlued = dj.ErrProjectFlagGlued
	d.errProjectUnknown = dj.ErrProjectUnknown
	d.errProjectStale = dj.ErrProjectStale
	d.hdrProject = dj.HdrProject
	d.hdrPath = dj.HdrPath
	d.hdrExists = dj.HdrExists
	d.hdrTickets = dj.HdrTickets
	d.hdrStale = dj.HdrStale
	d.hdrDescription = dj.HdrDescription
	d.hdrStore = dj.HdrStore
	d.storesLine = dj.StoresLine
	d.errRegistryReasonRequired = dj.ErrRegistryReasonRequired
	d.errRegistryWriteFailed = dj.ErrRegistryWriteFailed
	d.errRegistryProjectNotFound = dj.ErrRegistryProjectNotFound
	d.errRegistryNoFields = dj.ErrRegistryNoFields
	d.errRegistryNoChange = dj.ErrRegistryNoChange
	d.errRegistryConfigDirUnsafe = dj.ErrRegistryConfigDirUnsafe
	d.msgRegistryAdded = dj.MsgRegistryAdded
	d.msgRegistryUpdated = dj.MsgRegistryUpdated
	d.msgRegistryRemoved = dj.MsgRegistryRemoved
	d.registryReasonDefault = dj.RegistryReasonDefault
	d.registryTimestampUnknown = dj.RegistryTimestampUnknown
	d.warnLegacyStoreFound = dj.WarnLegacyStoreFound
	d.storesMigrateNothing = dj.StoresMigrateNothing
	d.storesMigratePlanLine = dj.StoresMigratePlanLine
	d.storesMigratePlanSummary = dj.StoresMigratePlanSummary
	d.storesMigrateConflictLine = dj.StoresMigrateConflictLine
	d.storesMigrateConflictAbort = dj.StoresMigrateConflictAbort
	d.storesMigrateApplied = dj.StoresMigrateApplied
	d.errMigrateLegacy = dj.ErrMigrateLegacy
	d.errMigrateApply = dj.ErrMigrateApply
	d.errMigrateConfigDirUnsafe = dj.ErrMigrateConfigDirUnsafe
	d.warnLockRaced = dj.WarnLockRaced
	d.errSearchNoTerms = dj.ErrSearchNoTerms
	d.errSearchStatusInvalid = dj.ErrSearchStatusInvalid
	d.errSearchWhereInvalid = dj.ErrSearchWhereInvalid
	d.errSearchLimitInvalid = dj.ErrSearchLimitInvalid
	d.searchNoMatches = dj.SearchNoMatches
	d.searchTruncated = dj.SearchTruncated
}
