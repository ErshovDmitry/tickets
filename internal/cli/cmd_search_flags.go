package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"ticket/internal/domain"
	"ticket/internal/store"
)

const defaultSearchLimit = 50

type searchOptions struct {
	terms       []string
	project     string
	where       []string
	status      domain.Status
	typ         domain.Type
	priority    domain.Priority
	limit       int
	jsonMode    bool
	typeRaw     string
	typeSet     bool
	priorityRaw string
	prioritySet bool
	statusRaw   string
	statusSet   bool
}

// WHY: scan-order failures return before the term check; --type, --priority and
// --status stay raw until after the terms check, validated type -> priority -> status.
func parseSearchFlags(args []string, lang domain.Lang, stderr io.Writer) (searchOptions, bool) {
	o := searchOptions{limit: defaultSearchLimit}
	for i := 0; i < len(args); i++ {
		if strings.HasPrefix(args[i], "-") {
			if !parseSearchFlag(args, &i, &o, lang, stderr) {
				return o, false
			}
			continue
		}
		o.terms = append(o.terms, args[i])
	}
	if len(o.terms) == 0 || hasBlankSearchTerm(o.terms) {
		fmt.Fprintln(stderr, domain.ErrSearchNoTerms(lang))
		return o, false
	}
	if !validateSearchEnums(&o, lang, stderr) {
		return o, false
	}
	return o, true
}

func parseSearchFlag(args []string, i *int, o *searchOptions, lang domain.Lang, stderr io.Writer) bool {
	switch args[*i] {
	case "-P":
		val, ok := nextSearchValue(args, i, stderr, domain.ErrFlagPRequiresValue(lang))
		if !ok {
			return false
		}
		if strings.TrimSpace(val) == "" {
			fmt.Fprintln(stderr, domain.ErrFlagPRequiresNonEmpty(lang))
			return false
		}
		o.project = val
		return true
	case "--type", "--priority", "--status", "--where", "--limit":
		return parseSearchValueFlag(args[*i], args, i, o, lang, stderr)
	case "--json":
		if o.jsonMode {
			fmt.Fprintln(stderr, domain.ErrRepeatedFlagJson(lang))
			return false
		}
		o.jsonMode = true
		return true
	default:
		fmt.Fprintln(stderr, domain.ErrUnknownFlagList(lang, args[*i]))
		return false
	}
}

func parseSearchValueFlag(flag string, args []string, i *int, o *searchOptions, lang domain.Lang, stderr io.Writer) bool {
	switch flag {
	case "--type", "--priority", "--status":
		val, ok := nextSearchValue(args, i, stderr, domain.ErrFlagRequiresValue(lang, flag))
		if !ok {
			return false
		}
		switch flag {
		case "--type":
			o.typeRaw, o.typeSet = val, true
		case "--priority":
			o.priorityRaw, o.prioritySet = val, true
		default:
			o.statusRaw, o.statusSet = val, true
		}
		return true
	case "--where":
		val, ok := nextSearchValue(args, i, stderr, domain.ErrFlagRequiresValue(lang, flag))
		if !ok {
			return false
		}
		if !validSearchWhere(val) {
			fmt.Fprintln(stderr, domain.ErrSearchWhereInvalid(lang))
			return false
		}
		o.where = append(o.where, val)
		return true
	default:
		val, ok := nextSearchValue(args, i, stderr, domain.ErrFlagRequiresValue(lang, flag))
		if !ok {
			return false
		}
		n, ok := parseSearchLimit(val)
		if !ok {
			fmt.Fprintln(stderr, domain.ErrSearchLimitInvalid(lang))
			return false
		}
		o.limit = n
		return true
	}
}

func nextSearchValue(args []string, i *int, stderr io.Writer, missingMsg string) (string, bool) {
	if *i+1 >= len(args) {
		fmt.Fprintln(stderr, missingMsg)
		return "", false
	}
	*i++
	return args[*i], true
}

func parseSearchLimit(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 0
}

func validSearchWhere(s string) bool {
	return s == store.LocationMain || s == store.LocationArchive || s == store.LocationDeleted
}

func hasBlankSearchTerm(terms []string) bool {
	for _, term := range terms {
		if strings.TrimSpace(term) == "" {
			return true
		}
	}
	return false
}

func validateSearchEnums(o *searchOptions, lang domain.Lang, stderr io.Writer) bool {
	if o.typeSet {
		typ, ok := typeByName(o.typeRaw)
		if !ok {
			fmt.Fprintln(stderr, domain.ErrTypeInvalid(lang))
			return false
		}
		o.typ = typ
	}
	if o.prioritySet {
		prio, ok := priorityByName(o.priorityRaw)
		if !ok {
			fmt.Fprintln(stderr, domain.ErrPriorityInvalid(lang))
			return false
		}
		o.priority = prio
	}
	if o.statusSet {
		st, ok := statusByName(o.statusRaw)
		if !ok {
			fmt.Fprintln(stderr, domain.ErrSearchStatusInvalid(lang))
			return false
		}
		o.status = st
	}
	return true
}
