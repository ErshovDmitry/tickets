package db

import (
	"net/url"
	"strings"
	"testing"
)

func FuzzValidateDSN(f *testing.F) {
	for _, seed := range []string{
		DefaultDSN, "postgres://u:s3cr3t-fuzz-pw@127.0.0.1:55432/db", "postgres://u@localhost/db?password=s3cr3t-fuzz-pw&sslmode=",
		"postgres://u@[::1]/db?sslmode=verify-full", "postgres:///db?host=/tmp&sslmode=require", "postgres://u@db.example.com/db?sslmode=verify-full",
		"postgres://u@db.example.com/db?sslmode=disable", "postgresql:///db", "http://127.0.0.1/db", "%zz", "",
		"postgres://u@127.0.0.1/db?host=evil.example.com&sslmode=disable", "postgres://u@db.example.com/db?sslmode=verify-full&sslmode=disable", "postgres:opaque?sslmode=verify-full",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		if err := ValidateDSN(raw); err != nil {
			if err != ErrDSNInvalid || strings.Contains(err.Error(), "s3cr3t-fuzz-pw") {
				t.Fatalf("leaked secret or wrong error: %v", err)
			}
			return
		}
		u, perr := url.Parse(raw)
		if perr != nil || u.Opaque != "" {
			t.Fatalf("accepted non-hierarchical DSN: %q", raw)
		}
		q := u.Query()
		if q.Has("ssl") || len(q["sslmode"]) > 1 {
			t.Fatalf("accepted ambiguous ssl params: %q", raw)
		}
		h := u.Hostname()
		if vs := q["host"]; len(vs) > 0 {
			h = vs[len(vs)-1]
		}
		allLocal := h != ""
		for _, p := range strings.Split(h, ",") {
			lp := strings.ToLower(p)
			allLocal = allLocal && (lp == "127.0.0.1" || lp == "::1" || lp == "localhost" || strings.HasPrefix(p, "/"))
		}
		if !allLocal && q.Get("sslmode") != "verify-full" {
			t.Fatalf("non-local target without verify-full: %q", raw)
		}
	})
}
