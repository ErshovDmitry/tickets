package domain

import "fmt"

var (
	getErrSearchNoTerms       = func(dj dictJSON) string { return dj.ErrSearchNoTerms }
	getErrSearchStatusInvalid = func(dj dictJSON) string { return dj.ErrSearchStatusInvalid }
	getErrSearchWhereInvalid  = func(dj dictJSON) string { return dj.ErrSearchWhereInvalid }
	getErrSearchLimitInvalid  = func(dj dictJSON) string { return dj.ErrSearchLimitInvalid }
	getSearchNoMatches        = func(dj dictJSON) string { return dj.SearchNoMatches }
	getSearchTruncated        = func(dj dictJSON) string { return dj.SearchTruncated }
)

func ErrSearchNoTerms(lang Lang) string { return getDict(lang).errSearchNoTerms }

func ErrSearchStatusInvalid(lang Lang) string { return getDict(lang).errSearchStatusInvalid }

func ErrSearchWhereInvalid(lang Lang) string { return getDict(lang).errSearchWhereInvalid }

func ErrSearchLimitInvalid(lang Lang) string { return getDict(lang).errSearchLimitInvalid }

func SearchNoMatches(lang Lang) string { return getDict(lang).searchNoMatches }

func SearchTruncated(lang Lang, shown, total int) string {
	return fmt.Sprintf(getDict(lang).searchTruncated, shown, total)
}

var searchDictRules = []dictRule{
	nonEmpty("errSearchNoTerms", getErrSearchNoTerms),
	nonEmpty("errSearchStatusInvalid", getErrSearchStatusInvalid),
	nonEmpty("errSearchWhereInvalid", getErrSearchWhereInvalid),
	nonEmpty("errSearchLimitInvalid", getErrSearchLimitInvalid),
	nonEmpty("searchNoMatches", getSearchNoMatches),
	nonEmpty("searchTruncated", getSearchTruncated),
	count("searchTruncated", "d", 2, getSearchTruncated),
}

// WHY: the initializer must append the rules before i18n_registry.go's init()
// loads and validates the embedded dictionaries (a func init() would run after it).
var _ = appendSearchRules()

func appendSearchRules() bool {
	dictValidationRules = append(dictValidationRules, searchDictRules...)
	return true
}
