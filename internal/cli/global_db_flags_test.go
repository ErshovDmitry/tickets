package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestExtractGlobalFlagsDBFlags(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want globalFlags
		rest []string
	}{
		{"all space", []string{"--db", "d", "--config", "c", "--as", "u", "list"},
			globalFlags{db: "d", config: "c", as: "u"}, []string{"list"}},
		{"all equals", []string{"--db=d", "--config=c", "--as=u", "list"},
			globalFlags{db: "d", config: "c", as: "u"}, []string{"list"}},
		{"before -C", []string{"--db", "d", "-C", "/tmp/x", "list"},
			globalFlags{dir: "/tmp/x", db: "d"}, []string{"list"}},
		{"after -C", []string{"-C", "/tmp/x", "--as", "u", "--verbose", "list"},
			globalFlags{dir: "/tmp/x", as: "u", verbose: true}, []string{"list"}},
		{"stops at command", []string{"db", "ping", "--db", "d"},
			globalFlags{}, []string{"db", "ping", "--db", "d"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, rest, err := extractGlobalFlags(tc.args)
			if err != nil {
				t.Fatalf("extractGlobalFlags(%q) err = %v", tc.args, err)
			}
			if got != tc.want {
				t.Errorf("flags = %+v, want %+v", got, tc.want)
			}
			if strings.Join(rest, "\x00") != strings.Join(tc.rest, "\x00") {
				t.Errorf("rest = %q, want %q", rest, tc.rest)
			}
		})
	}
}

func TestExtractGlobalFlagsDBErrors(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"--db"}, "--db requires a value"},
		{[]string{"--config"}, "--config requires a value"},
		{[]string{"--as"}, "--as requires a value"},
		{[]string{"--db", ""}, "--db requires a non-empty value"},
		{[]string{"--config", ""}, "--config requires a non-empty value"},
		{[]string{"--as", ""}, "--as requires a non-empty value"},
		{[]string{"--db="}, "--db requires a non-empty value"},
		{[]string{"--config="}, "--config requires a non-empty value"},
		{[]string{"--as="}, "--as requires a non-empty value"},
	}
	for _, tc := range cases {
		_, _, err := extractGlobalFlags(tc.args)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("extractGlobalFlags(%q) err = %v, want %q", tc.args, err, tc.want)
		}
	}
}

func TestRunAcceptsLeadingDBFlags(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"--db", "postgres://u@127.0.0.1:1/db", "--as", "alice", "version"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("Run(--db version) = %d, stderr: %q", code, stderr.String())
	}
	if stdout.Len() == 0 {
		t.Error("version stdout is empty")
	}
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"--db"}, nil, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "--db requires a value") {
		t.Fatalf("Run(--db) = %d, stderr: %q", code, stderr.String())
	}
}

func TestNewDBCLIFlags(t *testing.T) {
	got := newDBCLIFlags(globalFlags{dir: "/tmp", verbose: true, db: "d", config: "c", as: "u"})
	want := dbCLIFlags{db: "d", config: "c", as: "u"}
	if got != want {
		t.Errorf("newDBCLIFlags = %+v, want %+v", got, want)
	}
}

func TestDBFlagsTrailing(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		leading dbCLIFlags
		want    dbCLIFlags
		rest    []string
	}{
		{"db ping --db", []string{"ping", "--db", "d"}, dbCLIFlags{}, dbCLIFlags{db: "d"}, []string{"ping"}},
		{"db init --config", []string{"init", "--config=/etc/t.json"}, dbCLIFlags{}, dbCLIFlags{config: "/etc/t.json"}, []string{"init"}},
		{"db init --as", []string{"init", "--env", "TEST", "--as", "u"}, dbCLIFlags{}, dbCLIFlags{as: "u", env: "TEST", envSet: true}, []string{"init"}},
		{"leading preserved", []string{"ping", "--as=u"}, dbCLIFlags{db: "ld"}, dbCLIFlags{db: "ld", as: "u"}, []string{"ping"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, rest, err := dbFlags(tc.args, tc.leading)
			if err != nil {
				t.Fatalf("dbFlags(%q) err = %v", tc.args, err)
			}
			if got != tc.want {
				t.Errorf("flags = %+v, want %+v", got, tc.want)
			}
			if strings.Join(rest, "\x00") != strings.Join(tc.rest, "\x00") {
				t.Errorf("rest = %q, want %q", rest, tc.rest)
			}
		})
	}
}

func TestDBFlagsErrors(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		leading dbCLIFlags
		want    string
	}{
		{"leading plus trailing", []string{"ping", "--db", "d2"}, dbCLIFlags{db: "d1"}, "duplicate flag --db"},
		{"two trailing", []string{"ping", "--db", "d1", "--db=d2"}, dbCLIFlags{}, "duplicate flag --db"},
		{"duplicate config", []string{"ping", "--config", "a", "--config", "b"}, dbCLIFlags{}, "duplicate flag --config"},
		{"duplicate as", []string{"ping", "--as", "a", "--as=b"}, dbCLIFlags{}, "duplicate flag --as"},
		{"missing value", []string{"ping", "--db"}, dbCLIFlags{}, "--db requires a value"},
		{"empty value", []string{"ping", "--config", ""}, dbCLIFlags{}, "--config requires a non-empty value"},
		{"empty equals", []string{"ping", "--as="}, dbCLIFlags{}, "--as requires a non-empty value"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := dbFlags(tc.args, tc.leading)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("dbFlags(%q, %+v) err = %v, want %q", tc.args, tc.leading, err, tc.want)
			}
		})
	}
}
