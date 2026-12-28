//go:build windows

package store

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenNoFollowBlock_AllowsRemoveWhileOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "T-0001-open.md")
	const body = "# T-0001 · BUG: remove while open\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := openNoFollowBlock(path)
	if err != nil {
		t.Fatalf("openNoFollowBlock: %v", err)
	}
	if err := os.Remove(path); err != nil {
		f.Close()
		t.Fatalf("remove while handle open: %v", err)
	}
	data, rerr := io.ReadAll(f)
	if cerr := f.Close(); rerr != nil {
		t.Fatalf("read from open handle: %v", rerr)
	} else if cerr != nil {
		t.Fatalf("close: %v", cerr)
	}
	if string(data) != body {
		t.Errorf("read body = %q, want %q", data, body)
	}
	if _, statErr := os.Lstat(path); !os.IsNotExist(statErr) {
		t.Errorf("path still exists after remove: %v", statErr)
	}
}
