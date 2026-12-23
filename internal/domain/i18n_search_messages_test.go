package domain

import "testing"

func TestSearchMessagesRender(t *testing.T) {
	cases := []struct {
		name string
		got  func(Lang) string
		en   string
		ru   string
	}{
		{"no terms", ErrSearchNoTerms,
			"ticket: search requires at least one term",
			"ticket: search требует хотя бы один термин"},
		{"status invalid", ErrSearchStatusInvalid,
			"ticket: status must be one of: open wip done closed",
			"ticket: статус — один из: open wip done closed"},
		{"where invalid", ErrSearchWhereInvalid,
			"ticket: --where must be one of: main archive deleted",
			"ticket: --where — один из: main archive deleted"},
		{"limit invalid", ErrSearchLimitInvalid,
			"ticket: --limit must be a non-negative integer",
			"ticket: --limit — целое число ≥ 0"},
		{"no matches", SearchNoMatches,
			"No matches.",
			"Совпадений нет."},
		{"truncated", func(l Lang) string { return SearchTruncated(l, 50, 51) },
			"ticket: showing 50 of 51 matches (--limit 0 shows all)",
			"ticket: показано 50 из 51 совпадений (--limit 0 — без лимита)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.got(LangEN); got != tc.en {
				t.Errorf("EN = %q, want %q", got, tc.en)
			}
			if got := tc.got(LangRU); got != tc.ru {
				t.Errorf("RU = %q, want %q", got, tc.ru)
			}
		})
	}
}

func TestSearchMessagesValidationRules(t *testing.T) {
	for _, key := range []string{
		"errSearchNoTerms", "errSearchStatusInvalid", "errSearchWhereInvalid",
		"errSearchLimitInvalid", "searchNoMatches", "searchTruncated",
	} {
		t.Run("empty "+key, func(t *testing.T) {
			dj := validDict(t)
			*stringFieldSetters(&dj)[key] = ""
			if _, err := validateDictJSON(dj); err == nil || err.Error() != key+": empty" {
				t.Fatalf("validateDictJSON error = %v, want %s: empty", err, key)
			}
		})
	}
	for _, val := range []string{"showing %d", "showing %d of %d of %d"} {
		dj := validDict(t)
		dj.SearchTruncated = val
		if _, err := validateDictJSON(dj); err == nil {
			t.Fatalf("validateDictJSON accepted searchTruncated=%q", val)
		}
	}
	seen := 0
	for _, r := range dictValidationRules {
		if r.value(validDict(t)) != "" {
			seen++
		}
	}
	if len(dictValidationRules) < len(searchDictRules) || seen != len(dictValidationRules) {
		t.Fatalf("rules: %d entries, %d non-empty; expected every rule to read a real value", len(dictValidationRules), seen)
	}
}
