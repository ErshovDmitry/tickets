package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"ticket/internal/domain"
)

// validateJournalInput enforces the T-0065 line-oriented journal invariant: a comment
// or "who" value carrying CR or LF can split a journal line and inject a forged entry,
// so all five journal-write sites (setStatusLocked, appendSameStatusLocked,
// Store.Edit, archiveOneLocked, deleteOneLocked) reject such values up-front. T-0010
// widens the same guard to every character `show` would replay raw into a terminal
// (pentest N-1): the T-0075 C0/DEL contract of domain.ContainsCTL plus the C1 range
// and malformed UTF-8, which ContainsCTL deliberately leaves out.
//
// Returns *ErrInvalidJournalInput{Field: "comment"|"who"} on the first violation, nil
// on success. Empty values are allowed (same-status set uses an empty comment by
// design).
func validateJournalInput(comment, who string) error {
	if JournalUnsafe(comment) {
		return &ErrInvalidJournalInput{Field: "comment", Value: preview(comment)}
	}
	if JournalUnsafe(who) {
		return &ErrInvalidJournalInput{Field: "who", Value: preview(who)}
	}
	return nil
}

// C1 control range (0x80–0x9F): ESC-prefixed sequences have a single-byte form
// here (CSI is 0x9B), and domain.ContainsCTL stops at DEL by contract.
const (
	c1Min = 0x80
	c1Max = 0x9F
)

// JournalUnsafe reports whether v cannot be written into a journal comment or author
// field verbatim: a C0 control character or DEL (the domain.ContainsCTL contract), a
// C1 control, or a byte sequence that is not valid UTF-8 (a raw 0x9B arrives here as
// an invalid byte, not as a rune). The store's write paths and the CLI's pre-dispatch
// TICKET_WHO check share this predicate, so the rule exists once (T-0010).
func JournalUnsafe(v string) bool {
	if domain.ContainsCTL(v) || !utf8.ValidString(v) {
		return true
	}
	for _, r := range v {
		if r >= c1Min && r <= c1Max {
			return true
		}
	}
	return false
}

