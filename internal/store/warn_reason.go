package store

import (
	"errors"
	"io/fs"
)

// ParseWarning reasons. A reason is a fixed, machine-readable enum that
// names why a ticket file could not be used; it is assigned by the
// producer of the warning and never derived from ticket content, so it
// carries no ticket text and no secrets.
const (
	reasonIOError        = "io-error"
	reasonH1Mismatch     = "h1-mismatch"
	reasonNotRegularFile = "not-regular-file"
	reasonNotReadable    = "not-readable"
	reasonBadName        = "bad-name"
	reasonFileSwapped    = "file-swapped"
	reasonEmptyFile      = "empty-file"
	reasonJournalDup     = "journal-dup"
	reasonDirRead        = "dir-read"
	reasonArchiveDir     = "archive-dir"
	reasonDeletedDir     = "deleted-dir"
	reasonParse          = "parse"
	// normalize guard and skip codes (T-0125). Their files are parsed but
	// deliberately left byte-identical, so they never reach reasonOf.
	reasonUnrecognizedMeta = "unrecognized-meta"
	reasonIncompleteMeta   = "incomplete-meta"
	reasonReadOnlyTarget   = "read-only-target"
	// reasonStatusFromName reports a body status that disagrees with the
	// file name: the name wins and the file is still rewritten (not a skip).
	reasonStatusFromName = "status-from-name"
	// reasonRestoreAttrs reports a rename that succeeded while the platform
	// attributes could not be restored — the file IS new on disk, so it must
	// not share the read-only skip code.
	reasonRestoreAttrs = "restore-attrs"
)

// reasonOf maps an error raised while reading a ticket file to its
// reason. It walks the error chain (errors.Is / errors.As, so a wrapped
// cause still maps — Context7 /golang/go: %w creates Unwrap, %v does
// not) and falls back to reasonParse for an error it does not know.
// That fallback has no current producer: bad-name, journal-dup and
// dir-read are always assigned by their producer, never derived here.
func reasonOf(err error) string {
	switch {
	case errors.Is(err, errFileSwapped):
		return reasonFileSwapped
	case errors.Is(err, errEmptyTicket):
		return reasonEmptyFile
	case errors.Is(err, errNotRegularFile):
		return reasonNotRegularFile
	case errors.Is(err, errNotReadable):
		return reasonNotReadable
	}
	if _, ok := errors.AsType[*h1MismatchError](err); ok {
		return reasonH1Mismatch
	}
	if _, ok := errors.AsType[*fs.PathError](err); ok {
		return reasonIOError
	}
	return reasonParse
}

// archiveReason is reasonOf for the protected archive/ directory: an
// invalid archive path keeps its own reason, and an OS-level failure
// there is its own read problem rather than a ticket parse issue.
func archiveReason(err error) string {
	if errors.Is(err, ErrArchiveInvalid) {
		return reasonArchiveDir
	}
	if _, ok := errors.AsType[*fs.PathError](err); ok {
		return reasonIOError
	}
	return reasonOf(err)
}

// deletedReason is archiveReason for the protected deleted/ directory
// (T-0189): an invalid deleted path keeps its own reason, and an
// OS-level failure there is its own read problem, not a ticket parse
// issue.
func deletedReason(err error) string {
	if errors.Is(err, ErrDeletedInvalid) {
		return reasonDeletedDir
	}
	if _, ok := errors.AsType[*fs.PathError](err); ok {
		return reasonIOError
	}
	return reasonOf(err)
}

// WHY: fail-closed probe verdict — a denied source and any failure of the probe itself share one reason assigned before the open (acceptance 34).
var errNotReadable = &parseErr{msg: "not readable"}
