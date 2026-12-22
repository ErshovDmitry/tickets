package cli

import (
	"fmt"
	"io"

	"ticket/internal/domain"
)

type lockRacedReporter interface {
	LockRaced() bool
}

// WHY: LockRaced alone is insufficient because only a committed mutation
// (exitOK) may add a warning to its output; failed commands already report
// their own error. Printing goes straight to stderr rather than the logger
// (silent without --verbose) or stdout (machine-consumed), keeping the exit
// code and stdout bytes unchanged.
func warnLockRaced(st lockRacedReporter, code int, lang domain.Lang, stdout, stderr io.Writer) {
	if code != exitOK || !st.LockRaced() {
		return
	}
	fmt.Fprintln(stderr, domain.WarnLockRaced(lang))
}
