package cli

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"ticket/internal/domain"
	"ticket/internal/store"
)

func TestArchiveAndWriteErrorMapInvalidJournalInput(t *testing.T) {
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	journalErr := &store.ErrInvalidJournalInput{Field: "comment", Value: `bad\nvalue`}
	for _, lang := range []domain.Lang{domain.LangRU, domain.LangEN} {
		t.Run(string(lang), func(t *testing.T) {
			for _, wrapped := range []bool{false, true} {
				err := error(journalErr)
				if wrapped {
					err = fmt.Errorf("store write failed: %w", err)
				}
				var stderr bytes.Buffer
				if rc := archiveError(&stderr, lang, "1", err); rc != exitError {
					t.Errorf("archiveError(wrapped=%v) rc = %d, want %d", wrapped, rc, exitError)
				}
				if want := domain.ErrJournalNewline(lang) + "\n"; stderr.String() != want {
					t.Errorf("archiveError(wrapped=%v) stderr = %q, want %q", wrapped, stderr.String(), want)
				}

				stderr.Reset()
				if rc := writeError(st, &stderr, lang, "1", "", err); rc != exitError {
					t.Errorf("writeError(wrapped=%v) rc = %d, want %d", wrapped, rc, exitError)
				}
				if want := domain.ErrJournalNewline(lang) + "\n"; stderr.String() != want {
					t.Errorf("writeError(wrapped=%v) stderr = %q, want %q", wrapped, stderr.String(), want)
				}
			}
		})
	}
}

func TestArchiveErrorCollisionBranch(t *testing.T) {
	var stderr bytes.Buffer
	rc := archiveError(&stderr, domain.LangEN, "1", &store.CollisionError{Target: "/tmp/T-0002-open.md"})
	want := domain.ErrFileAlreadyExists(domain.LangEN, "/tmp/T-0002-open.md") + "\n"
	if rc != exitError || stderr.String() != want {
		t.Fatalf("archiveError(collision) = %d, %q; want %d, %q", rc, stderr.String(), exitError, want)
	}
}

func TestArchiveAndWriteErrorDoNotSwallowOtherErrors(t *testing.T) {
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"read-only", store.ErrReadOnly, domain.ErrReadOnly(domain.LangEN) + "\n"},
		{"plain", errors.New("plain failure"), "ticket: plain failure\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer
			if rc := archiveError(&stderr, domain.LangEN, "1", tc.err); rc != exitError {
				t.Fatalf("archiveError rc = %d, want %d", rc, exitError)
			}
			if stderr.String() != tc.want {
				t.Errorf("archiveError stderr = %q, want %q", stderr.String(), tc.want)
			}

			stderr.Reset()
			if rc := writeError(st, &stderr, domain.LangEN, "1", "", tc.err); rc != exitError {
				t.Fatalf("writeError rc = %d, want %d", rc, exitError)
			}
			if stderr.String() != tc.want {
				t.Errorf("writeError stderr = %q, want %q", stderr.String(), tc.want)
			}
		})
	}
}
