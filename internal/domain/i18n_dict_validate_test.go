package domain

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// validDict returns the embedded English dictionary decoded into dictJSON.
// It is the shared baseline for all validateDictJSON characterization tests.
func validDict(t *testing.T) dictJSON {
	t.Helper()
	raw, err := langsFS.ReadFile("langs/en.json")
	if err != nil {
		t.Fatalf("read embedded en.json: %v", err)
	}
	var dj dictJSON
	if err := json.Unmarshal(raw, &dj); err != nil {
		t.Fatalf("unmarshal embedded en.json: %v", err)
	}
	return dj
}

// stringFieldSetters maps every json key of a string field in dictJSON to a
// pointer into dj. It is the single source of truth for "exactly one field
// broken" test cases; the reflect test below guards its completeness.
func stringFieldSetters(dj *dictJSON) map[string]*string {
	setters := make(map[string]*string, 169)
	for _, part := range []map[string]*string{
		stringFieldSettersPart1(dj),
		stringFieldSettersPart2(dj),
		stringFieldSettersPart3(dj),
		stringFieldSettersPart4(dj),
		stringFieldSettersPart5(dj),
	} {
		for key, field := range part {
			setters[key] = field
		}
	}
	return setters
}

func stringFieldSettersPart1(dj *dictJSON) map[string]*string {
	return map[string]*string{
		"statusFmt":                   &dj.StatusFmt,
		"priorityFmt":                 &dj.PriorityFmt,
		"projectFmt":                  &dj.ProjectFmt,
		"toolFmt":                     &dj.ToolFmt,
		"createdFmt":                  &dj.CreatedFmt,
		"detailsStub":                 &dj.DetailsStub,
		"detailsFormat":               &dj.DetailsFormat,
		"userCommentsStub":            &dj.UserCommentsStub,
		"journalCreation":             &dj.JournalCreation,
		"journalTransition":           &dj.JournalTransition,
		"journalArchive":              &dj.JournalArchive,
		"warnNewProject":              &dj.WarnNewProject,
		"noTickets":                   &dj.NoTickets,
		"errTitleCTL":                 &dj.ErrTitleCTL,
		"errJournalNewline":           &dj.ErrJournalNewline,
		"errTicketArgNonNumeric":      &dj.ErrTicketArgNonNumeric,
		"errUnknownFlag":              &dj.ErrUnknownFlag,
		"errNoClosedTicketsToArchive": &dj.ErrNoClosedTicketsToArchive,
		"errAlreadyArchived":          &dj.ErrAlreadyArchived,
		"errArchiveOnlyDoneClosed":    &dj.ErrArchiveOnlyDoneClosed,
		"errFileAlreadyExists":        &dj.ErrFileAlreadyExists,
		"msgInitialized":              &dj.MsgInitialized,
		"errInitError":                &dj.ErrInitError,
		"errConflict":                 &dj.ErrConflict,
		"errFlagPRequiresValue":       &dj.ErrFlagPRequiresValue,
		"errFlagPRequiresNonEmpty":    &dj.ErrFlagPRequiresNonEmpty,
		"errRepeatedFlagJson":         &dj.ErrRepeatedFlagJson,
		"errUnknownFlagList":          &dj.ErrUnknownFlagList,
		"errListOneArgMax":            &dj.ErrListOneArgMax,
		"errListFilterInvalid":        &dj.ErrListFilterInvalid,
		"errTitleStartsWithDash":      &dj.ErrTitleStartsWithDash,
		"errTitleEmpty":               &dj.ErrTitleEmpty,
		"errTypeInvalid":              &dj.ErrTypeInvalid,
		"errPriorityInvalid":          &dj.ErrPriorityInvalid,
		"warnTicketsSavedTo":          &dj.WarnTicketsSavedTo,
		"errUnknownArgument":          &dj.ErrUnknownArgument,
		"errFlagRequiresValue":        &dj.ErrFlagRequiresValue,
		"errStatusInvalid":            &dj.ErrStatusInvalid,
	}
}

