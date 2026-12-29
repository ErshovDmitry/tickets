package db

import (
	"strings"
	"testing"
	"time"
)

func withSSL(base, mode string) string { return base + "?sslmode=" + mode }

func checkDSN(t *testing.T, ok bool, msg string, args ...any) {
	t.Helper()
	if !ok {
		t.Errorf(msg, args...)
	}
}

func assertDSN(t *testing.T, raw string, wantOK bool) {
	t.Helper()
	err := ValidateDSN(raw)
	checkDSN(t, (err == nil) == wantOK && (err == nil || (err == ErrDSNInvalid && (raw == "" || !strings.Contains(err.Error(), raw)))), "ValidateDSN(%q) = %v, want ok=%v", raw, err, wantOK)
}

func TestValidateDSNTLSMatrix(t *testing.T) {
	for b, local := range map[string]bool{"postgres://u@127.0.0.1:55432/db": true, "postgres://u@[::1]/db": true, "postgresql://u@localhost/db": true, "postgres://u@LOCALHOST/db": true, "postgres://u@db.example.com/db": false, "postgresql://u@192.168.1.10:5432/db": false} {
		for m, ok := range map[string]bool{"": local, "disable": local, "verify-full": true, "prefer": false, "require": false, "allow": false, "verify-ca": false, "bogus": false} {
			assertDSN(t, withSSL(b, m), ok)
		}
		assertDSN(t, b, local)
	}
	for _, b := range []string{"postgres:///db?host=/var/run/postgresql", "postgres://u@127.0.0.1/db?host=/tmp"} {
		for m, ok := range map[string]bool{"": true, "disable": true, "verify-full": true, "prefer": false, "require": false, "allow": false, "verify-ca": false, "bogus": false} {
			assertDSN(t, b+"&sslmode="+m, ok)
		}
	}
}

func TestValidateDSNOverridesAndAmbiguity(t *testing.T) {
	n, l := "postgres://u@db.example.com/db?", "postgres://u@127.0.0.1/db?"
	for raw, ok := range map[string]bool{
		n + "sslmode=verify-full&sslmode=disable": false, n + "sslmode=verify-full&sslmode=prefer": false, n + "sslmode=disable&sslmode=verify-full": false, l + "sslmode=disable&sslmode=disable": false,
		n + "ssl=true": false, l + "ssl=true": false, l + "ssl=false": false, l + "host=evil.example.com&sslmode=disable": false, l + "host=evil.example.com": false,
		"postgres:///db?host=/tmp,evil.example.com&sslmode=disable": false, "postgres://u@db.example.com/db?host=127.0.0.1&host=evil.example.com&sslmode=disable": false,
		l + "host=&sslmode=disable": false, l + "host=&sslmode=verify-full": false, l + "host=/tmp,&sslmode=disable": false, "postgres:///db": false, "postgres:opaque?sslmode=verify-full": false, "postgresql:opaque": false, "postgres:/db?host=/tmp&sslmode=disable": false,
		l + "host=evil.example.com&sslmode=verify-full": true, "postgres:///db?host=/tmp,evil.example.com&sslmode=verify-full": true, "postgres://u@evil.example.com/db?host=/tmp&sslmode=disable": true, l + "host=/tmp,localhost,::1&sslmode=disable": true,
		"postgres://u@db.example.com/db?host=evil.example.com&host=127.0.0.1&sslmode=disable": true, "postgres:///db?host=localhost&sslmode=disable": true, "POSTGRES://u@127.0.0.1/db?sslmode=disable": true,
	} {
		assertDSN(t, raw, ok)
	}
}

func TestValidateDSNAndFlagDSN(t *testing.T) {
	const secret = "s3cr3t-pw"
	for _, raw := range []string{"postgres://u:" + secret + "@127.0.0.1/db", "postgres://u@127.0.0.1/db?password=" + secret} {
		checkDSN(t, ValidateDSN(raw) == nil, "ValidateDSN must allow password in config/env")
		err := ValidateFlagDSN(raw)
		checkDSN(t, err == ErrPasswordInDSN && !strings.Contains(err.Error(), secret), "ValidateFlagDSN = %v, want ErrPasswordInDSN", err)
	}
	for _, raw := range []string{"", "://bad", "%zz", "http://127.0.0.1/db", "postgres://u@127.0.0.1:badport/db"} {
		assertDSN(t, raw, false)
	}
	checkDSN(t, ValidateFlagDSN("postgres://u:p%zz@127.0.0.1/db") == ErrDSNInvalid, "flag invalid DSN")
	checkDSN(t, ValidateFlagDSN("postgres://u:"+secret+"@127.0.0.1/db?sslmode=require") == ErrPasswordInDSN, "password error must precede TLS validation")
}

