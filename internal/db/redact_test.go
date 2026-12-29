package db

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestMaskDSN(t *testing.T) {
	cases := []struct {
		name, in, want, secret string
		hasMask                bool
	}{
		{"userinfo", "postgres://alice:" + "s3cr3t" + "@127.0.0.1:55432/db?sslmode=disable",
			"postgres://alice:***@127.0.0.1:55432/db?sslmode=disable", "s3cr3t", true},
		{"query", "postgres://127.0.0.1:55432/db?password=" + "qwerty" + "&sslmode=disable",
			"postgres://127.0.0.1:55432/db?password=***&sslmode=disable", "qwerty", true},
		{"both_and_encoded", "postgres://u:" + "p%40ss%3A1" + "@h/db?password=" + "q%2Bw",
			"postgres://u:***@h/db?password=***", "p@ss:1", true},
		{"no_password", DefaultDSN, DefaultDSN, "", false},
		{"user_without_password", "postgres://bob@localhost/db", "postgres://bob@localhost/db", "", false},
		{"broken_url", "postgres://u:" + "%zztopsecret" + "@h/db?password=abc%zz",
			"postgres://u:***@h/db?password=***", "topsecret", true},
		{"broken_percent_in_query_value", "postgres://u@localhost:55432/db?sslmode=disable&password=" + "TopSecret123%zz",
			"postgres://u@localhost:55432/db?sslmode=disable&password=***", "TopSecret123", true},
		{"percent_encoded_key", "postgres://u@h/db?pass%77ord=" + "s3cr3t" + "&sslmode=disable",
			"postgres://u@h/db?pass%77ord=***&sslmode=disable", "s3cr3t", true},
		{"repeated_password", "postgres://u@h/db?password=" + "first" + "&password=" + "second",
			"postgres://u@h/db?password=***&password=***", "first", true},
		{"broken_percent_other_param_kept", "postgres://u@h/db?foo=a%zz&password=" + "s3cr3t",
			"postgres://u@h/db?foo=a%zz&password=***", "s3cr3t", true},
		{"empty_username_broken_url", "postgres://:" + "secret" + "@h/%zz?password=pass%zz",
			"postgres://:***@h/%zz?password=***", "secret", true},
		{"query_before_fragment", "postgres://u@h/db?password=" + "s3cr3t" + "#frag",
			"postgres://u@h/db?password=***#frag", "s3cr3t", true},
		{"bare_password_param", "postgres://u@h/db?password",
			"postgres://u@h/db?password=***", "", true},
		{"query_start_index_zero", "?password=" + "s3cr3t", "?password=***", "s3cr3t", true},
		{"fragment_at_query_start", "postgres://u@h/db?#frag&password=keep", "postgres://u@h/db?#frag&password=keep", "", false},
		{"plain_text_preserved", "just some error text", "just some error text", "", false},
		{"form_feed_ends_userinfo", "postgres://u:pa\fss@h/db", "postgres://u:pa\fss@h/db", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := MaskDSN(tc.in)
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
			if tc.secret != "" && strings.Contains(got, tc.secret) {
				t.Fatalf("secret leaked in %q", got)
			}
			if strings.Contains(got, maskMark) != tc.hasMask {
				t.Fatalf("unexpected mask marker presence in %q", got)
			}
			if again := MaskDSN(got); again != got {
				t.Fatalf("not idempotent: %q -> %q", got, again)
			}
		})
	}
}
func TestSecretForms(t *testing.T) {
	got := secretForms("a b")
	if !slices.Equal(got, []string{"a b", "a+b", "a%20b", `a\ b`}) || !slices.Equal(secretForms("abc"), []string{"abc"}) || !slices.Contains(secretForms("O'Brien"), `O\'Brien`) {
		t.Fatalf("unexpected secret forms: %q", got)
	}
}
func TestMaskError(t *testing.T) {
	if got := MaskError(nil, "secret"); got != "" {
		t.Fatalf("nil error masked to %q", got)
	}
	dsnErr := errors.New("dial postgres://u:" + "s3cr3t" + "@127.0.0.1:1/db: refused")
	cases := []struct {
		name    string
		err     error
		secrets []string
		leaks   []string
		want    string
	}{
		{"url_in_error", dsnErr, nil, []string{"s3cr3t"}, "dial postgres://u:***@127.0.0.1:1/db: refused"},
		{"plain_secret", errors.New("auth failed: bad credential ABC123"), []string{"ABC123"}, []string{"ABC123"}, "auth failed: bad credential ***"},
		{"empty_username_broken_url", errors.New("dial postgres://:" + "secret" + "@h/%zz failed"), nil, []string{"secret"}, "dial postgres://:***@h/%zz failed"},
		{"keyword_password", errors.New("dial failed, password=KwSecret! closed"), nil, []string{"KwSecret!"}, "dial failed, password=*** closed"},
		{"keyword_spaces_around_eq", errors.New("connect failed password = KwSecret2 host=x"), nil, []string{"KwSecret2"}, "connect failed password=*** host=x"},
		{"keyword_quoted_with_space", errors.New("conninfo failed: password='FirstWord5 SecondWord5' user=u"), nil, []string{"FirstWord5", "SecondWord5"}, "conninfo failed: password=*** user=u"},
		{"keyword_quoted_with_space_and_secret", errors.New("conninfo failed: password='FirstWord5 SecondWord5' user=u"), []string{"FirstWord5 SecondWord5"}, []string{"FirstWord5", "SecondWord5"}, "conninfo failed: password=*** user=u"},
		{"url_query_secret_with_space", errors.New("bad dsn postgres://u@h/db?password=PartA7 PartB7 closed"), []string{"PartA7 PartB7"}, []string{"PartA7", "PartB7"}, "bad dsn postgres://u@h/db?password=*** closed"},
		{"url_query_encoded_space", errors.New("bad dsn postgres://u@h/db?password=PartA7%20PartB7 closed"), []string{"PartA7 PartB7"}, []string{"PartA7", "PartB7"}, "bad dsn postgres://u@h/db?password=*** closed"},
		{"encoded_secret", errors.New("pw=" + "p%40ss%3A1"), []string{"p@ss:1"}, []string{"p%40ss%3A1"}, "pw=***"},
		{"empty_secret_ignored", errors.New("plain failure"), []string{""}, nil, "plain failure"},
		{"no_secret_no_marker", errors.New("connection timeout"), nil, nil, "connection timeout"},
		{"kw_escaped_quote_no_secrets", errors.New(`conninfo failed: password='O\'Brien2026' host=db`), nil, []string{"Brien2026"}, `conninfo failed: password=*** host=db`},
		{"kw_escaped_quote_with_secret", errors.New(`conninfo failed: password='O\'Brien2026' host=db`), []string{"O'Brien2026"}, []string{"Brien2026", `O\'Brien2026`}, `conninfo failed: password=*** host=db`},
		{"kw_escaped_space_no_secrets", errors.New(`password=Sec\ ret99 host=x`), nil, []string{"ret99"}, `password=*** host=x`},
		{"kw_spaces_eq_escaped_quote", errors.New(`password = 'O\'Brien2026' host=db`), []string{"O'Brien2026"}, []string{"Brien2026"}, `password=*** host=db`},
		{"kw_after_paren", errors.New(`(password=SecretKw9)`), nil, []string{"SecretKw9"}, `(password=***`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := MaskError(tc.err, tc.secrets...)
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
			for _, leak := range tc.leaks {
				if strings.Contains(got, leak) {
					t.Fatalf("secret %q leaked in %q", leak, got)
				}
			}
		})
	}
}