func stringFieldSettersPart2(dj *dictJSON) map[string]*string {
	return map[string]*string{
		"errTicketAlreadyStatus":     &dj.ErrTicketAlreadyStatus,
		"errDetailsAtBare":           &dj.ErrDetailsAtBare,
		"errDetailsFileRead":         &dj.ErrDetailsFileRead,
		"errDetailsStdinRead":        &dj.ErrDetailsStdinRead,
		"warnExtraArgsIgnored":       &dj.WarnExtraArgsIgnored,
		"errTicketNotFound":          &dj.ErrTicketNotFound,
		"hintUseList":                &dj.HintUseList,
		"hintNumbersStartAtOne":      &dj.HintNumbersStartAtOne,
		"hintStoreEmpty":             &dj.HintStoreEmpty,
		"hintNumbersUpTo":            &dj.HintNumbersUpTo,
		"errAmbiguousNumber":         &dj.ErrAmbiguousNumber,
		"warnAmbiguousNumber":        &dj.WarnAmbiguousNumber,
		"warnAmbiguousNumberSkipped": &dj.WarnAmbiguousNumberSkipped,
		"updateCheckUpToDate":        &dj.UpdateCheckUpToDate,
		"updateCheckAvailable":       &dj.UpdateCheckAvailable,
		"updateCheckNoReleases":      &dj.UpdateCheckNoReleases,
		"updateCheckDev":             &dj.UpdateCheckDev,
		"errUpdateCheck":             &dj.ErrUpdateCheck,
		"errEditUnknownFlag":         &dj.ErrEditUnknownFlag,
		"errEditFieldNewline":        &dj.ErrEditFieldNewline,
		"errEditAlreadyField":        &dj.ErrEditAlreadyField,
		"errProjectEmpty":            &dj.ErrProjectEmpty,
		"errDeleteOnlyOpen":          &dj.ErrDeleteOnlyOpen,
		"errDeleteAlreadyDeleted":    &dj.ErrDeleteAlreadyDeleted,
		"errDeleteInvalidRef":        &dj.ErrDeleteInvalidRef,
		"deletePromptFmt":            &dj.DeletePromptFmt,
		"deleteAsk":                  &dj.DeleteAsk,
		"deleteRefused":              &dj.DeleteRefused,
		"deleteCancelled":            &dj.DeleteCancelled,
		"errTicketDeletedReadOnly":   &dj.ErrTicketDeletedReadOnly,
		"errReadOnly":                &dj.ErrReadOnly,
		"errRepeatedFlagSection":     &dj.ErrRepeatedFlagSection,
		"errUnknownSection":          &dj.ErrUnknownSection,
		"errFlagsConflictShow":       &dj.ErrFlagsConflictShow,
		"errShowExtraArgsModes":      &dj.ErrShowExtraArgsModes,
		"errJSONEncodeShow":          &dj.ErrJSONEncodeShow,
		"errJSONShortWriteShow":      &dj.ErrJSONShortWriteShow,
		"errWriteOneSource":          &dj.ErrWriteOneSource,
	}
}