func TestResolvePriorities(t *testing.T) {
	env := map[string]string{"TICKETS_DB_URL": "postgres://u@127.0.0.1/envdb", "TICKETS_AS": "env-as", "TICKETS_DB_PASSWORD": "env-pw", "PGPASSWORD": "pg-pw", "MAX_CONNS": "9", "TICKETS_CONNECT_TIMEOUT": "99s"}
	file := &FileConfig{DB: "postgres://u@127.0.0.1/filedb", DBPassword: "file-pw", As: "file-as", MaxConns: 8, ConnectTimeout: 2 * time.Second}
	chk := func(s Sources, f *FileConfig, e map[string]string, want Config, werr error) {
		got, err := Resolve(s, f, e)
		checkDSN(t, err == werr && got == want && (err == nil || !strings.Contains(err.Error(), "pwsecret")), "Resolve(%+v) = %+v, %v; want %+v, %v", s, got, err, want, werr)
	}
	mk := func(dsn, pw, as string, mc int32, ct time.Duration) Config {
		return Config{DSN: dsn, Password: pw, As: as, MaxConns: mc, ConnectTimeout: ct}
	}
	chk(Sources{FlagDB: DefaultDSN, FlagAs: "flag-as"}, file, env, mk(DefaultDSN, "file-pw", "flag-as", 8, 2*time.Second), nil)
	chk(Sources{}, file, env, mk(file.DB, "file-pw", "file-as", 8, 2*time.Second), nil)
	chk(Sources{}, &FileConfig{}, env, mk(env["TICKETS_DB_URL"], "env-pw", "env-as", 4, 5*time.Second), nil)
	chk(Sources{}, nil, map[string]string{"PGPASSWORD": "pg-pw"}, mk(DefaultDSN, "pg-pw", "", 4, 5*time.Second), nil)
	chk(Sources{FlagDB: "postgres://u@127.0.0.1/flagdb"}, nil, env, mk("postgres://u@127.0.0.1/flagdb", "env-pw", "env-as", 4, 5*time.Second), nil)
	chk(Sources{FlagDB: "postgres://u:pwsecret@127.0.0.1/db"}, nil, nil, Config{}, ErrPasswordInDSN)
	chk(Sources{FlagDB: "postgres://u@db.example/db"}, nil, nil, Config{}, ErrDSNInvalid)
	chk(Sources{}, &FileConfig{DB: "http://127.0.0.1/db"}, nil, Config{}, ErrDSNInvalid)
	chk(Sources{}, nil, map[string]string{"TICKETS_DB_URL": "postgres://u@127.0.0.1/db?sslmode=require"}, Config{}, ErrDSNInvalid)
	checkDSN(t, strings.Contains(DefaultDSN, ":55432"), "DefaultDSN port: %q", DefaultDSN)
	checkDSN(t, IsDBMode(DefaultDSN, nil, nil) && !IsDBMode("", nil, nil) && IsDBMode("", &FileConfig{DB: DefaultDSN}, nil), "IsDBMode basic")
	checkDSN(t, !IsDBMode("", &FileConfig{As: "a"}, map[string]string{"TICKETS_AS": "a", "TICKETS_DB_PASSWORD": "x"}) && IsDBMode("", nil, map[string]string{"TICKETS_DB_URL": DefaultDSN}), "IsDBMode env/config")
}

func TestDSNPasswordAndEffectiveDSN(t *testing.T) {
	const pw = "p@ss:w/rd%?"
	eff := EffectiveDSN(Config{DSN: "postgres://ticket_app@localhost/db", Password: pw})
	checkDSN(t, !strings.Contains(eff, pw) && DSNPassword(eff) == pw && strings.Contains(eff, "sslmode=disable") && strings.Contains(eff, "ticket_app:"), "encode: %q", eff)
	checkDSN(t, DSNPassword(EffectiveDSN(Config{DSN: "postgres://@127.0.0.1/db", Password: pw})) == pw, "empty user")
	existing, qpw := "postgres://u:inDSNpw@127.0.0.1/db?sslmode=disable", "postgres://u@127.0.0.1/db?password=qpass&sslmode=disable"
	checkDSN(t, EffectiveDSN(Config{DSN: existing, Password: "other"}) == existing, "existing pw must win")
	checkDSN(t, EffectiveDSN(Config{DSN: qpw, Password: "other"}) == qpw && DSNPassword(qpw) == "qpass", "query pw")
	for raw, want := range map[string]string{"postgres://u@h/db": "", "postgres://u@h/db?password=q": "q", "%zz": "", qpw: "qpass", "postgres://u:inDSNpw@h/db": "inDSNpw"} {
		checkDSN(t, DSNPassword(raw) == want, "DSNPassword(%q) want %q", raw, want)
	}
	for cfg, want := range map[Config]string{{DSN: "%zz"}: "%zz", {DSN: "postgres:opaque", Password: "x"}: "postgres:opaque", {DSN: "postgres://127.0.0.1/db?sslmode=disable"}: "postgres://127.0.0.1/db?sslmode=disable"} {
		checkDSN(t, EffectiveDSN(cfg) == want, "EffectiveDSN(%+v) want %q", cfg, want)
	}
	for _, raw := range []string{"postgres://u@127.0.0.1/db?host=evil.example.com", "postgres://u@127.0.0.1/db?host=/tmp,evil.example.com", "postgres://u@127.0.0.1/db?ssl=true"} {
		checkDSN(t, !strings.Contains(EffectiveDSN(Config{DSN: raw, Password: "x"}), "sslmode=disable"), "EffectiveDSN injected disable into %q", raw)
	}
	checkDSN(t, strings.Contains(EffectiveDSN(Config{DSN: "postgres://u@evil.example.com/db?host=/tmp"}), "sslmode=disable"), "EffectiveDSN local override")
}
