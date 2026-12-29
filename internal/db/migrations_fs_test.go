package db

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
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
}
