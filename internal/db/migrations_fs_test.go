package db

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"strings"
	"testing"
)

func TestEmbeddedMigrationsLoad(t *testing.T) {
	got, err := loadMigrations(embeddedMigrations)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 || got[0].name != "0001_core.sql" {
		t.Fatalf("unexpected migrations: %d", len(got))
	}
	for i, m := range got {
		raw, err := fs.ReadFile(embeddedMigrations, "migrations/"+m.name)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		if m.version != i+1 || m.checksum == "" || m.sql != string(raw) || m.checksum != hex.EncodeToString(sum[:]) {
			t.Fatalf("bad migration %d (%s)", i, m.name)
		}
	}
	assertEmbeddedSignatureSet(t, got)
}

func assertEmbeddedSignatureSet(t *testing.T, ms []migration) {
	t.Helper()
	entries, err := fs.ReadDir(embeddedSignatures, "migrations_sig")
	if err != nil {
		t.Fatal(err)
	}
	signed := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".asc") {
			t.Fatalf("unexpected file in migrations_sig: %s", entry.Name())
		}
		signed[strings.TrimSuffix(entry.Name(), ".asc")] = true
	}
	if len(signed) != len(ms) {
		t.Fatalf("signature files = %d, migrations = %d", len(signed), len(ms))
	}
	for _, m := range ms {
		if !signed[m.name] {
			t.Fatalf("migration %s has no embedded signature", m.name)
		}
	}
}
