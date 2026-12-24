package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ticket/internal/domain"
	"ticket/internal/store"
)

func TestNewProjectCTL(t *testing.T) {
	for _, lang := range []domain.Lang{domain.LangEN, domain.LangRU} {
		t.Run(string(lang), func(t *testing.T) {
			assertNewProjectCTLNegatives(t, lang)
			assertNewProjectCTLPositives(t, lang)
		})
	}
}

func assertNewProjectCTLNegatives(t *testing.T, lang domain.Lang) {
	t.Helper()
	negatives := []struct {
		name    string
		project string
		useArg  bool
	}{
		{"C1_raw_0x9B_flag", "p\x9bq", true},
		{"C1_rune_U+009B_flag", "p\u009bq", true},
		{"invalid_UTF8_flag", "p\xffq", true},
		{"LF_flag", "p\nq", true},
		{"C1_inherited_default", "p\x9bq", false},
	}
	for _, tc := range negatives {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			st, err := store.New(tmpDir)
			if err != nil {
				t.Fatal(err)
			}
			defProject := "prj"
			args := []string{"x"}
			if tc.useArg {
				args = append(args, "-P", tc.project)
			} else {
				defProject = tc.project
			}
			var stdout, stderr bytes.Buffer
			rc := cmdNew(st, args, "test", defProject, lang, &stdout, &stderr)
			if rc != exitError {
				t.Fatalf("cmdNew rc = %d, want %d; stderr: %q", rc, exitError, stderr.String())
			}
			wantStderr := domain.ErrEditFieldNewline(lang) + "\n"
			if stderr.String() != wantStderr {
				t.Fatalf("stderr = %q, want %q", stderr.String(), wantStderr)
			}
			if stdout.Len() != 0 {
				t.Fatalf("stdout = %q, want empty", stdout.String())
			}
			entries, err := os.ReadDir(tmpDir)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if strings.HasSuffix(e.Name(), ".md") {
					t.Fatalf("ticket file created despite unsafe project: %s", e.Name())
				}
			}
		})
	}
}

func assertNewProjectCTLPositives(t *testing.T, lang domain.Lang) {
	t.Helper()
	positives := []struct {
		name       string
		project    string
		wantHeader string
	}{
		{"unicode", "проект-ёж", projectHeaderLine(lang, "проект-ёж")},
		{"TAB_allowed", "p\tq", projectHeaderLine(lang, "p\tq")},
	}
	for _, tc := range positives {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			st, err := store.New(tmpDir)
			if err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			rc := cmdNew(st, []string{"x", "-P", tc.project}, "test", "prj", lang, &stdout, &stderr)
			if rc != exitOK {
				t.Fatalf("cmdNew rc = %d, want %d; stderr: %q", rc, exitOK, stderr.String())
			}
			files, _ := filepath.Glob(filepath.Join(tmpDir, "T-*.md"))
			if len(files) != 1 {
				t.Fatalf("created files = %v, want 1", files)
			}
			data, err := os.ReadFile(files[0])
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), tc.wantHeader+"\n") {
				t.Fatalf("file missing header %q:\n%s", tc.wantHeader, data)
			}
		})
	}
}

func projectHeaderLine(lang domain.Lang, project string) string {
	if lang == domain.LangRU {
		return "- Project (Проект): " + project
	}
	return "- Project: " + project
}
