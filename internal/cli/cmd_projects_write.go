package cli

// T-0255: the registry write subcommands `ticket projects add|edit|remove`
// (plan C3/LOCK L1). Every mutation goes through paths.SaveRegistry, which
// runs one locked read-modify-write cycle ending in an atomic replace, so a
// refused or failed command never touches the registry bytes. Exit codes:
// 0 on success, 1 for every refusal (usage, validation, broken registry,
// unknown project, no change, write failure) — the 0/1/2/3 contract is
// unchanged.

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"ticket/internal/domain"
	"ticket/internal/paths"
)

// The registry write subcommand names, exactly the tokens accepted after
// `ticket projects`. `ticket projects` without arguments stays the read-only
// inventory and `ticket stores` is not affected at all.
const (
	projectsAdd    = "add"
	projectsEdit   = "edit"
	projectsRemove = "remove"
)

// errProjectsNotFound signals a name no registry entry carries; it is
// raised inside the mutate callback and rendered as the localized
// "no such project" refusal.
var errProjectsNotFound = errors.New("cli: project not found")

// isProjectsSubcommand reports whether name is one of the registry write
// subcommands. Every other token after `projects` is a usage error, so a
// typo is refused instead of being read as an argument.
func isProjectsSubcommand(name string) bool {
	switch name {
	case projectsAdd, projectsEdit, projectsRemove:
		return true
	}
	return false
}

// projectsFlags is the parsed flag set of one write subcommand. A nil
// pointer means "flag not given": an empty value given explicitly stays
// distinct from an absent flag (an edit to an empty description is legal).
type projectsFlags struct {
	path        *string
	description *string
	reason      *string
}

// cmdProjectsWrite dispatches one registry write subcommand: parse the
// flags, enforce the contract (positional count, --reason, edit fields) and
// let the sub handler mutate the registry. Usage refusals print to stderr
// and return exitError before any file I/O.
func cmdProjectsWrite(lang domain.Lang, sub string, args []string, stdout, stderr io.Writer) int {
	// Subcommand help interception (the cli.go precedent): -h/--help as the
	// FIRST token after the subcommand is never a valid positional, so print
	// usage and exit 0. Only the first token is checked: a flag value may
	// legitimately read "--help".
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		return printUsage(stdout, stderr, lang)
	}
	flags, pos, ok := parseProjectsFlags(sub, args, lang, stderr)
	if !ok {
		return exitError
	}
	if !projectsArity(sub, pos, lang, stdout, stderr) {
		return exitError
	}
	reason, ok := projectsReason(lang, sub, flags, stderr)
	if !ok {
		return exitError
	}
	switch sub {
	case projectsAdd:
		return projectsAddRun(lang, pos[0], pos[1], flags, reason, stdout, stderr)
	case projectsEdit:
		return projectsEditRun(lang, pos[0], flags, reason, stdout, stderr)
	}
	return projectsRemoveRun(lang, pos[0], reason, stdout, stderr)
}

// projectsArity enforces the positional count: `add <name> <path>`, `edit
// <name>`, `remove <name>`. A surplus positional is the first token past the
// expected slot (refused with the shared unknown-flag text, the plan C3
// rule); a missing one leaves nothing to name, so the usage document is
// printed (the `recover` precedent).
func projectsArity(sub string, pos []string, lang domain.Lang, stdout, stderr io.Writer) bool {
	want := 1
	if sub == projectsAdd {
		want = 2
	}
	if len(pos) > want {
		fmt.Fprintln(stderr, domain.ErrUnknownFlagList(lang, pos[want]))
		return false
	}
	if len(pos) < want {
		printUsage(stdout, stderr, lang)
		return false
	}
	return true
}

// parseProjectsFlags scans the post-subcommand arguments: each token is
// either a '-' flag whose value is the NEXT token (the parseEditFlags
// precedent — the glued `--flag=value` form and short flags are refused,
// the value is consumed blindly, a repeated flag keeps the LAST value) or a
// bare positional. Which flags exist depends on the subcommand, so
// `--path` on add is an unknown flag, not a silently ignored one.
func parseProjectsFlags(sub string, args []string, lang domain.Lang, stderr io.Writer) (projectsFlags, []string, bool) {
	var f projectsFlags
	var pos []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") {
			pos = append(pos, arg)
			continue
		}
		if !projectsFlagAllowed(sub, arg) {
			fmt.Fprintln(stderr, domain.ErrUnknownFlagList(lang, arg))
			return f, nil, false
		}
		if i+1 >= len(args) {
			fmt.Fprintln(stderr, domain.ErrFlagRequiresValue(lang, arg))
			return f, nil, false
		}
		i++
		v := args[i]
		switch arg {
		case "--path":
			f.path = &v
		case "--description":
			f.description = &v
		case "--reason":
			f.reason = &v
		}
	}
	return f, pos, true
}

