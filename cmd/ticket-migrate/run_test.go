package main

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"ticket/internal/db"
)

const (
	unreachableDSN = "postgres://ticket_app@127.0.0.1:1/tickets?sslmode=disable"
	leakProbe      = "w08b-placeholder"
	passwordDSN    = "postgres://ticket_app:" + leakProbe + "@127.0.0.1:1/tickets?sslmode=disable"
	signatureError = "invalid signature for migration 0001_core.sql"
	usageHint      = "usage: ticket-migrate"
)

type captured struct {
	code           int
	stdout, stderr string
}

func runCapture(args []string, env map[string]string) captured {
	var stdout, stderr bytes.Buffer
	code := run(args, env, &stdout, &stderr)
	return captured{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

type flagCase struct {
	name      string
	args      []string
	wantCode  int
	wantErr   string
	wantOut   string
	wantUsage bool
}

func flagCases() []flagCase {
	return []flagCase{
		{"duplicate --db", []string{"--db", unreachableDSN, "--db", unreachableDSN}, 1, "ticket-migrate: duplicate flag --db", "", false},
		{"duplicate --config", []string{"--db", unreachableDSN, "--config", "a", "--config", "b"}, 1, "ticket-migrate: duplicate flag --config", "", false},
		{"duplicate --prod", []string{"--db", unreachableDSN, "--prod", "--prod"}, 1, "ticket-migrate: duplicate flag --prod", "", false},
		{"duplicate --dry-run", []string{"--db", unreachableDSN, "--dry-run", "--dry-run"}, 1, "ticket-migrate: duplicate flag --dry-run", "", false},
		{"--db without value", []string{"--db"}, 1, "ticket-migrate: flag --db requires a value", "", false},
		{"--db empty value", []string{"--db="}, 1, "ticket-migrate: flag --db requires a value", "", false},
		{"unknown flag", []string{"--nope"}, 1, "ticket-migrate: unknown flag --nope", "", true},
		{"-h", []string{"-h"}, 0, "", usageHint, false},
		{"--help", []string{"--help"}, 0, "", usageHint, false},
		{"--version", []string{"--version"}, 0, "", version, false},
		{"--prod=true", []string{"--prod=true"}, 1, "ticket-migrate: flag --prod takes no value", "", false},
		{"--dry-run=1", []string{"--dry-run=1"}, 1, "ticket-migrate: flag --dry-run takes no value", "", false},
		{"password in flag DSN", []string{"--db", passwordDSN}, 1, "ticket-migrate: password in DSN is not allowed", "", false},
		{"--db swallows next flag", []string{"--db", "--prod"}, 1, "ticket-migrate: invalid DSN", "", false},
	}
}

func checkFlagCase(t *testing.T, tc flagCase) {
	t.Helper()
	got := runCapture(tc.args, nil)
	if got.code != tc.wantCode {
		t.Fatalf("code = %d, want %d", got.code, tc.wantCode)
	}
	if tc.wantErr == "" && got.stderr != "" {
		t.Fatalf("stderr must be empty, got %d bytes", len(got.stderr))
	}
	if tc.wantErr != "" && firstLine(got.stderr) != tc.wantErr {
		t.Fatalf("first stderr line does not match %q", tc.wantErr)
	}
	if tc.wantUsage && !strings.Contains(got.stderr, usageHint) {
		t.Fatalf("stderr must carry the %q hint", usageHint)
	}
	if tc.wantOut == "" && got.stdout != "" {
		t.Fatalf("stdout must be empty, got %d bytes", len(got.stdout))
	}
	if tc.wantOut != "" && (got.stdout == "" || !strings.Contains(got.stdout, tc.wantOut)) {
		t.Fatalf("stdout must contain %q", tc.wantOut)
	}
	if strings.Contains(got.stdout, leakProbe) || strings.Contains(got.stderr, leakProbe) {
		t.Fatal("flag DSN password leaked into the output")
	}
}

func TestRunFlags(t *testing.T) {
	if version == "" {
		t.Fatal("version must be a non-empty string")
	}
	for _, tc := range flagCases() {
		t.Run(tc.name, func(t *testing.T) { checkFlagCase(t, tc) })
	}
}

func TestRunVerifiesBeforeConnecting(t *testing.T) {
	orig := verifyMigrations
	t.Cleanup(func() { verifyMigrations = orig })
	verifyMigrations = func() error { return errors.New(signatureError) }
	got := runCapture([]string{"--db", unreachableDSN}, nil)
	want := "ticket-migrate: " + signatureError + "\n"
	if got.code != 1 || got.stdout != "" || got.stderr != want {
		t.Fatalf("signatures must be checked before the pool: code=%d stdoutEmpty=%v stderrMatches=%v",
			got.code, got.stdout == "", got.stderr == want)
	}
}

func TestRunMasksSecrets(t *testing.T) {
	orig := maskError
	t.Cleanup(func() { maskError = orig })
	var got []string
	maskError = func(err error, secrets ...string) string {
		got = append(got, secrets...)
		return db.MaskError(err, secrets...)
	}
	check := func(t *testing.T, args []string, env map[string]string) {
		t.Helper()
		got = nil
		res := runCapture(args, env)
		if res.code != 1 || res.stdout != "" || res.stderr == "" || !slices.Contains(got, leakProbe) {
			t.Fatalf("secret must reach masking: code=%d stdoutEmpty=%v stderrEmpty=%v secrets=%v",
				res.code, res.stdout == "", res.stderr == "", got)
		}
		if strings.Contains(res.stdout, leakProbe) || strings.Contains(res.stderr, leakProbe) {
			t.Fatal("password leaked into the output")
		}
	}
	for _, key := range []string{"TICKETS_DB_PASSWORD", "PGPASSWORD"} {
		t.Run(key, func(t *testing.T) { check(t, []string{"--db", unreachableDSN}, map[string]string{key: leakProbe}) })
	}
	t.Run("flag DSN", func(t *testing.T) { check(t, []string{"--db", passwordDSN}, nil) })
}

func TestFailMasksSecret(t *testing.T) {
	var stderr bytes.Buffer
	fail(&stderr, errors.New("auth failed for password "+leakProbe), leakProbe)
	out := stderr.String()
	if !strings.Contains(out, "***") || strings.Contains(out, leakProbe) {
		t.Fatalf("secret must be masked, got %q", out)
	}
}
