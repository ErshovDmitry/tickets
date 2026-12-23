package store

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestValidateEditFieldsJournalUnsafe(t *testing.T) {
	inputs := []struct {
		name string
		val  string
	}{
		{"ESC", "a\x1b[5mb"},
		{"C1 NEL", "a\u0085b"},
		{"invalid UTF-8", "a\x9bb"},
		{"CR", "a\rb"},
		{"LF", "a\nb"},
	}
	for _, field := range []string{"title", "project"} {
		for _, in := range inputs {
			t.Run(field+"/"+in.name, func(t *testing.T) {
				var err error
				if field == "title" {
					_, err = validateEditTitle(&in.val)
				} else {
					_, err = validateEditProject(&in.val)
				}
				var inv *ErrInvalidJournalInput
				if !errors.As(err, &inv) {
					t.Fatalf("err = %v, want *ErrInvalidJournalInput", err)
				}
				if inv.Field != field {
					t.Errorf("inv.Field = %q, want %q", inv.Field, field)
				}
				if strings.ContainsRune(inv.Error(), '\x1b') || strings.ContainsRune(inv.Error(), '\u0085') {
					t.Errorf("error string replays raw control char: %q", inv.Error())
				}
			})
		}
	}
}

func TestEditUnsafeOldValueCommentRefused(t *testing.T) {
	cases := []struct {
		name  string
		opts  EditOptions
		patch func(body string) string
	}{
		{"old project ESC", EditOptions{Project: new("cleanproj")}, func(b string) string {
			return strings.Replace(b, "- Project (Проект): ", "- Project (Проект): evil\x1b[5m", 1)
		}},
		{"old title ESC", EditOptions{Title: new("New clean title")}, func(b string) string {
			return strings.Replace(b, "# T-0001 · ENH: ", "# T-0001 · ENH: old\x1bt", 1)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, dir := newStore(t)
			if _, err := s.Create(fakeTicket(0)); err != nil {
				t.Fatalf("Create: %v", err)
			}
			var target string
			matches, err := filepath.Glob(filepath.Join(dir, "T-0001-*.md"))
			if err != nil || len(matches) != 1 {
				t.Fatalf("glob: %v %v", matches, err)
			}
			target = matches[0]
			raw, err := os.ReadFile(target)
			if err != nil {
				t.Fatalf("ReadFile: %v", err)
			}
			patched := tc.patch(string(raw))
			if patched == string(raw) {
				t.Fatalf("patch did not apply to file:\n%s", raw)
			}
			if err := os.WriteFile(target, []byte(patched), 0o600); err != nil {
				t.Fatalf("WriteFile: %v", err)
			}

			entriesBefore, err := os.ReadDir(dir)
			if err != nil {
				t.Fatalf("ReadDir: %v", err)
			}
			before, err := os.ReadFile(target)
			if err != nil {
				t.Fatalf("ReadFile before: %v", err)
			}

			_, err = s.Edit(1, tc.opts, "alice")
			var inv *ErrInvalidJournalInput
			if !errors.As(err, &inv) {
				t.Fatalf("Edit err = %v, want *ErrInvalidJournalInput", err)
			}
			if inv.Field != "comment" {
				t.Errorf("inv.Field = %q, want comment", inv.Field)
			}

			entriesAfter, err := os.ReadDir(dir)
			if err != nil {
				t.Fatalf("ReadDir after: %v", err)
			}
			after, err := os.ReadFile(target)
			if err != nil {
				t.Fatalf("ReadFile after: %v", err)
			}
			if len(entriesBefore) != len(entriesAfter) || !reflect.DeepEqual(entryNames(entriesBefore), entryNames(entriesAfter)) {
				t.Errorf("directory entries changed: %v -> %v", entryNames(entriesBefore), entryNames(entriesAfter))
			}
			if !bytes.Equal(before, after) {
				t.Errorf("file changed on refused Edit:\nbefore: %q\nafter: %q", before, after)
			}
			assertNoTmpFiles(t, dir)
		})
	}
}

func entryNames(entries []os.DirEntry) []string {
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names
}
