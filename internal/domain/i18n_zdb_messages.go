package domain

import "fmt"

var (
	getDBStatusPlainFmt        = func(dj dictJSON) string { return dj.DbStatusPlainFmt }
	getDBStatusMismatchFmt     = func(dj dictJSON) string { return dj.DbStatusMismatchFmt }
	getDBStatusMissingParamFmt = func(dj dictJSON) string { return dj.DbStatusMissingParamFmt }
	getDBStatusMissingRowFmt   = func(dj dictJSON) string { return dj.DbStatusMissingRowFmt }
	getDBBannerFmt             = func(dj dictJSON) string { return dj.DbBannerFmt }
	getDBSchemaVersionFmt      = func(dj dictJSON) string { return dj.DbSchemaVersionFmt }
	getDBInitializedFmt        = func(dj dictJSON) string { return dj.DbInitializedFmt }
	getDBUnknownSubcommandFmt  = func(dj dictJSON) string { return dj.DbUnknownSubcommandFmt }
	getDBEnvInvalidFmt         = func(dj dictJSON) string { return dj.DbEnvInvalidFmt }
	getDBStatusLabelNotSet     = func(dj dictJSON) string { return dj.DbStatusLabelNotSet }
	getDBPingOK                = func(dj dictJSON) string { return dj.DbPingOK }
	getDBLabelNotWritable      = func(dj dictJSON) string { return dj.DbLabelNotWritable }
	getDBMigrateNeedsOwner     = func(dj dictJSON) string { return dj.DbMigrateNeedsOwner }
	getDBPrincipalMissing      = func(dj dictJSON) string { return dj.DbPrincipalMissing }
	getDBModeNotImplemented    = func(dj dictJSON) string { return dj.DbModeNotImplemented }
	getDBNoSubcommand          = func(dj dictJSON) string { return dj.DbNoSubcommand }
	getDBUsage                 = func(dj dictJSON) string { return dj.DbUsage }
	getDBConfigError           = func(dj dictJSON) string { return dj.DbConfigError }
	getDBInitProdRefused       = func(dj dictJSON) string { return dj.DbInitProdRefused }
	getDBInitNeedsReset        = func(dj dictJSON) string { return dj.DbInitNeedsReset }
)

var dbDictRules = []dictRule{
	nonEmpty("dbStatusPlainFmt", getDBStatusPlainFmt),
	nonEmpty("dbStatusMismatchFmt", getDBStatusMismatchFmt),
	nonEmpty("dbStatusMissingParamFmt", getDBStatusMissingParamFmt),
	nonEmpty("dbStatusMissingRowFmt", getDBStatusMissingRowFmt),
	nonEmpty("dbBannerFmt", getDBBannerFmt),
	nonEmpty("dbSchemaVersionFmt", getDBSchemaVersionFmt),
	nonEmpty("dbInitializedFmt", getDBInitializedFmt),
	nonEmpty("dbUnknownSubcommandFmt", getDBUnknownSubcommandFmt),
	nonEmpty("dbEnvInvalidFmt", getDBEnvInvalidFmt),
	nonEmpty("dbStatusLabelNotSet", getDBStatusLabelNotSet),
	nonEmpty("dbPingOK", getDBPingOK),
	nonEmpty("dbLabelNotWritable", getDBLabelNotWritable),
	nonEmpty("dbMigrateNeedsOwner", getDBMigrateNeedsOwner),
	nonEmpty("dbPrincipalMissing", getDBPrincipalMissing),
	nonEmpty("dbModeNotImplemented", getDBModeNotImplemented),
	nonEmpty("dbNoSubcommand", getDBNoSubcommand),
	nonEmpty("dbUsage", getDBUsage),
	nonEmpty("dbConfigError", getDBConfigError),
	nonEmpty("dbInitProdRefused", getDBInitProdRefused),
	nonEmpty("dbInitNeedsReset", getDBInitNeedsReset),
	count("dbStatusPlainFmt", "s", 1, getDBStatusPlainFmt),
	count("dbStatusMismatchFmt", "s", 2, getDBStatusMismatchFmt),
	count("dbStatusMissingParamFmt", "s", 1, getDBStatusMissingParamFmt),
	count("dbStatusMissingRowFmt", "s", 1, getDBStatusMissingRowFmt),
	count("dbBannerFmt", "s", 1, getDBBannerFmt),
	count("dbSchemaVersionFmt", "d", 1, getDBSchemaVersionFmt),
	count("dbInitializedFmt", "s", 1, getDBInitializedFmt),
	count("dbInitializedFmt", "d", 1, getDBInitializedFmt),
	count("dbUnknownSubcommandFmt", "s", 1, getDBUnknownSubcommandFmt),
	count("dbEnvInvalidFmt", "s", 1, getDBEnvInvalidFmt),
	noPlaceholders("dbStatusLabelNotSet", getDBStatusLabelNotSet),
	noPlaceholders("dbPingOK", getDBPingOK),
	noPlaceholders("dbLabelNotWritable", getDBLabelNotWritable),
	noPlaceholders("dbMigrateNeedsOwner", getDBMigrateNeedsOwner),
	noPlaceholders("dbPrincipalMissing", getDBPrincipalMissing),
	noPlaceholders("dbModeNotImplemented", getDBModeNotImplemented),
	noPlaceholders("dbNoSubcommand", getDBNoSubcommand),
	noPlaceholders("dbUsage", getDBUsage),
	noPlaceholders("dbConfigError", getDBConfigError),
	noPlaceholders("dbInitProdRefused", getDBInitProdRefused),
	noPlaceholders("dbInitNeedsReset", getDBInitNeedsReset),
}

