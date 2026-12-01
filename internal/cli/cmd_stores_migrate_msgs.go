package cli

// T-0256: every human-readable result of `ticket stores migrate` and of the
// legacy-store hint. The strings themselves live on the shared dictionary
// (domain/i18n_migrate_messages.go); this file owns the stage and action
// tokens they are filled with, so a typo in a stage name cannot drift between
// the message and the code that reports it.

import (
	"fmt"
	"io"
	"strconv"

	"ticket/internal/domain"
)

// Stages named in a failure report (the first %s of errMigrateApply). They are
// technical tokens, like the tier labels of `ticket stores`, not localized
// prose.
const (
	stageConfig  = "config"
	stageScan    = "scan"
	stagePrepare = "prepare"
	stageLock    = "lock"
	stagePublish = "publish"
	stageVerify  = "verify"
	stageBackup  = "backup"
	// stagePostCommit is the failure of a run whose commit rename already
	// happened: the migration is applied, so it must not read as "nothing
	// changed" (the detail names the backup and the fix).
	stagePostCommit = "post-commit"
)

// Action tokens of a dry-run plan row (the second %s of
// storesMigratePlanLine). The stores inventory already prints unlocalized
// yes/no columns, so the plan rows stay machine-readable too.
const (
	actionPublish = "new"
	actionPresent = "present"
)

// printMigratePlanLines renders one row per transferable file: the action the
// run would take for it.
func printMigratePlanLines(lang domain.Lang, plan migratePlan, stdout io.Writer) {
	for _, f := range plan.publish {
		fmt.Fprintln(stdout, domain.StoresMigratePlanLine(lang, f.rel, actionPublish))
	}
	for _, f := range plan.present {
		fmt.Fprintln(stdout, domain.StoresMigratePlanLine(lang, f.rel, actionPresent))
	}
}

// printMigrateConflicts names every conflicting file, then the all-or-nothing
// abort: the target store holds other bytes under that name, so rewriting it
// would destroy a ticket the legacy store does not own.
func printMigrateConflicts(lang domain.Lang, names []string, stderr io.Writer) {
	for _, name := range names {
		fmt.Fprintln(stderr, domain.StoresMigrateConflictLine(lang, name))
	}
	fmt.Fprintln(stderr, domain.StoresMigrateConflictAbort(lang, strconv.Itoa(len(names))))
}

// migrateFail reports one failed stage and returns the exit code of a failure:
// the localized line naming the stage and the underlying detail.
func migrateFail(lang domain.Lang, stderr io.Writer, stage, detail string) int {
	fmt.Fprintln(stderr, domain.ErrMigrateApply(lang, stage, detail))
	return exitError
}