func stringFieldSettersPart3(dj *dictJSON) map[string]*string {
	return map[string]*string{
		"errWriteSchemaConflict":        &dj.ErrWriteSchemaConflict,
		"errWriteUnknownFlag":           &dj.ErrWriteUnknownFlag,
		"errWriteFileRead":              &dj.ErrWriteFileRead,
		"errWriteStdinRead":             &dj.ErrWriteStdinRead,
		"errWriteJSONInvalid":           &dj.ErrWriteJSONInvalid,
		"errWriteJSONUnknownFields":     &dj.ErrWriteJSONUnknownFields,
		"errWriteEmptyComment":          &dj.ErrWriteEmptyComment,
		"errWritePayloadHeading":        &dj.ErrWritePayloadHeading,
		"errWriteSectionNotEditable":    &dj.ErrWriteSectionNotEditable,
		"errRegistryBadVersion":         &dj.ErrRegistryBadVersion,
		"errRegistryProjectsMissing":    &dj.ErrRegistryProjectsMissing,
		"errRegistryProjectsNull":       &dj.ErrRegistryProjectsNull,
		"errRegistryProjectsNotArray":   &dj.ErrRegistryProjectsNotArray,
		"errRegistryUnknownField":       &dj.ErrRegistryUnknownField,
		"errRegistryTrailingJSON":       &dj.ErrRegistryTrailingJSON,
		"errRegistryInvalidName":        &dj.ErrRegistryInvalidName,
		"errRegistryNameNewline":        &dj.ErrRegistryNameNewline,
		"errRegistryReservedName":       &dj.ErrRegistryReservedName,
		"errRegistryDuplicateName":      &dj.ErrRegistryDuplicateName,
		"errRegistryDuplicatePath":      &dj.ErrRegistryDuplicatePath,
		"errRegistryPathRelative":       &dj.ErrRegistryPathRelative,
		"errRegistryDescriptionNewline": &dj.ErrRegistryDescriptionNewline,
		"errRegistryRead":               &dj.ErrRegistryRead,
		"errRegistryAmbiguousMatch":     &dj.ErrRegistryAmbiguousMatch,
		"warnProjectStale":              &dj.WarnProjectStale,
		"warnRegistryBroken":            &dj.WarnRegistryBroken,
		"errUserConfigDir":              &dj.ErrUserConfigDir,
		"errScopeFlagsConflict":         &dj.ErrScopeFlagsConflict,
		"errFlagRepeated":               &dj.ErrFlagRepeated,
		"errStoreNameEmpty":             &dj.ErrStoreNameEmpty,
		"errStoreNameDuplicate":         &dj.ErrStoreNameDuplicate,
		"errStoreNameUnknown":           &dj.ErrStoreNameUnknown,
		"errMultiListJSON":              &dj.ErrMultiListJSON,
		"warnStoreUnavailable":          &dj.WarnStoreUnavailable,
		"errProjectFlagGlued":           &dj.ErrProjectFlagGlued,
		"errProjectUnknown":             &dj.ErrProjectUnknown,
		"errProjectStale":               &dj.ErrProjectStale,
	}
}

func stringFieldSettersPart4(dj *dictJSON) map[string]*string {
	return map[string]*string{
		"hdrProject":                 &dj.HdrProject,
		"hdrPath":                    &dj.HdrPath,
		"hdrExists":                  &dj.HdrExists,
		"hdrTickets":                 &dj.HdrTickets,
		"hdrStale":                   &dj.HdrStale,
		"hdrDescription":             &dj.HdrDescription,
		"hdrStore":                   &dj.HdrStore,
		"storesLine":                 &dj.StoresLine,
		"errRegistryReasonRequired":  &dj.ErrRegistryReasonRequired,
		"errRegistryWriteFailed":     &dj.ErrRegistryWriteFailed,
		"errRegistryProjectNotFound": &dj.ErrRegistryProjectNotFound,
		"errRegistryNoFields":        &dj.ErrRegistryNoFields,
		"errRegistryNoChange":        &dj.ErrRegistryNoChange,
		"errRegistryConfigDirUnsafe": &dj.ErrRegistryConfigDirUnsafe,
		"msgRegistryAdded":           &dj.MsgRegistryAdded,
		"msgRegistryUpdated":         &dj.MsgRegistryUpdated,
		"msgRegistryRemoved":         &dj.MsgRegistryRemoved,
		"registryReasonDefault":      &dj.RegistryReasonDefault,
		"registryTimestampUnknown":   &dj.RegistryTimestampUnknown,
		"warnLegacyStoreFound":       &dj.WarnLegacyStoreFound,
		"storesMigrateNothing":       &dj.StoresMigrateNothing,
		"storesMigratePlanLine":      &dj.StoresMigratePlanLine,
		"storesMigratePlanSummary":   &dj.StoresMigratePlanSummary,
		"storesMigrateConflictLine":  &dj.StoresMigrateConflictLine,
		"storesMigrateConflictAbort": &dj.StoresMigrateConflictAbort,
		"storesMigrateApplied":       &dj.StoresMigrateApplied,
		"errMigrateLegacy":           &dj.ErrMigrateLegacy,
		"errMigrateApply":            &dj.ErrMigrateApply,
		"errMigrateConfigDirUnsafe":  &dj.ErrMigrateConfigDirUnsafe,
		"warnLockRaced":              &dj.WarnLockRaced,
		"errSearchNoTerms":           &dj.ErrSearchNoTerms,
		"errSearchStatusInvalid":     &dj.ErrSearchStatusInvalid,
		"errSearchWhereInvalid":      &dj.ErrSearchWhereInvalid,
		"errSearchLimitInvalid":      &dj.ErrSearchLimitInvalid,
		"searchNoMatches":            &dj.SearchNoMatches,
		"searchTruncated":            &dj.SearchTruncated,
	}
}

