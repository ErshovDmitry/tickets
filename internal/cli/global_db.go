package cli

import (
	"errors"

	"ticket/internal/db"
	"ticket/internal/domain"
)

func dbSources(f dbCLIFlags, _ *db.FileConfig, _ map[string]string) db.Sources {
	return db.Sources{FlagDB: f.db, FlagConfig: f.config, FlagAs: f.as}
}

func dbSecrets(cfg db.Config, env map[string]string, file *db.FileConfig, f dbCLIFlags) []string {
	secrets := []string{cfg.Password, env["TICKETS_DB_PASSWORD"], env["PGPASSWORD"], db.DSNPassword(f.db)}
	if file != nil {
		secrets = append(secrets, file.DBPassword)
	}
	out := make([]string, 0, len(secrets))
	for _, s := range secrets {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func dbErrorText(lang domain.Lang, err error, secrets ...string) string {
	switch {
	case errors.Is(err, db.ErrPasswordInDSN), errors.Is(err, db.ErrConfigInvalid),
		errors.Is(err, db.ErrConfigPerm), errors.Is(err, db.ErrDSNInvalid):
		return domain.DBConfigError(lang)
	case errors.Is(err, db.ErrNeedsOwner):
		return domain.DBMigrateNeedsOwner(lang)
	case errors.Is(err, db.ErrPrincipalMissing):
		return domain.DBPrincipalMissing(lang)
	}
	var le *db.LabelError
	if errors.As(err, &le) {
		return domain.DBLabelNotWritable(lang)
	}
	return db.MaskError(err, secrets...)
}
