package db

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

func skipName(name string) bool {
	return name == "" || name == "." || strings.Contains(name, "/") || len(name) > 64
}
func TestLoadMigrationsSortsAndHashes(t *testing.T) {
	got, err := loadMigrations(fstest.MapFS{
		"migrations/0002_b.sql": &fstest.MapFile{Data: []byte("SELECT 2;")},
		"migrations/0001_a.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
	})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("SELECT 1;"))
	if len(got) != 2 || got[0].version != 1 || got[0].name != "0001_a.sql" || got[1].name != "0002_b.sql" || got[0].checksum != hex.EncodeToString(sum[:]) || got[0].sql != "SELECT 1;" {
		t.Fatalf("unexpected: %+v", got)
	}
	for i, c := range []struct {
		fsys fstest.MapFS
		want string
	}{
		{fstest.MapFS{"migrations/0001_a.sql": {}, "migrations/0001_b.sql": {}}, "0001_b.sql"},
		{fstest.MapFS{"migrations/0001_a.sql": {}, "migrations/0003_c.sql": {}}, "expected 2, got 3"},
		{fstest.MapFS{"migrations/abcd_a.sql": {}}, "invalid migration filename"},
	} {
		if _, err := loadMigrations(c.fsys); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("case %d: err = %v, want %q", i, err, c.want)
		}
	}
}
func FuzzLoadMigrations(f *testing.F) {
	f.Add("0001_core.sql", "SELECT 1;")
	f.Fuzz(func(t *testing.T, name, body string) {
		if skipName(name) {
			return
		}
		out, err := loadMigrations(fstest.MapFS{"migrations/" + name: &fstest.MapFile{Data: []byte(body)}})
		if err != nil {
			return
		}
		sum := sha256.Sum256([]byte(body))
		if len(out) != 1 || out[0].sql != body || out[0].checksum != hex.EncodeToString(sum[:]) {
			t.Fatalf("round-trip mismatch: %+v", out)
		}
	})
}
func FuzzMigrationFilename(f *testing.F) {
	f.Add("0001_core.sql")
	f.Fuzz(func(t *testing.T, name string) {
		if skipName(name) {
			return
		}
		_, _ = loadMigrations(fstest.MapFS{"migrations/" + name: {}})
	})
}

func TestMigrateRejectsNilDB(t *testing.T) {
	if _, err := Migrate(context.Background(), nil); !errors.Is(err, ErrDSNInvalid) {
		t.Fatalf("Migrate(nil db): err = %v, want ErrDSNInvalid", err)
	}
}

func TestMigrationsDirHasNoSignatures(t *testing.T) {
	entries, err := os.ReadDir("migrations")
	if err != nil {
		t.Fatalf("read migrations dir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".asc") {
			t.Fatalf("signature file %s in migrations/ breaks loadMigrations", entry.Name())
		}
	}
	if _, err := loadMigrations(os.DirFS(".")); err != nil {
		t.Fatalf("loadMigrations on the real directory: %v", err)
	}
}