// projectsFlagAllowed reports whether sub accepts flag: add takes
// --description/--reason (its path is positional), edit takes all three,
// remove only --reason.
func projectsFlagAllowed(sub, flag string) bool {
	switch sub {
	case projectsAdd:
		return flag == "--description" || flag == "--reason"
	case projectsEdit:
		return flag == "--path" || flag == "--description" || flag == "--reason"
	case projectsRemove:
		return flag == "--reason"
	}
	return false
}

// projectsReason resolves the audit reason: edit and remove require a
// non-blank --reason (LOCK L4), add falls back to the localized default.
func projectsReason(lang domain.Lang, sub string, flags projectsFlags, stderr io.Writer) (string, bool) {
	if flags.reason != nil {
		if reason := strings.TrimSpace(*flags.reason); reason != "" {
			return reason, true
		}
	}
	if sub == projectsAdd {
		return domain.RegistryReasonDefault(lang), true
	}
	fmt.Fprintln(stderr, domain.ErrRegistryReasonRequired(lang, sub))
	return "", false
}

// projectsAddRun appends one entry and its audit record. The name is
// TrimSpace-normalized (the value LoadRegistry uses) and the path stays
// verbatim — no tilde or env expansion, no automatic Clean. Duplicate names
// and non-absolute paths are refused by the shared ValidateProjects, so a
// repeat add names the collision like any other broken registry.
func projectsAddRun(lang domain.Lang, name, path string, flags projectsFlags, reason string, stdout, stderr io.Writer) int {
	var entry paths.Project
	_, err := paths.SaveRegistry(func(reg *paths.Registry) error {
		entry = paths.Project{Name: strings.TrimSpace(name), Path: path}
		if flags.description != nil {
			entry.Description = *flags.description
		}
		hist := paths.NewAdd(entry, reason)
		entry.CreatedAt = hist.At
		entry.UpdatedAt = hist.At
		reg.Projects = append(reg.Projects, entry)
		reg.History = append(reg.History, hist)
		return nil
	})
	if err != nil {
		return projectsWriteFailure(lang, name, stderr, err)
	}
	fmt.Fprintln(stdout, projectsSuccess(lang, projectsAdd, entry))
	return exitOK
}

// projectsEditRun rewrites the fields the flags name. created_at is
// preserved (empty for a v1 entry: backfilling would falsify the history),
// updated_at is the new audit stamp, and an edit that changes no field is
// refused with ErrRegistryNoChange before the file is replaced.
func projectsEditRun(lang domain.Lang, name string, flags projectsFlags, reason string, stdout, stderr io.Writer) int {
	if flags.path == nil && flags.description == nil {
		fmt.Fprintln(stderr, domain.ErrRegistryNoFields(lang))
		return exitError
	}
	var entry paths.Project
	_, err := paths.SaveRegistry(func(reg *paths.Registry) error {
		idx, ok := registryIndexOf(reg.Projects, strings.TrimSpace(name))
		if !ok {
			return errProjectsNotFound
		}
		old := reg.Projects[idx]
		next := old
		if flags.path != nil {
			next.Path = *flags.path
		}
		if flags.description != nil {
			next.Description = *flags.description
		}
		hist, histErr := paths.NewEdit(old, next, reason)
		if histErr != nil {
			return histErr
		}
		next.UpdatedAt = hist.At
		reg.Projects[idx] = next
		reg.History = append(reg.History, hist)
		entry = next
		return nil
	})
	if err != nil {
		return projectsWriteFailure(lang, name, stderr, err)
	}
	fmt.Fprintln(stdout, projectsSuccess(lang, projectsEdit, entry))
	return exitOK
}

// projectsRemoveRun drops one entry and records the audit snapshot of the
// removed fields; the entry's timestamps deliberately stay out of it.
func projectsRemoveRun(lang domain.Lang, name string, reason string, stdout, stderr io.Writer) int {
	var entry paths.Project
	_, err := paths.SaveRegistry(func(reg *paths.Registry) error {
		idx, ok := registryIndexOf(reg.Projects, strings.TrimSpace(name))
		if !ok {
			return errProjectsNotFound
		}
		entry = reg.Projects[idx]
		hist := paths.NewRemove(entry, reason)
		reg.Projects = append(reg.Projects[:idx], reg.Projects[idx+1:]...)
		reg.History = append(reg.History, hist)
		return nil
	})
	if err != nil {
		return projectsWriteFailure(lang, name, stderr, err)
	}
	fmt.Fprintln(stdout, projectsSuccess(lang, projectsRemove, entry))
	return exitOK
}

// registryIndexOf finds the entry carrying name, matching on the same
// TrimSpace-normalized value the loader stores.
func registryIndexOf(projects []paths.Project, name string) (int, bool) {
	for i, p := range projects {
		if p.Name == name {
			return i, true
		}
	}
	return 0, false
}
