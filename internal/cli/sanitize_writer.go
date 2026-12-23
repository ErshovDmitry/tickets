package cli

import (
	"io"

	"ticket/internal/domain"
)

// WHY: Run wraps stdout/stderr once so text modes are escaped; JSON emitters keep the encoding/json contract via withoutSanitize.
type sanitizeWriter struct {
	w io.Writer
}

func newSanitizeWriter(w io.Writer) io.Writer {
	return &sanitizeWriter{w: w}
}

// WHY: escaping runs per Write with no state, and every current caller writes
// whole lines or whole chunks; a multi-byte rune split across two Writes would
// degrade to \xNN, which is safe (never a raw control rune).
func (s *sanitizeWriter) Write(p []byte) (int, error) {
	escaped := domain.EscapeControl(string(p))
	n, err := s.w.Write([]byte(escaped))
	if err != nil {
		return 0, err
	}
	if n != len(escaped) {
		return 0, io.ErrShortWrite
	}
	return len(p), nil
}

func withoutSanitize(w io.Writer) io.Writer {
	if s, ok := w.(*sanitizeWriter); ok {
		return s.w
	}
	return w
}
