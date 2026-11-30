package cli

import (
	"io"

	"ticket/internal/domain"
)

// runLogged runs one scoped command with its own logger: the logger opens
// first, the command lifecycle is logged around the dispatch, and a close
// error is reported after the command output without changing the exit code.
// The logger stays off unless --verbose or a non-empty TICKET_LOG is present.
func runLogged(cmd string, args []string, env map[string]string, lang domain.Lang, flagDir string, verbose bool, stdout, stderr io.Writer) int {
	lg, closeLog, err := newLoggerFn(stderr, env, verbose)
	if err != nil {
		_, _ = io.WriteString(stderr, err.Error()+"\n")
		return exitError
	}
	defer func() {
		if cerr := closeLog(); cerr != nil {
			_, _ = io.WriteString(stderr, cerr.Error()+"\n")
		}
	}()
	lg.Info("command.start", "command", cmd)
	return dispatch(cmd, args, env, lang, flagDir, lg, stdout, stderr)
}
