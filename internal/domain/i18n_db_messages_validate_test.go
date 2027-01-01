package domain

import (
	"crypto/sha256"
	"fmt"
	"testing"
)

func TestDBMessagesValidationRules(t *testing.T) {
	dbKeys := []string{
		"dbStatusPlainFmt", "dbStatusMismatchFmt", "dbStatusMissingParamFmt", "dbStatusMissingRowFmt",
		"dbBannerFmt", "dbSchemaVersionFmt", "dbInitializedFmt", "dbUnknownSubcommandFmt", "dbEnvInvalidFmt",
		"dbStatusLabelNotSet", "dbPingOK", "dbLabelNotWritable", "dbMigrateNeedsOwner", "dbPrincipalMissing",
		"dbModeNotImplemented", "dbNoSubcommand", "dbUsage", "dbConfigError", "dbInitProdRefused",
		"dbInitNeedsReset",
	}
	if len(dbKeys) != 20 {
		t.Fatalf("expected 20 db keys, got %d", len(dbKeys))
	}
	for _, key := range dbKeys {
		t.Run("empty/"+key, func(t *testing.T) {
			dj := validDict(t)
			*stringFieldSetters(&dj)[key] = ""
			if _, err := validateDictJSON(dj); err == nil || err.Error() != key+": empty" {
				t.Fatalf("validateDictJSON error = %v, want %q", err, key+": empty")
			}
		})
	}
	verbatimKeys := dbKeys[9:]
	countCases := []struct{ key, value, want string }{
		{"dbStatusPlainFmt", "plain", "dbStatusPlainFmt: expected 1 %s, got 0"},
		{"dbStatusPlainFmt", "%s %s", "dbStatusPlainFmt: expected 1 %s, got 2"},
		{"dbStatusMismatchFmt", "%s", "dbStatusMismatchFmt: expected 2 %s, got 1"},
		{"dbStatusMismatchFmt", "%s %s %s", "dbStatusMismatchFmt: expected 2 %s, got 3"},
		{"dbStatusMissingParamFmt", "plain", "dbStatusMissingParamFmt: expected 1 %s, got 0"},
		{"dbStatusMissingRowFmt", "%s %s", "dbStatusMissingRowFmt: expected 1 %s, got 2"},
		{"dbBannerFmt", "plain", "dbBannerFmt: expected 1 %s, got 0"},
		{"dbSchemaVersionFmt", "plain", "dbSchemaVersionFmt: expected 1 %d, got 0"},
		{"dbSchemaVersionFmt", "%d %d", "dbSchemaVersionFmt: expected 1 %d, got 2"},
		{"dbInitializedFmt", "%d", "dbInitializedFmt: expected 1 %s, got 0"},
		{"dbInitializedFmt", "%s %s %d", "dbInitializedFmt: expected 1 %s, got 2"},
		{"dbInitializedFmt", "%s", "dbInitializedFmt: expected 1 %d, got 0"},
		{"dbInitializedFmt", "%s %d %d", "dbInitializedFmt: expected 1 %d, got 2"},
		{"dbUnknownSubcommandFmt", "plain", "dbUnknownSubcommandFmt: expected 1 %s, got 0"},
		{"dbEnvInvalidFmt", "%s %s", "dbEnvInvalidFmt: expected 1 %s, got 2"},
	}
	for _, tc := range countCases {
		dj := validDict(t)
		*stringFieldSetters(&dj)[tc.key] = tc.value
		if _, err := validateDictJSON(dj); err == nil || err.Error() != tc.want {
			t.Errorf("count %s value %q: error = %v, want %q", tc.key, tc.value, err, tc.want)
		}
	}
	for _, key := range verbatimKeys {
		for _, suffix := range []string{" %s", " %v"} {
			dj := validDict(t)
			*stringFieldSetters(&dj)[key] += suffix
			want := key + ": unexpected placeholder"
			if _, err := validateDictJSON(dj); err == nil || err.Error() != want {
				t.Errorf("noPlaceholders %s with %q: error = %v, want %q", key, suffix, err, want)
			}
		}
	}
}

func TestDBMessagesDictValid(t *testing.T) {
	if _, err := validateDictJSON(validDict(t)); err != nil {
		t.Fatalf("validateDictJSON(valid en dict) unexpected error: %v", err)
	}
}

func TestDBMessagesRulesOrder(t *testing.T) {
	const (
		baseRules = 278
		wantTotal = baseRules + 41
	)
	if len(dictValidationRules) != wantTotal || len(dbDictRules) != 41 {
		t.Fatalf("rule counts: total=%d, db=%d; want %d and 41", len(dictValidationRules), len(dbDictRules), wantTotal)
	}
	djNames := dictJSONWithFieldNames()
	probes := []string{"", "plain", "%s", "%s %s", "%s %s %s", "%d", "%d %d", "%v", "%v %v", "%q", "a\nb", "%s\n%v"}
	h := sha256.New()
	for _, r := range dictValidationRules[:baseRules] {
		fmt.Fprintf(h, "%s|", r.value(djNames))
		for _, p := range probes {
			fmt.Fprintf(h, "%v|", r.check(p))
		}
	}
	const baseDigest = "35cf0679dfc8ce39a2b2765c12ac6a6307a1ffc8ad4b754dad972a3a4ea29493"
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != baseDigest {
		t.Errorf("first 278 rules snapshot = %s, want %s", got, baseDigest)
	}
	for i, want := range dbDictRules {
		got := dictValidationRules[baseRules+i]
		if got.value(djNames) != want.value(djNames) {
			t.Errorf("tail rule %d reads wrong field", i)
		}
		for _, p := range []string{"", "plain", "%s %s"} {
			if gotErr, wantErr := got.check(p), want.check(p); (gotErr == nil) != (wantErr == nil) {
				t.Errorf("tail rule %d check(%q) mismatch", i, p)
			}
		}
	}
	for i, r := range dbDictRules {
		switch {
		case i < 20:
			if r.check("") == nil || r.check("plain") != nil {
				t.Errorf("db rule %d is not nonEmpty", i)
			}
		case i < 30:
			if r.check("") == nil || r.check("plain") == nil {
				t.Errorf("db rule %d is not count", i)
			}
		default:
			if r.check("plain") != nil || r.check("%s") == nil || r.check("%v") == nil {
				t.Errorf("db rule %d is not noPlaceholders", i)
			}
		}
	}
}
