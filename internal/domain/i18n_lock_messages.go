package domain

var getWarnLockRaced = func(dj dictJSON) string { return dj.WarnLockRaced }

// WHY: initializer must append the rules (nonEmpty, zero %s) before
// i18n_registry.go's init() loads and validates the embedded dictionaries.
var _ = appendLockRules()

func appendLockRules() bool {
	dictValidationRules = append(dictValidationRules,
		nonEmpty("warnLockRaced", getWarnLockRaced),
		count("warnLockRaced", "s", 0, getWarnLockRaced))
	return true
}

func WarnLockRaced(lang Lang) string { return getDict(lang).warnLockRaced }
