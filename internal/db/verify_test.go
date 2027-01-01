package db

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

const (
	signedProbeName   = "0001_core.sql"
	fingerprintHexLen = 40
	embeddedKeyCount  = 2
)

func embeddedRing(t *testing.T) openpgp.EntityList {
	t.Helper()
	ring, err := trustedKeyRing()
	if err != nil {
		t.Fatalf("trusted key ring: %v", err)
	}
	return ring
}

func keyRingFingerprints(ring openpgp.EntityList) map[string]bool {
	out := make(map[string]bool, len(ring))
	for _, entity := range ring {
		out[hex.EncodeToString(entity.PrimaryKey.Fingerprint)] = true
	}
	return out
}

func embeddedTrustedKeyNames(t *testing.T) []string {
	t.Helper()
	entries, err := fs.ReadDir(embeddedTrustedKeys, "trusted_keys")
	if err != nil {
		t.Fatalf("read trusted keys: %v", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func embeddedPair(t *testing.T, name string) (sql, asc []byte) {
	t.Helper()
	sql, err := fs.ReadFile(embeddedMigrations, "migrations/"+name)
	if err != nil {
		t.Fatalf("read migration %s: %v", name, err)
	}
	if asc, err = fs.ReadFile(embeddedSignatures, "migrations_sig/"+name+".asc"); err != nil {
		t.Fatalf("read signature %s: %v", name, err)
	}
	return sql, asc
}

func assertNoOrphanSignatures(t *testing.T, ms []migration) {
	t.Helper()
	entries, err := fs.ReadDir(embeddedSignatures, "migrations_sig")
	if err != nil {
		t.Fatalf("read migrations_sig: %v", err)
	}
	want := make(map[string]bool, len(ms))
	for _, m := range ms {
		want[m.name+".asc"] = true
	}
	for _, entry := range entries {
		if !want[entry.Name()] {
			t.Fatalf("orphan signature %s has no migration", entry.Name())
		}
	}
}

func TestEmbeddedMigrationsSigned(t *testing.T) {
	signed, err := LoadSignedMigrations()
	if err != nil {
		t.Fatalf("LoadSignedMigrations: %v", err)
	}
	plain, err := loadMigrations(embeddedMigrations)
	if err != nil {
		t.Fatalf("loadMigrations: %v", err)
	}
	if len(signed) != len(plain) {
		t.Fatalf("signed migrations = %d, want %d", len(signed), len(plain))
	}
	keys := keyRingFingerprints(embeddedRing(t))
	if names := embeddedTrustedKeyNames(t); len(names) != embeddedKeyCount || len(keys) != embeddedKeyCount {
		t.Fatalf("embedded trusted keys = %d files / %d fingerprints, want %d", len(names), len(keys), embeddedKeyCount)
	}
	for i, m := range signed {
		if m.Name != plain[i].name || m.Version != plain[i].version {
			t.Fatalf("signed[%d] = %s v%d, want %s v%d", i, m.Name, m.Version, plain[i].name, plain[i].version)
		}
		if len(m.SignerFingerprint) != fingerprintHexLen || !keys[m.SignerFingerprint] {
			t.Fatalf("%s: signer fingerprint %q is not an embedded trusted key", m.Name, m.SignerFingerprint)
		}
		if _, err := fs.Stat(embeddedSignatures, "migrations_sig/"+m.Name+".asc"); err != nil {
			t.Fatalf("%s: signature file: %v", m.Name, err)
		}
	}
	assertNoOrphanSignatures(t, plain)
}

func assertMissingSignatureRefused(t *testing.T) {
	t.Helper()
	ms, err := loadMigrations(embeddedMigrations)
	if err != nil {
		t.Fatalf("loadMigrations: %v", err)
	}
	sigFS := fstest.MapFS{}
	for _, m := range ms[1:] {
		asc, err := fs.ReadFile(embeddedSignatures, "migrations_sig/"+m.name+".asc")
		if err != nil {
			t.Fatalf("read signature %s: %v", m.name, err)
		}
		sigFS[m.name+".asc"] = &fstest.MapFile{Data: asc}
	}
	if _, err := attachSignatures(ms, sigFS); err == nil || !strings.Contains(err.Error(), "missing signature") {
		t.Fatalf("missing signature file: err = %v, want missing signature", err)
	}
}

func TestVerifyRejectsTamperedMigration(t *testing.T) {
	ring := embeddedRing(t)
	sql, asc := embeddedPair(t, signedProbeName)
	if _, err := verifyPair(ring, signedProbeName, sql, asc); err != nil {
		t.Fatalf("baseline pair must verify: %v", err)
	}
	tamperedSQL := bytes.Clone(sql)
	tamperedSQL[len(tamperedSQL)/2] ^= 0x01
	tamperedAsc := bytes.Clone(asc)
	tamperedAsc[len(tamperedAsc)/2] ^= 0x01
	for _, tc := range []struct {
		what     string
		sql, asc []byte
	}{
		{"tampered sql", tamperedSQL, asc},
		{"tampered signature", sql, tamperedAsc},
		{"empty signature", sql, nil},
	} {
		_, err := verifyPair(ring, signedProbeName, tc.sql, tc.asc)
		if err == nil || !strings.Contains(err.Error(), "invalid signature for migration "+signedProbeName) {
			t.Fatalf("%s: err = %v, want invalid signature for migration %s", tc.what, err, signedProbeName)
		}
	}
	assertMissingSignatureRefused(t)
}

func TestVerifyPairRejectsNilSigner(t *testing.T) {
	orig := checkDetachedSignature
	t.Cleanup(func() { checkDetachedSignature = orig })
	sql, asc := embeddedPair(t, signedProbeName)
	ring := embeddedRing(t)
	for _, tc := range []struct {
		what   string
		signer *openpgp.Entity
	}{
		{"nil signer", nil},
		{"signer without primary key", &openpgp.Entity{}},
	} {
		checkDetachedSignature = func(openpgp.KeyRing, io.Reader, io.Reader, *packet.Config) (*openpgp.Entity, error) {
			return tc.signer, nil
		}
		if _, err := verifyPair(ring, signedProbeName, sql, asc); err == nil || !strings.Contains(err.Error(), "invalid signature for migration "+signedProbeName) {
			t.Fatalf("%s: err = %v, want invalid signature for migration %s", tc.what, err, signedProbeName)
		}
	}
}

func TestVerifyRejectsSignerNotInKeyRing(t *testing.T) {
	sql, asc := embeddedPair(t, signedProbeName)
	signer, err := verifyPair(embeddedRing(t), signedProbeName, sql, asc)
	if err != nil {
		t.Fatalf("baseline pair must verify: %v", err)
	}
	foreign := 0
	for _, name := range embeddedTrustedKeyNames(t) {
		other, err := readTrustedKey(name)
		if err != nil {
			t.Fatalf("read trusted key %s: %v", name, err)
		}
		if keyRingFingerprints(other)[signer] {
			continue
		}
		foreign++
		if _, err := verifyPair(other, signedProbeName, sql, asc); err == nil {
			t.Fatalf("key %s verified a signature made by %s", name, signer)
		}
	}
	if foreign == 0 {
		t.Fatal("no foreign embedded key to prove the ring is not permissive")
	}
}

func TestVerifyAcceptsOwnerKeySignature(t *testing.T) {
	const (
		fixtureDir  = "testdata/owner_signed"
		fixtureName = "0004_owner_fixture"
	)
	sql, err := os.ReadFile(fixtureDir + "/" + fixtureName + ".sql")
	if err != nil {
		t.Fatalf("read fixture sql: %v", err)
	}
	asc, err := os.ReadFile(fixtureDir + "/" + fixtureName + ".sql.asc")
	if err != nil {
		t.Fatalf("read fixture signature: %v", err)
	}
	fp, err := verifyPair(embeddedRing(t), fixtureName, sql, asc)
	if err != nil {
		t.Fatalf("verify owner-signed fixture: %v", err)
	}
	ownerRing, err := readTrustedKey("owner.asc")
	if err != nil {
		t.Fatalf("read owner key: %v", err)
	}
	agentRing, err := readTrustedKey("agent.asc")
	if err != nil {
		t.Fatalf("read agent key: %v", err)
	}
	if !keyRingFingerprints(ownerRing)[fp] {
		t.Fatal("verified fingerprint is not the owner key")
	}
	if keyRingFingerprints(agentRing)[fp] {
		t.Fatal("verified fingerprint is the agent key, want owner")
	}
	if !keyRingFingerprints(embeddedRing(t))[fp] {
		t.Fatal("verified fingerprint is not in the embedded key ring")
	}
}

func TestMigrateRefusesBeforeAnySQL(t *testing.T) {
	ownerDSN, _ := testDB(t)
	d := openTestDB(t, ownerDSN)
	orig := verifyMigrations
	t.Cleanup(func() { verifyMigrations = orig })
	verifyMigrations = func() error { return errors.New("invalid signature for migration " + signedProbeName) }
	ctx, cancel := context.WithTimeout(context.Background(), integrationTimeout)
	defer cancel()
	if _, err := Migrate(ctx, d); err == nil {
		t.Fatal("Migrate must refuse when signature verification fails")
	}
	var namespace, table bool
	query := "SELECT to_regnamespace('ticket') IS NOT NULL, to_regclass('ticket.schema_migrations') IS NOT NULL"
	if err := d.Pool().QueryRow(ctx, query).Scan(&namespace, &table); err != nil {
		t.Fatalf("probe: %v", err)
	}
	if namespace || table {
		t.Fatalf("verification failure left artifacts: namespace=%v table=%v", namespace, table)
	}
}
