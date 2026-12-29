package db

import (
	"net/url"
	"strings"
	"testing"
)

func rawUserinfoPassword(s string) (string, bool) {
	if !urlLikeRe.MatchString(s) {
		return "", false
	}
	rest := s[strings.Index(s, "://")+3:]
	j := strings.IndexByte(rest, '@')
	if j < 0 {
		return "", false
	}
	ui := rest[:j]
	k := strings.IndexByte(ui, ':')
	if k < 0 || strings.ContainsAny(ui, "/?# 	\n\f\r") {
		return "", false
	}
	return ui[k+1:], true
}
func rawQueryPasswords(s string) []string {
	q := strings.IndexByte(s, '?')
	if q < 0 {
		return nil
	}
	qs := s[q+1:]
	if h := strings.IndexByte(qs, '#'); h >= 0 {
		qs = qs[:h]
	}
	var out []string
	for _, pair := range strings.Split(qs, "&") {
		key, val, ok := strings.Cut(pair, "=")
		decoded, err := url.QueryUnescape(key)
		if key != "password" && (err != nil || decoded != "password") {
			continue
		}
		if !ok {
			val = ""
		}
		out = append(out, val)
	}
	return out
}
func FuzzMaskDSN(f *testing.F) {
	for _, seed := range []string{
		DefaultDSN,
		"postgres://u:s3cr3t-pw@127.0.0.1:55432/db?sslmode=disable",
		"postgres://u:p%40ss@h/db?password=q%2Bw",
		"postgres:///db?password=topsecret",
		"postgres://u:%zzpass@h/%zz?password=a%2",
		"postgres://u:@h/db?password=",
		"postgres://u@localhost:55432/db?sslmode=disable&password=TopSecret123%zz",
		"postgres://:secret@h/%zz",
		"postgres://u:pa\fss@h/db",
		"%",
		"",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		got := MaskDSN(raw)
		if MaskDSN(raw) != got {
			t.Fatalf("non-deterministic MaskDSN for %q", raw)
		}
		if again := MaskDSN(got); again != got {
			t.Fatalf("non-idempotent MaskDSN: %q -> %q -> %q", raw, got, again)
		}
		if pw, ok := rawUserinfoPassword(raw); ok && pw != "" && pw != maskMark {
			gpw, gok := rawUserinfoPassword(got)
			if !gok || gpw != maskMark {
				t.Fatalf("userinfo password not masked: %q -> %q", raw, got)
			}
		}
		want := rawQueryPasswords(raw)
		gotPws := rawQueryPasswords(got)
		if len(want) != len(gotPws) {
			t.Fatalf("query password pairs changed: %q -> %q", raw, got)
		}
		for i, pw := range want {
			if pw != "" && pw != maskMark && gotPws[i] != maskMark {
				t.Fatalf("query password %q not masked: %q -> %q", pw, raw, got)
			}
		}
		if loc := urlLikeRe.FindStringIndex(raw); loc == nil || loc[0] != 0 || strings.ContainsAny(raw, " 	\n\f\r") {
			return
		}
		u, err := url.Parse(raw)
		if err != nil {
			return
		}
		mu, merr := url.Parse(got)
		if merr != nil {
			t.Fatalf("masked DSN unparsable %q: %v", got, merr)
		}
		if u.User != nil && strings.Count(raw, "@") == 1 {
			if _, ok := u.User.Password(); ok {
				if pw, _ := mu.User.Password(); pw != maskMark {
					t.Fatalf("userinfo password not masked: %q", got)
				}
			}
		}
		if u.Query().Has("password") && mu.Query().Get("password") != maskMark {
			t.Fatalf("query password not masked: %q", got)
		}
	})
}