func stringFieldSettersPart5(dj *dictJSON) map[string]*string {
	return map[string]*string{
		"dbStatusPlainFmt":        &dj.DbStatusPlainFmt,
		"dbStatusMismatchFmt":     &dj.DbStatusMismatchFmt,
		"dbStatusMissingParamFmt": &dj.DbStatusMissingParamFmt,
		"dbStatusMissingRowFmt":   &dj.DbStatusMissingRowFmt,
		"dbBannerFmt":             &dj.DbBannerFmt,
		"dbSchemaVersionFmt":      &dj.DbSchemaVersionFmt,
		"dbInitializedFmt":        &dj.DbInitializedFmt,
		"dbUnknownSubcommandFmt":  &dj.DbUnknownSubcommandFmt,
		"dbEnvInvalidFmt":         &dj.DbEnvInvalidFmt,
		"dbStatusLabelNotSet":     &dj.DbStatusLabelNotSet,
		"dbPingOK":                &dj.DbPingOK,
		"dbLabelNotWritable":      &dj.DbLabelNotWritable,
		"dbMigrateNeedsOwner":     &dj.DbMigrateNeedsOwner,
		"dbPrincipalMissing":      &dj.DbPrincipalMissing,
		"dbModeNotImplemented":    &dj.DbModeNotImplemented,
		"dbNoSubcommand":          &dj.DbNoSubcommand,
		"dbUsage":                 &dj.DbUsage,
		"dbConfigError":           &dj.DbConfigError,
		"dbInitProdRefused":       &dj.DbInitProdRefused,
		"dbInitNeedsReset":        &dj.DbInitNeedsReset,
	}
}

// TestValidateDictStringFieldsCovered guards the setter table: dictJSON must
// have exactly 168 string fields, every one covered by stringFieldSetters,
// and each setter must point at the struct field carrying the same json tag.
// A newly added string field without a test case fails here.
func TestValidateDictStringFieldsCovered(t *testing.T) {
	dj := validDict(t)
	setters := stringFieldSetters(&dj)

	typ := reflect.TypeFor[dictJSON]()
	val := reflect.ValueOf(&dj).Elem()

	stringFields := 0
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		if field.Type.Kind() != reflect.String {
			continue
		}
		stringFields++
		tag := field.Tag.Get("json")
		sp, ok := setters[tag]
		if !ok {
			t.Errorf("string field %s (json %q) has no setter entry", field.Name, tag)
			continue
		}
		const sentinel = "\x00coverage-probe"
		*sp = sentinel
		if got := val.Field(i).String(); got != sentinel {
			t.Errorf("setter for json %q points at wrong field (json tag mismatch)", tag)
		}
		*sp = ""
	}
	if stringFields != 169 {
		t.Errorf("dictJSON: expected 169 string fields, got %d", stringFields)
	}
	if len(setters) != stringFields {
		t.Errorf("setter table: expected %d entries, got %d", stringFields, len(setters))
	}
}

