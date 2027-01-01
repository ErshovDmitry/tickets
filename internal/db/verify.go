package db

import (
	"bytes"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"

	"github.com/ProtonMail/go-crypto/openpgp"
)

//go:embed trusted_keys/*.asc
var embeddedTrustedKeys embed.FS

//go:embed migrations_sig/*.asc
var embeddedSignatures embed.FS

// WHY: signatures live outside migrations/ because //go:embed migrations/*.sql in migrate.go must stay a pure SQL set; a foreign or missing signature must refuse before any SQL, so every failure is an error and no key or signature is ever skipped.
type SignedMigration struct {
	Version           int
	Name              string
	SQL               []byte
	SignerFingerprint string
}

func trustedKeyRing() (openpgp.EntityList, error) {
	entries, err := fs.ReadDir(embeddedTrustedKeys, "trusted_keys")
	if err != nil {
		return nil, fmt.Errorf("read trusted keys: %w", err)
	}
	ring := openpgp.EntityList{}
	for _, entry := range entries {
		entities, err := readTrustedKey(entry.Name())
		if err != nil {
			return nil, err
		}
		ring = append(ring, entities...)
	}
	if len(ring) == 0 {
		return nil, errors.New("no trusted keys embedded")
	}
	return ring, nil
}

func readTrustedKey(name string) (openpgp.EntityList, error) {
	body, err := fs.ReadFile(embeddedTrustedKeys, "trusted_keys/"+name)
	if err != nil {
		return nil, fmt.Errorf("read trusted key %s: %w", name, err)
	}
	entities, err := openpgp.ReadArmoredKeyRing(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("parse trusted key %s: %w", name, err)
	}
	return entities, nil
}

// WHY: package-level seam lets tests cover the nil-signer guard that the OpenPGP library never returns.
var checkDetachedSignature = openpgp.CheckArmoredDetachedSignature

func verifyPair(ring openpgp.EntityList, name string, sql, asc []byte) (string, error) {
	signer, err := checkDetachedSignature(ring, bytes.NewReader(sql), bytes.NewReader(asc), nil)
	if err != nil || signer == nil || signer.PrimaryKey == nil {
		return "", fmt.Errorf("invalid signature for migration %s", name)
	}
	return hex.EncodeToString(signer.PrimaryKey.Fingerprint), nil
}

func attachSignatures(ms []migration, sigFS fs.FS) ([]SignedMigration, error) {
	out := make([]SignedMigration, 0, len(ms))
	for _, m := range ms {
		asc, err := fs.ReadFile(sigFS, m.name+".asc")
		if err != nil {
			return nil, fmt.Errorf("missing signature for migration %s", m.name)
		}
		ring, err := trustedKeyRing()
		if err != nil {
			return nil, err
		}
		sql := []byte(m.sql)
		fingerprint, err := verifyPair(ring, m.name, sql, asc)
		if err != nil {
			return nil, err
		}
		out = append(out, SignedMigration{Version: m.version, Name: m.name, SQL: sql, SignerFingerprint: fingerprint})
	}
	return out, nil
}

func LoadSignedMigrations() ([]SignedMigration, error) {
	ms, err := loadMigrations(embeddedMigrations)
	if err != nil {
		return nil, err
	}
	sigFS, err := fs.Sub(embeddedSignatures, "migrations_sig")
	if err != nil {
		return nil, fmt.Errorf("migrations_sig: %w", err)
	}
	return attachSignatures(ms, sigFS)
}

func VerifyMigrations() error {
	_, err := LoadSignedMigrations()
	return err
}

// WHY: package-level var lets tests assert the refusal happens before any SQL without changing production behaviour.
var verifyMigrations = VerifyMigrations