// WHY: dictionaries load from init(), which runs after every package var
// initializer; the z-prefixed file name sorts this initializer after all
// other append*Rules blocks so dbDictRules land after the base 278 rules.
var _ = appendDBRules()

func appendDBRules() bool {
	dictValidationRules = append(dictValidationRules, dbDictRules...)
	return true
}

type DBState int

const (
	StateLabelNotSet DBState = iota
	StateOK
	StateMismatch
	StateMissingParam
	StateMissingRow
)

func DBStatusLine(lang Lang, state DBState, tableLabel, paramLabel string) string {
	d := getDict(lang)
	switch state {
	case StateOK:
		return fmt.Sprintf(d.dbStatusPlainFmt, tableLabel)
	case StateMismatch:
		return fmt.Sprintf(d.dbStatusMismatchFmt, tableLabel, paramLabel)
	case StateMissingParam:
		return fmt.Sprintf(d.dbStatusMissingParamFmt, tableLabel)
	case StateMissingRow:
		return fmt.Sprintf(d.dbStatusMissingRowFmt, paramLabel)
	default:
		return d.dbStatusLabelNotSet
	}
}

func DBBanner(lang Lang, state DBState, tableLabel, paramLabel string) string {
	return fmt.Sprintf(getDict(lang).dbBannerFmt, DBStatusLine(lang, state, tableLabel, paramLabel))
}

func DBSchemaVersion(lang Lang, version int) string {
	return fmt.Sprintf(getDict(lang).dbSchemaVersionFmt, version)
}
func DBPingOK(lang Lang) string { return getDict(lang).dbPingOK }
func DBInitialized(lang Lang, env string, version int) string {
	return fmt.Sprintf(getDict(lang).dbInitializedFmt, env, version)
}
func DBLabelNotWritable(lang Lang) string   { return getDict(lang).dbLabelNotWritable }
func DBMigrateNeedsOwner(lang Lang) string  { return getDict(lang).dbMigrateNeedsOwner }
func DBPrincipalMissing(lang Lang) string   { return getDict(lang).dbPrincipalMissing }
func DBModeNotImplemented(lang Lang) string { return getDict(lang).dbModeNotImplemented }
func DBNoSubcommand(lang Lang) string       { return getDict(lang).dbNoSubcommand }
func DBUnknownSubcommand(lang Lang, sub string) string {
	return fmt.Sprintf(getDict(lang).dbUnknownSubcommandFmt, sub)
}
func DBEnvInvalid(lang Lang, value string) string {
	return fmt.Sprintf(getDict(lang).dbEnvInvalidFmt, value)
}
func DBUsage(lang Lang) string           { return getDict(lang).dbUsage }
func DBConfigError(lang Lang) string     { return getDict(lang).dbConfigError }
func DBInitProdRefused(lang Lang) string { return getDict(lang).dbInitProdRefused }
func DBInitNeedsReset(lang Lang) string  { return getDict(lang).dbInitNeedsReset }

// Deprecated: use DBInitProdRefused; alias removed in wave 05a
func DBInitProdRequiresEnv(lang Lang) string { return DBInitProdRefused(lang) }
