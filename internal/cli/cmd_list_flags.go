package cli

// T-0249: the list argument parser, split out of cmd_list.go so the
// multi-store mode (cmd_list_multi.go) reuses the same flags and the same
// error order. The single-store behaviour stays byte-exact the pre-split
// one: scan-order errors first (-P/--type/--priority/--json/unknown flag),
// then the positional checks, then the enum validation (T-0188).

import (
	"fmt"
	"io"
	"strings"

	"ticket/internal/domain"
)

// listOptions is the parsed list command line: the positional filter, the
// -P/--type/--priority value flags and --json. The validated enum values are
// used for matching; typeSet/prioritySet distinguish an absent flag from an
// explicitly given value.
type listOptions struct {
	want           string
	projectFilter  string
	jsonMode       bool
	typeRaw        string
	priorityRaw    string
	typeSet        bool
	prioritySet    bool
	typeFilter     domain.Type
	priorityFilter domain.Priority
}

// parseListFlags parses the list arguments. Enum values are recorded raw and
// validated after the positional checks so that a bad status still wins over
// a bad type/priority (T-0188). A value flag's value is ALWAYS the next
// token, even one that looks like a status or a flag. ok=false means the
// error is already printed to stderr.
func parseListFlags(args []string, lang domain.Lang, stderr io.Writer) (listOptions, bool) {
	var o listOptions
	var positional []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-P":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, domain.ErrFlagPRequiresValue(lang))
				return o, false
			}
			i++
			o.projectFilter = args[i]
			if strings.TrimSpace(o.projectFilter) == "" {
				fmt.Fprintln(stderr, domain.ErrFlagPRequiresNonEmpty(lang))
				return o, false
			}
		case "--type":
			// Value-flag (T-0188): the next token is the value, always.
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, domain.ErrFlagRequiresValue(lang, "--type"))
				return o, false
			}
			i++
			o.typeRaw = args[i]
			o.typeSet = true
		case "--priority":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, domain.ErrFlagRequiresValue(lang, "--priority"))
				return o, false
			}
			i++
			o.priorityRaw = args[i]
			o.prioritySet = true
		case "--json":
			if o.jsonMode {
				fmt.Fprintln(stderr, domain.ErrRepeatedFlagJson(lang))
				return o, false
			}
			o.jsonMode = true
		default:
			if strings.HasPrefix(args[i], "-") {
				// Unknown flag (T-0040: deliberate deviation from the pre-Go behaviour)
				fmt.Fprintln(stderr, domain.ErrUnknownFlagList(lang, args[i]))
				return o, false
			}
			positional = append(positional, args[i])
		}
	}
	o.want = "active"
	if len(positional) >= 1 && positional[0] != "" {
		o.want = positional[0]
	}
	if len(positional) > 1 {
		fmt.Fprintln(stderr, domain.ErrListOneArgMax(lang))
		return o, false
	}
	if !isListFilter(o.want) {
		fmt.Fprintln(stderr, domain.ErrListFilterInvalid(lang))
		return o, false
	}
	// Enum validation runs AFTER the positional checks (T-0188): `list bogus
	// --type BUGX` reports the bad status, not the bad type. An explicitly
	// empty value is invalid, never a wildcard.
	if o.typeSet {
		typ, ok := typeByName(o.typeRaw)
		if !ok {
			fmt.Fprintln(stderr, domain.ErrTypeInvalid(lang))
			return o, false
		}
		o.typeFilter = typ
	}
	if o.prioritySet {
		prio, ok := priorityByName(o.priorityRaw)
		if !ok {
			fmt.Fprintln(stderr, domain.ErrPriorityInvalid(lang))
			return o, false
		}
		o.priorityFilter = prio
	}
	return o, true
}

// match applies every active list filter to one ticket: the status filter is
// skipped for the archive/deleted sources, -P is an exact case-sensitive
// project match, type/priority combine with everything by AND (T-0188).
func (o listOptions) match(t domain.Ticket) bool {
	if o.want != "archive" && o.want != "deleted" && !matchFilter(t.Status, o.want) {
		return false
	}
	if o.projectFilter != "" && t.Project != o.projectFilter {
		return false
	}
	if o.typeSet && t.Type != o.typeFilter {
		return false
	}
	if o.prioritySet && t.Priority != o.priorityFilter {
		return false
	}
	return true
}

// filterDescription names every ACTIVE filter so an empty result is
// explainable (T-0188).
func (o listOptions) filterDescription() string {
	parts := []string{o.want}
	if o.projectFilter != "" {
		parts = append(parts, "-P "+o.projectFilter)
	}
	if o.typeSet {
		parts = append(parts, "--type "+string(o.typeFilter))
	}
	if o.prioritySet {
		parts = append(parts, "--priority "+string(o.priorityFilter))
	}
	return strings.Join(parts, " ")
}
