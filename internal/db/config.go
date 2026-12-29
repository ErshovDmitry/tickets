package db

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"runtime"
	"time"
)

const (
	maxConfigBytes = 64 * 1024
	maxConnsLimit  = 64
)

var (
	ErrPasswordInDSN    = errors.New("password in DSN is not allowed")
	ErrConfigInvalid    = errors.New("invalid config")
	ErrConfigPerm       = errors.New("config file permissions too open")
	ErrDSNInvalid       = errors.New("invalid DSN")
	ErrNeedsOwner       = errors.New("operation requires owner")
	ErrPrincipalMissing = errors.New("principal is required")
)

type LabelError struct{ State string }

func (e *LabelError) Error() string { return "environment label not writable" }

type Config struct {
	DSN            string
	Password       string
	As             string
	MaxConns       int32
	ConnectTimeout time.Duration
}

type FileConfig struct {
	DB             string
	DBPassword     string
	As             string
	MaxConns       int32
	ConnectTimeout time.Duration
}

type Sources struct {
	FlagDB, FlagConfig, FlagAs string
	Stdin                      io.Reader
}

func CheckConfigPerm(path string) error {
	if runtime.GOOS == "windows" {
		// WHY: Windows ACLs do not map to POSIX mode bits, so mode&0o077 is not a secrecy check there.
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return ErrConfigInvalid
	}
	if info.Mode().Perm()&0o077 != 0 {
		return ErrConfigPerm
	}
	return nil
}

func LoadFile(path string, stdin io.Reader) (*FileConfig, error) {
	if path == "" {
		return nil, nil
	}
	if path == "-" {
		if stdin == nil {
			return nil, ErrConfigInvalid
		}
		return parseConfig(stdin)
	}
	if err := CheckConfigPerm(path); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, ErrConfigInvalid
	}
	defer func() { _ = f.Close() }()
	return parseConfig(f)
}

func parseConfig(r io.Reader) (*FileConfig, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxConfigBytes+1))
	if err != nil || len(data) > maxConfigBytes {
		return nil, ErrConfigInvalid
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil || fields == nil || !knownKeysOnly(fields) {
		return nil, ErrConfigInvalid
	}
	cfg := &FileConfig{}
	if err := decodeFields(fields, cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func knownKeysOnly(fields map[string]json.RawMessage) bool {
	for key := range fields {
		switch key {
		case "db", "db_password", "as", "max_conns", "connect_timeout":
		default:
			return false
		}
	}
	return true
}

func decodeFields(fields map[string]json.RawMessage, cfg *FileConfig) error {
	pairs := []struct {
		raw json.RawMessage
		dst any
	}{
		{fields["db"], &cfg.DB}, {fields["db_password"], &cfg.DBPassword},
		{fields["as"], &cfg.As}, {fields["max_conns"], &cfg.MaxConns},
	}
	for _, p := range pairs {
		if err := decodeValue(p.raw, p.dst); err != nil {
			return ErrConfigInvalid
		}
	}
	if fields["max_conns"] != nil && (cfg.MaxConns < 1 || cfg.MaxConns > maxConnsLimit) {
		return ErrConfigInvalid
	}
	return decodeTimeout(fields["connect_timeout"], &cfg.ConnectTimeout)
}

func decodeTimeout(raw json.RawMessage, dst *time.Duration) error {
	if raw == nil {
		return nil
	}
	var s string
	if err := decodeValue(raw, &s); err != nil {
		return ErrConfigInvalid
	}
	if s == "" {
		*dst = 0
		return nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return ErrConfigInvalid
	}
	*dst = d
	return nil
}

func decodeValue(raw json.RawMessage, dst any) error {
	// WHY: encoding/json treats JSON null as a no-op on scalars, hiding explicit null from absent keys.
	if raw == nil {
		return nil
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return ErrConfigInvalid
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return ErrConfigInvalid
	}
	return nil
}