// TestValidateDictBaseline pins the happy path: the embedded en.json passes
// validation and returns its five section headers.
func TestValidateDictBaseline(t *testing.T) {
	headers, err := validateDictJSON(validDict(t))
	if err != nil {
		t.Fatalf("validateDictJSON(valid en.json): unexpected error: %v", err)
	}
	want := [5]string{"## Summary", "## Details", "## User comments", "## Comments", "## Journal"}
	if headers != want {
		t.Errorf("headers: got %q, want %q", headers, want)
	}
}

// TestValidateDictHeaders covers the headers block: invalid JSON, wrong
// element count, and an empty element.
func TestValidateDictHeaders(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantErr string
	}{
		{"invalid JSON", "[", ""},
		{"four elements", `["a","b","c","d"]`, "headers: expected 5 elements, got 4"},
		{"six elements", `["a","b","c","d","e","f"]`, "headers: expected 5 elements, got 6"},
		{"empty element", `["a","","c","d","e"]`, "headers[1]: empty string not allowed"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dj := validDict(t)
			dj.Headers = json.RawMessage(tc.raw)

			_, err := validateDictJSON(dj)
			if err == nil {
				t.Fatalf("validateDictJSON: expected error, got nil")
			}
			if tc.wantErr == "" {
				if !strings.HasPrefix(err.Error(), "headers: ") {
					t.Errorf("error prefix: got %q, want prefix %q", err.Error(), "headers: ")
				}
				if _, ok := errors.AsType[*json.SyntaxError](err); !ok {
					t.Errorf("errors.As: expected *json.SyntaxError, got %T", err)
				}
				return
			}
			if err.Error() != tc.wantErr {
				t.Errorf("error: got %q, want %q", err.Error(), tc.wantErr)
			}
		})
	}
}

// TestValidateDictEmptyFields nulls exactly one string field at a time and
// expects the "<jsonKey>: empty" error for it.
func TestValidateDictEmptyFields(t *testing.T) {
	probe := stringFieldSetters(&dictJSON{})
	if len(probe) != 169 {
		t.Fatalf("setter table: expected 169 entries, got %d", len(probe))
	}
	for key := range probe {
		t.Run(key, func(t *testing.T) {
			dj := validDict(t)
			*stringFieldSetters(&dj)[key] = ""

			_, err := validateDictJSON(dj)
			if err == nil {
				t.Fatalf("validateDictJSON: expected error, got nil")
			}
			want := key + ": empty"
			if err.Error() != want {
				t.Errorf("error: got %q, want %q", err.Error(), want)
			}
		})
	}
}

func TestDBDictRulesAppendedAfterBase(t *testing.T) {
	const baseRules = 278
	if len(dbDictRules) != 41 || len(dictValidationRules) != baseRules+len(dbDictRules) {
		t.Fatalf("rules count: dbDictRules=%d, total=%d; want 41 and %d", len(dbDictRules), len(dictValidationRules), baseRules+41)
	}
	dj := dictJSONWithFieldNames()
	newFields := make(map[string]bool, len(dbDictRules))
	for i, rule := range dbDictRules {
		got, want := dictValidationRules[baseRules+i], rule
		if got.value(dj) != want.value(dj) {
			t.Errorf("rule %d value: got %q, want %q", baseRules+i, got.value(dj), want.value(dj))
		}
		for _, probe := range []string{"", "plain text", "%s %s %s"} {
			gotErr, wantErr := got.check(probe), want.check(probe)
			if (gotErr == nil) != (wantErr == nil) || (gotErr != nil && gotErr.Error() != wantErr.Error()) {
				t.Errorf("rule %d check(%q): got %v, want %v", baseRules+i, probe, gotErr, wantErr)
			}
		}
		newFields[got.value(dj)] = true
	}
	for i := 0; i < baseRules; i++ {
		if newFields[dictValidationRules[i].value(dj)] {
			t.Fatalf("base rule %d reads a new db field %q", i, dictValidationRules[i].value(dj))
		}
	}
}
