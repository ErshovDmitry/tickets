package db

import (
	"net/url"
	"strings"
	"time"
)

const DefaultDSN = "postgres://ticket_app@127.0.0.1:55432/tickets?sslmode=disable"
const defaultMaxConns int32 = 4
const defaultConnectTimeout = 5 * time.Second

func ValidateDSN(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Opaque != "" || !strings.HasPrefix(strings.ToLower(raw), u.Scheme+"://") {
		return ErrDSNInvalid
	}
	q := u.Query()
	local, ok := localTargets(u)
	if len(q["sslmode"]) > 1 || q.Has("ssl") || !ok || !validSSLMode(q.Get("sslmode"), local) {
		return ErrDSNInvalid
	}
	return nil
}

func ValidateFlagDSN(raw string) error {
	if u, err := url.Parse(raw); err == nil {
		if _, ok := passwordIn(u); ok {
			return ErrPasswordInDSN
		}
	}
	return ValidateDSN(raw)
}

func DSNPassword(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		pw, _ := passwordIn(u)
		return pw
	}
	return ""
}

func EffectiveDSN(cfg Config) string {
	u, err := url.Parse(cfg.DSN)
	if err != nil || u.Opaque != "" {
		return cfg.DSN
	}
	user, pw, ok := "", "", false
	if u.User != nil {
		user = u.User.Username()
		pw, ok = u.User.Password()
	}
	if !ok && !u.Query().Has("password") && cfg.Password != "" {
		pw, ok = cfg.Password, true
	}
	if q := u.Query(); q.Get("sslmode") == "" && !q.Has("ssl") {
		if local, _ := localTargets(u); local {
			q.Set("sslmode", "disable")
			u.RawQuery = q.Encode()
		}
	}
	info := ""
	if ok {
		info = url.UserPassword(user, pw).String() + "@"
	} else if user != "" {
		info = url.User(user).String() + "@"
	}
	u.User = nil
	return strings.Replace(u.String(), "://", "://"+info, 1)
}

func Resolve(s Sources, file *FileConfig, env map[string]string) (Config, error) {
	var fc FileConfig
	if file != nil {
		fc = *file
	}
	dsn := firstNonEmpty(s.FlagDB, fc.DB, env["TICKETS_DB_URL"], DefaultDSN)
	if s.FlagDB != "" {
		if err := ValidateFlagDSN(dsn); err != nil {
			return Config{}, err
		}
	} else if err := ValidateDSN(dsn); err != nil {
		return Config{}, err
	}
	if fc.MaxConns <= 0 {
		fc.MaxConns = defaultMaxConns
	}
	if fc.ConnectTimeout <= 0 {
		fc.ConnectTimeout = defaultConnectTimeout
	}
	return Config{DSN: dsn, Password: firstNonEmpty(fc.DBPassword, env["TICKETS_DB_PASSWORD"], env["PGPASSWORD"]),
		As: firstNonEmpty(s.FlagAs, fc.As, env["TICKETS_AS"]), MaxConns: fc.MaxConns, ConnectTimeout: fc.ConnectTimeout}, nil
}

func IsDBMode(flagDB string, file *FileConfig, env map[string]string) bool {
	if flagDB != "" || env["TICKETS_DB_URL"] != "" {
		return true
	}
	return file != nil && file.DB != ""
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func passwordIn(u *url.URL) (string, bool) {
	if u.User != nil {
		if pw, ok := u.User.Password(); ok {
			return pw, true
		}
	}
	return u.Query().Get("password"), u.Query().Has("password")
}

func localTargets(u *url.URL) (bool, bool) {
	h := u.Hostname()
	if vals, ok := u.Query()["host"]; ok {
		h = vals[len(vals)-1]
	}
	local := true
	for _, p := range strings.Split(h, ",") {
		if p == "" {
			return false, false
		}
		lp := strings.ToLower(p)
		if lp != "127.0.0.1" && lp != "::1" && lp != "localhost" && !strings.HasPrefix(p, "/") {
			local = false
		}
	}
	return local, true
}

func validSSLMode(mode string, local bool) bool {
	if local {
		return mode == "" || mode == "disable" || mode == "verify-full"
	}
	return mode == "verify-full"
}