// preview returns the first 64 bytes of s with every control character escaped to a
// visible form, so the error message stays a single printable line and cannot replay
// the sequence it reports (matching the store's one-line error contract).
func preview(s string) string {
	const max = 64
	if len(s) > max {
		s = s[:max] + "..."
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\n':
			b.WriteString(`\n`)
		case r < 0x20 || r == 0x7F || (r >= c1Min && r <= c1Max):
			fmt.Fprintf(&b, `\x%02x`, r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// SetStatus mutates ticket n to next, appending a journal entry. The filesystem
// sequence (under the per-store advisory lock) is:
//
//  1. Lstat(target). Existence => *CollisionError (carries Target).
//  2. Write the rendered body to a same-directory .tmp file; Sync, Close.
//  3. Link the .tmp to target — an atomic no-replace commit. If the target appeared
//     since the Lstat fast-path (an out-of-lock agent), linkFile fails with fs.ErrExist
//     => *CollisionError; any other failure => "store: link commit: %w"; both join
//     removeTmp(tmp) as cleanup. After a successful link tmp and target share one
//     inode, so the tmp name is removed via the removeTmp hook (NOT the removeFile
//     hook); a removal failure triggers a rollback (removeFile(target)) plus a
//     best-effort tmp-removal retry; a failed retry is joined with the tmp-removal
//     error.
//  4. os.Remove(old). ENOENT => success: the old file is already gone (e.g. removed by
//     a lockless external agent), so the success invariant — ONLY the new file remains
//     — already holds; rolling back would delete the only remaining copy. Any other
//     failure => rollback (os.Remove(target)); failures => errors.Join(removeOldErr,
//     rollbackErr, breach).
//
// A same-status set with a non-empty comment takes the journal-only path of
// appendSameStatusLocked instead: the file name and directory never change, one
// From==To journal entry is appended, and the commit is a rename-over through the
// renameFile hook (see there for the POSIX/Windows semantics and the lost-update-window
// caveat). Same-status without a comment stays the "already in status" error.
//
// On success the on-disk state contains ONLY the new file. The link commit is atomic
// no-replace on POSIX (link(2) fails with EEXIST) and on Windows (CreateHardLink fails
// with ERROR_ALREADY_EXISTS, mapped by Go to fs.ErrExist). Windows caveat: hard links
// require NTFS; on FAT/exFAT volumes the commit fails loudly rather than risking data
// loss.
//
// On success the full path of the new file (an archived ticket kept at done/closed
// stays under archive/) plus non-fatal parse warnings for the mutated file (e.g. merged
// duplicate "## Journal", T-0070) are returned; error paths return nil warnings.
//
// Mutations on a read-only Store (NewReadOnly) are rejected by withLock with
// ErrReadOnly.
func (s *Store) SetStatus(n int, next domain.Status, who, comment string) (string, []ParseWarning, error) {
	var target string
	var warnings []ParseWarning
	err := s.withLock(func() error {
		var serr error
		target, warnings, serr = s.setStatusLocked(n, next, who, comment)
		return serr
	})
	if err != nil {
		return "", nil, err
	}
	return target, warnings, nil
}

// setStatusLocked assumes the per-store advisory lock is held. It returns the committed
// new file's path plus parse warnings (nil on error).
func (s *Store) setStatusLocked(n int, next domain.Status, who, comment string) (string, []ParseWarning, error) {
	// T-0065: reject CR/LF in journal inputs BEFORE any read or rename — the comment/who
	// are written verbatim into a line-oriented journal format, so an embedded newline is
	// a forged-entry injection vector.
	if err := validateJournalInput(comment, who); err != nil {
		return "", nil, err
	}
	// T-0157: an ambiguous number (a crashed commit left <old> and <new> behind) is
	// refused before any read, journal append, tmp write or rename — mutating an
	// arbitrary first match would fix the wrong ticket.
	files, err := s.findAllNumberStrict(n, "store.set.failure")
	if err != nil {
		return "", nil, err
	}
	if len(files) == 0 {
		return "", nil, ErrNotFound
	}
	// T-0074: route on file names alone, never parsing a body first. A same-number file at
	// a different status (even a foreign one with a broken H1) must surface as a collision
	// before any read, so a bad target-status body can never mask the collision gate.
	nextFile, cur, haveNext, haveCur := routeStatusFiles(files, next)
	if haveNext {
		return s.sameStatusSetLocked(n, next, nextFile, haveCur, who, comment)
	}
	// No target-status file: transition from the other-status file. len(files) > 0 and
	// haveNext == false guarantee haveCur.
	return s.moveStatusLocked(n, next, cur, who, comment)
}

// WHY: T-0006 — setStatusLocked exceeded the function-size gate; routing on
// file names alone is its own step: it picks the FIRST file already carrying
// the target status and the FIRST file at any other status.
func routeStatusFiles(files []locatedFile, next domain.Status) (nextFile, cur locatedFile, haveNext, haveCur bool) {
	for i := range files {
		f := files[i]
		if f.Status == next {
			if !haveNext {
				nextFile, haveNext = f, true
			}
		} else if !haveCur {
			cur, haveCur = f, true
		}
	}
	return nextFile, cur, haveNext, haveCur
}

// WHY: T-0006 — the same-status branch of setStatusLocked, split out for the
// function-size gate: a second same-number file is a collision, an empty
// comment is the "already in status" error, anything else journals in place.
func (s *Store) sameStatusSetLocked(n int, next domain.Status, nextFile locatedFile, haveCur bool, who, comment string) (string, []ParseWarning, error) {
	if haveCur {
		s.Logger().Error("store.set.failure", "number", n, "to", next, "stage", "collision")
		return "", nil, &CollisionError{Target: filepath.Join(nextFile.dir, nextFile.Name)}
	}
	if comment == "" {
		s.Logger().Error("store.set.failure", "number", n, "to", next, "stage", "already")
		return "", nil, &AlreadyStatusError{Number: n, Status: next}
	}
	return s.appendSameStatusLocked(n, nextFile.fileEntry, nextFile.dir, who, comment)
}

// WHY: T-0006 — the cross-status branch of setStatusLocked, split out for the
// function-size gate: the new file is written to targetDir and the old one
// removed, so on success ONLY the new file remains.
func (s *Store) moveStatusLocked(n int, next domain.Status, cur locatedFile, who, comment string) (string, []ParseWarning, error) {
	// Determine target directory: reopen from archive stays in archive, done/closed from
	// main stays in main.
	targetDir := cur.dir
	if next == domain.StatusOpen || next == domain.StatusWip {
		targetDir = s.Dir // reopen always goes to main
	}
	target := filepath.Join(targetDir, domain.Filename(n, next))
	if err := s.ensureTargetFree(n, next, target); err != nil {
		return "", nil, err
	}
	rendered, warnings, oldStatus, err := s.renderStatusMove(cur, next, who, comment)
	if err != nil {
		return "", nil, err
	}
	tmpPath, werr := s.writeTmp(n, next, rendered, targetDir)
	if werr != nil {
		s.Logger().Error("store.set.failure", "number", n, "to", next, "stage", "tmp")
		return "", nil, werr
	}
	if err := s.linkAndDropTmp(n, next, target, tmpPath); err != nil {
		return "", nil, err
	}
	return s.finishStatusMove(n, next, cur, oldStatus, target, warnings)
}

// WHY: T-0006 — the pre-write collision gate of setStatusLocked, split out for
// the function-size gate: the target name must not exist yet, and a stat
// failure other than ENOENT is an error, never a pass.
func (s *Store) ensureTargetFree(n int, next domain.Status, target string) error {
	_, lerr := os.Lstat(target)
	if lerr == nil {
		s.Logger().Error("store.set.failure", "number", n, "to", next, "stage", "collision")
		return &CollisionError{Target: target}
	}
	if !errors.Is(lerr, fs.ErrNotExist) {
		return fmt.Errorf("store: lstat target: %w", lerr)
	}
	return nil
}

// WHY: T-0006 — the read+render step of setStatusLocked, split out for the
// function-size gate; the old status comes from the file name (V16).
func (s *Store) renderStatusMove(cur locatedFile, next domain.Status, who, comment string) ([]byte, []ParseWarning, domain.Status, error) {
	old := filepath.Join(cur.dir, cur.Name)
	tk, _, unknown, rerr := readTicketFile(old, cur.Number)
	if rerr != nil {
		return nil, nil, "", fmt.Errorf("store: read %s: %w", cur.Name, rerr)
	}
	warnings := journalDupWarnings(cur.Name, tk)
	oldStatus := cur.Status // filename-derived; body status is untrusted (V16)
	tk.Status = next
	tk.Journal = append(tk.Journal, domain.JournalEntry{
		From:    oldStatus,
		To:      next,
		Comment: comment,
		Who:     who,
		At:      time.Now(),
	})

	s.stampTool(tk)
	rendered, rerr := domain.Render(tk, unknown)
	if rerr != nil {
		return nil, nil, "", fmt.Errorf("store: render: %w", rerr)
	}
	return rendered, warnings, oldStatus, nil
}

// WHY: T-0006 — the commit step of setStatusLocked, split out for the
// function-size gate: tmpPath is committed as target with an atomic no-replace
// link and the tmp name dropped. tmp and target share one inode after the link, so the tmp name
// goes through the removeTmp hook, NOT the removeFile hook (the swapRemove call-count
// stays at remove-old + rollback). A removal failure rolls back the committed target
// (removeFile) and retries the tmp removal best-effort; a failed retry is joined with
// the tmp-removal error.
func (s *Store) linkAndDropTmp(n int, next domain.Status, target, tmpPath string) error {
	if lerr := linkFile(tmpPath, target); lerr != nil {
		// Cleanup may itself fail; join both.
		if errors.Is(lerr, fs.ErrExist) {
			lerr = &CollisionError{Target: target}
		} else {
			lerr = fmt.Errorf("store: link commit: %w", lerr)
		}
		s.Logger().Error("store.set.failure", "number", n, "to", next, "stage", "link")
		cleanup := removeTmp(tmpPath)
		return errors.Join(lerr, cleanup)
	}
	if rerr := removeTmp(tmpPath); rerr != nil {
		// The commit already happened (target holds the new status); roll it back by removing
		// the target.
		s.Logger().Error("store.set.failure", "number", n, "to", next, "stage", "tmp")
		tmpErr := fmt.Errorf("store: remove tmp %s: %w", tmpPath, rerr)
		if rbErr := removeFile(target); rbErr != nil {
			return errors.Join(tmpErr, fmt.Errorf("rollback remove %s: %w", target, rbErr))
		}
		// Rollback succeeded: retry the tmp removal best-effort; a failed retry is joined
		// with the original tmp-removal error.
		if retryErr := removeTmp(tmpPath); retryErr != nil {
			tmpErr = errors.Join(tmpErr, retryErr)
		}
		return tmpErr
	}
	return nil
}

// WHY: T-0006 — the remove-old step of setStatusLocked, split out for the
// function-size gate; it reports the committed target plus the parse warnings
// of the mutated file (nil warnings on error).
func (s *Store) finishStatusMove(n int, next domain.Status, cur locatedFile, oldStatus domain.Status, target string, warnings []ParseWarning) (string, []ParseWarning, error) {
	old := filepath.Join(cur.dir, cur.Name)
	if rerr := removeFile(old); rerr != nil {
		if errors.Is(rerr, fs.ErrNotExist) {
			// The old file vanished after the successful commit (an out-of-lock agent). The
			// invariant "ONLY the new file remains" already holds, so this is success; a
			// rollback here would delete the only remaining ticket file.
			s.Logger().Info("store.set.commit", "number", n, "from", oldStatus, "to", next, "path", target)
			return target, warnings, nil
		}
		s.Logger().Error("store.set.failure", "number", n, "to", next, "stage", "old")
		// Try to roll back: remove target.
		rbErr := removeFile(target)
		if rbErr != nil {
			return "", nil, errors.Join(
				fmt.Errorf("remove old %s: %w", cur.Name, rerr),
				fmt.Errorf("rollback remove %s: %w", target, rbErr),
				errors.New("invariant breach: old+new coexist"),
			)
		}
		// Rollback succeeded: surface the original error. A single-arg errors.Join would add
		// a pointless wrapper layer (wave-1 #4).
		return "", nil, fmt.Errorf("remove old %s: %w", cur.Name, rerr)
	}
	s.Logger().Info("store.set.commit", "number", n, "from", oldStatus, "to", next, "path", target)
	return target, warnings, nil
}
