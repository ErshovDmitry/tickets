package store

import (
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidJournalInput is returned by SetStatus / appendSameStatusLocked
// / archiveOneLocked when either the journal comment or the author ("who")
// value carries a character that cannot live in a one-line journal entry:
// a CR or LF (which would forge an extra entry), any other C0 control or
// DEL, a C1 control, or a malformed UTF-8 byte (which `show` would print
// raw to the terminal). T-0065, widened by T-0010.
//
// Field names the offending input ("comment" or "who"); Value is the
// first 64 bytes of the input, with every control character escaped to a
// visible form so the error message stays single-line, machine-parseable
// and cannot replay the sequence it reports. The store
// is the single source of truth: the CLI also pre-validates (defense in
// depth, T-0065 D2) for a localized user-facing message, but the store
// guard is what actually blocks the injection.
type ErrInvalidJournalInput struct {
	Field string
	Value string
}

// Error renders a one-line, non-UI description suitable for logs and
// internal error returns. The CLI translates this to a localized
// message via the i18n layer (see internal/cli/cmd_set.go).
func (e *ErrInvalidJournalInput) Error() string {
	return fmt.Sprintf("store: journal %s must not contain a line break or control characters (got %q)", e.Field, e.Value)
}

// ErrAmbiguousNumber: more than one ticket file carries the requested
// number. A commit interrupted between the link and the removal of the
// old file leaves both T-NNNN-<new>.md and T-NNNN-<old>.md behind, so
// the number no longer identifies exactly one ticket (T-0157). Use
// errors.Is to test.
var ErrAmbiguousNumber = errors.New("store: ambiguous ticket number")

// AmbiguousNumberError reports a ticket number owned by more than one
// file. Number is the requested number; Paths are the absolute,
// deduplicated, sorted paths of the FOREIGN conflicting files — a
// caller's own just-created file is never listed. The cli prints every
// path on its own line, so the store carries no UI text.
type AmbiguousNumberError struct {
	Number int
	Paths  []string
}

// Error renders the internal (non-UI) description of the conflict.
func (e *AmbiguousNumberError) Error() string {
	return fmt.Sprintf("store: ticket %d has %d files: %s", e.Number, len(e.Paths), strings.Join(e.Paths, ", "))
}

// Unwrap exposes the ErrAmbiguousNumber sentinel.
func (e *AmbiguousNumberError) Unwrap() error { return ErrAmbiguousNumber }

// AlreadyFieldError reports an edit that explicitly passes the value the
// ticket already has for one of its editable fields (T-0187). A single
// unchanged field rejects the WHOLE edit before any write — including a
// mix of changed and unchanged fields — mirroring the no-partial-apply
// rule the same-status set has. Number/Field/Value are carried so the cli
// can render the pinned message without the store spelling out UI text
// (same pattern as AlreadyStatusError). Field is one of the journal field
// names: "title", "type", "priority", "project".
type AlreadyFieldError struct {
	Number int
	Field  string
	Value  string
}

// Error renders the internal (non-UI) description of the rejection.
func (e *AlreadyFieldError) Error() string {
	return fmt.Sprintf("store: ticket %d: %s already %q", e.Number, e.Field, e.Value)
}
