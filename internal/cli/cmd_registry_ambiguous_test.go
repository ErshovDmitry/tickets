package cli_test

// T-0249 CR5: an ambiguous registry match at the registry tier must render
// the localized message (domain.ErrRegistryAmbiguousMatch) — the internal
// wrap text ("paths: ambiguous registry: ...") never reaches stderr.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDispatchAmbiguousRegistryLocalized pins the localized ambiguous-match
// refusal for an ordinary command: two registry entries whose stores share
// one parent dir both match the cwd's ancestor level, so dispatch exits 1
// with the localized message naming the cwd and no internal "paths:" leak.
func TestDispatchAmbiguousRegistryLocalized(t *testing.T) {
	root := regSandbox(t)
	storeA := regMakeStore(t, filepath.Join(root, "proj", "store-a"))
	storeB := regMakeStore(t, filepath.Join(root, "proj", "store-b"))
	regWriteRegistry(t, root,
		regProjectJSON("alpha", storeA, "")+","+regProjectJSON("beta", storeB, ""))
	work := regMakeStore(t, filepath.Join(root, "proj", "sub"))
	t.Chdir(work)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		lang string
		want string
	}{
		{"en", "ticket: ambiguous registry match: " + cwd + "\n"},
		{"ru", "ticket: неоднозначное совпадение в реестре: " + cwd + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.lang, func(t *testing.T) {
			code, stdout, stderr := runRegCLI(t, []string{"list"}, map[string]string{"TICKET_LANG": tt.lang})
			if code != 1 {
				t.Fatalf("list = %d, want 1", code)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if stderr != tt.want {
				t.Errorf("stderr = %q, want %q", stderr, tt.want)
			}
			if strings.Contains(stderr, "paths:") {
				t.Errorf("stderr %q leaks the internal paths prefix", stderr)
			}
		})
	}
}
