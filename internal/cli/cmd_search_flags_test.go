package cli

import (
	"bytes"
	"slices"
	"testing"

	"ticket/internal/domain"
	"ticket/internal/store"
)

func TestParseSearchFlags_ValuesAndRepeats(t *testing.T) {
	var stderr bytes.Buffer
	o, ok := parseSearchFlags([]string{
		"alpha", "--type", "BUG", "-P", "Alpha", "beta",
		"--where", "archive", "--where", "deleted", "--limit", "7", "--json",
	}, domain.LangEN, &stderr)
	if !ok || stderr.String() != "" {
		t.Fatalf("ok=%v stderr=%q, want clean parse", ok, stderr.String())
	}
	if !slices.Equal(o.terms, []string{"alpha", "beta"}) {
		t.Errorf("terms = %v, want [alpha beta]", o.terms)
	}
	if o.project != "Alpha" || o.typ != domain.TypeBUG || o.limit != 7 || !o.jsonMode {
		t.Errorf("unexpected options: %+v", o)
	}
	if !slices.Equal(o.where, []string{"archive", "deleted"}) {
		t.Errorf("where = %v, want accumulated [archive deleted]", o.where)
	}
	if o.status != "" || o.priority != "" {
		t.Errorf("unset status/priority must stay empty, got %q/%q", o.status, o.priority)
	}

	stderr.Reset()
	o, ok = parseSearchFlags([]string{
		"x", "-P", "one", "-P", "two", "--type", "BUG", "--type", "OPS",
		"--priority", "low", "--priority", "high", "--status", "open", "--status", "wip",
		"--limit", "1", "--limit", "0", "--where", "main",
	}, domain.LangEN, &stderr)
	if !ok {
		t.Fatalf("repeat parse failed: %q", stderr.String())
	}
	if o.project != "two" || o.typ != domain.TypeOPS || o.priority != domain.PriorityHigh ||
		o.status != domain.StatusWip || o.limit != 0 {
		t.Errorf("last-wins repeat failed: %+v", o)
	}
	if !slices.Equal(o.where, []string{"main"}) {
		t.Errorf("where = %v, want [main]", o.where)
	}

	for _, st := range []struct {
		in   string
		want domain.Status
	}{{"open", domain.StatusOpen}, {"wip", domain.StatusWip}, {"done", domain.StatusDone}, {"closed", domain.StatusClosed}} {
		stderr.Reset()
		o, ok = parseSearchFlags([]string{"x", "--status", st.in}, domain.LangEN, &stderr)
		if !ok || o.status != st.want {
			t.Errorf("--status %s -> %+v ok=%v, want %q", st.in, o.status, ok, st.want)
		}
	}

	stderr.Reset()
	o, ok = parseSearchFlags([]string{"--where", "main", "--where", "archive", "--where", "deleted", "x"}, domain.LangEN, &stderr)
	if !ok || !slices.Equal(o.where, []string{"main", "archive", "deleted"}) {
		t.Errorf("all --where values = %v ok=%v", o.where, ok)
	}
}

func TestParseSearchFlags_ErrorsAndOrder(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"nil args", nil, domain.ErrSearchNoTerms(domain.LangEN)},
		{"space term", []string{" \t "}, domain.ErrSearchNoTerms(domain.LangEN)},
		{"mixed blank term", []string{"good", ""}, domain.ErrSearchNoTerms(domain.LangEN)},
		{"enum before terms", []string{"--type", "BOGUS"}, domain.ErrSearchNoTerms(domain.LangEN)},
		{"status invalid", []string{"x", "--status", "bogus"}, domain.ErrSearchStatusInvalid(domain.LangEN)},
		{"status deleted invalid", []string{"x", "--status", "deleted"}, domain.ErrSearchStatusInvalid(domain.LangEN)},
		{"status looks like flag", []string{"x", "--status", "--limit"}, domain.ErrSearchStatusInvalid(domain.LangEN)},
		{"where invalid", []string{"--where", "bogus"}, domain.ErrSearchWhereInvalid(domain.LangEN)},
		{"limit abc", []string{"x", "--limit", "abc"}, domain.ErrSearchLimitInvalid(domain.LangEN)},
		{"limit negative", []string{"x", "--limit", "-1"}, domain.ErrSearchLimitInvalid(domain.LangEN)},
		{"limit overflow", []string{"x", "--limit", "999999999999999999999"}, domain.ErrSearchLimitInvalid(domain.LangEN)},
		{"limit swallows flag", []string{"x", "--limit", "--json"}, domain.ErrSearchLimitInvalid(domain.LangEN)},
		{"P empty", []string{"x", "-P", ""}, domain.ErrFlagPRequiresNonEmpty(domain.LangEN)},
		{"P blank", []string{"x", "-P", "  "}, domain.ErrFlagPRequiresNonEmpty(domain.LangEN)},
		{"P missing", []string{"x", "-P"}, domain.ErrFlagPRequiresValue(domain.LangEN)},
		{"type invalid", []string{"x", "--type", "BUGX"}, domain.ErrTypeInvalid(domain.LangEN)},
		{"type swallows flag", []string{"x", "--type", "--json"}, domain.ErrTypeInvalid(domain.LangEN)},
		{"priority invalid", []string{"x", "--priority", "x"}, domain.ErrPriorityInvalid(domain.LangEN)},
		{"unknown flag", []string{"x", "--bogus"}, domain.ErrUnknownFlagList(domain.LangEN, "--bogus")},
		{"dash token", []string{"x", "-"}, domain.ErrUnknownFlagList(domain.LangEN, "-")},
		{"type missing", []string{"x", "--type"}, domain.ErrFlagRequiresValue(domain.LangEN, "--type")},
		{"priority missing", []string{"x", "--priority"}, domain.ErrFlagRequiresValue(domain.LangEN, "--priority")},
		{"status missing", []string{"x", "--status"}, domain.ErrFlagRequiresValue(domain.LangEN, "--status")},
		{"where missing", []string{"x", "--where"}, domain.ErrFlagRequiresValue(domain.LangEN, "--where")},
		{"limit missing", []string{"x", "--limit"}, domain.ErrFlagRequiresValue(domain.LangEN, "--limit")},
		{"repeat json", []string{"x", "--json", "--json"}, domain.ErrRepeatedFlagJson(domain.LangEN)},
		{"type before priority", []string{"x", "--priority", "bad", "--type", "bad"}, domain.ErrTypeInvalid(domain.LangEN)},
		{"priority before status", []string{"x", "--status", "bad", "--priority", "bad"}, domain.ErrPriorityInvalid(domain.LangEN)},
		{"type before status", []string{"x", "--status", "bad", "--type", "bad"}, domain.ErrTypeInvalid(domain.LangEN)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer
			_, ok := parseSearchFlags(tc.args, domain.LangEN, &stderr)
			if ok {
				t.Fatalf("parseSearchFlags(%v) ok=true, want refusal", tc.args)
			}
			if got, want := stderr.String(), tc.want+"\n"; got != want {
				t.Errorf("stderr = %q, want %q", got, want)
			}
		})
	}
}

func TestSearchHelpers_Units(t *testing.T) {
	if hasBlankSearchTerm([]string{"a", "b"}) {
		t.Error("non-blank terms reported as blank")
	}
	if !validSearchWhere(store.LocationMain) || !validSearchWhere(store.LocationArchive) ||
		!validSearchWhere(store.LocationDeleted) || validSearchWhere("other") {
		t.Error("validSearchWhere mismatch")
	}
}
