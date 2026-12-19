# Mutation testing

## Installation

The version pin lives in `scripts/mutation.sh`: the `GREMLINS_VERSION` and `INSTALL_CMD` constants there are the single source of truth, so this guide deliberately does not repeat a version number. The script itself prints the current install commands:

```bash
./scripts/mutation.sh --help
```

The help output prints both install commands, built from `GREMLINS_VERSION` and `INSTALL_CMD`: one for the case where `GOBIN` is unset **or empty** — installing into `./.cache/gobin` — and one for the case where `GOBIN` is set **and non-empty** — installing into `$GOBIN`.

Install gremlins into the directory the script launches it from; the commands run from the repository root (the script changes into it and resolves the binary relative to the root). `GOBIN` must be an absolute path, otherwise `go install` refuses: `cannot install, GOBIN must be an absolute path`.

If `GOBIN` is unset **or empty**, the script reads `./.cache/gobin/gremlins`. If `GOBIN` is set **and non-empty**, the script reads `$GOBIN/gremlins`, so install there (and `GOBIN` must be absolute in that case too). `PATH` and `$(go env GOPATH)/bin` are not searched.

Why gremlins: `go-mutesting` panics in `go/types` on go1.26.10, and `ooze` v0.2.0 reports false kills (`go:embed` plus symlink, T-0136).

## ⚠️ Warning

Mutations run IN THE WORKING TREE. A dirty tree and a parallel run are both refused by the script (lock `./.cache/mutation.lock`).

## Running

```bash
./scripts/mutation.sh
```

Exit codes: 0 — success, 1 — error, 2 — bad arguments; INT/TERM — 130/143. Defaults: scope `internal/lock`, `--workers 2`, `--timeout-coefficient 20`.

## Summary

After a run the script prints a `== Mutation summary ==` block (`scripts/mutation.sh:250-260`); every number comes from the gremlins JSON report.

- `Total` = `Killed + Lived`. It is the denominator of Efficacy (`Killed / Total`), not "all mutants".
- `Not covered`, `Timed out` and `Not viable` are printed on separate lines and are NOT part of `Total`.
- The statuses the script accounts for sum to `Total + Not covered + Timed out + Not viable`. `SKIPPED` and `RUNNABLE`, which gremlins also emits, are not counted.
- `Timed out` is not a JSON field: the script counts occurrences of the `"TIMED OUT"` status in `files[].mutations[]` (statuses are declared in gremlins `internal/report/report.go:106-123`).
- The script's `Total` is not the JSON `mutants_total`: `mutants_total = lived + killed + not_viable` (`internal/report/report.go:178`).
