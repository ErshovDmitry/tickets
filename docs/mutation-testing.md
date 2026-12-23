# Mutation testing

## Installation

The version pin is declared in `GREMLINS_VERSION` of each runner script — `scripts/mutation.sh` and `scripts/mutation-gate.sh` — and both currently pin the same gremlins `v0.10.1` (kept in sync deliberately: v0.6.0 `--diff` missed subpackage paths). Each script's `GREMLINS_VERSION` and `INSTALL_CMD` are the source of truth for that script, so the install commands below are taken from `./scripts/mutation.sh --help`:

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

For pull requests there is also a diff-scoped gate, `./scripts/mutation-gate.sh --base <rev>` (CI job `Mutation`): it mutates only packages with changed production Go files and fails on surviving mutants, bad arguments, environment errors, or when changed production code produces zero mutants (`NO-MUTANTS`, exit 3 — not a pass). See [development.md](development.md#mutation-gate) for its exit codes and CI behaviour.

## Summary

After a run the script prints a `== Mutation summary ==` block (`scripts/mutation.sh:252-262`); every number comes from the gremlins JSON report.

- `Total` = `Killed + Lived`. It is the denominator of Efficacy (`Killed / Total`), not "all mutants".
- `Not covered`, `Timed out` and `Not viable` are printed on separate lines and are NOT part of `Total`.
- The statuses the script accounts for sum to `Total + Not covered + Timed out + Not viable`. `SKIPPED` and `RUNNABLE`, which gremlins also emits, are not counted.
- `Timed out` is not a single JSON field: the script counts the occurrences of the `"TIMED OUT"` and `"RUN TIMED OUT"` statuses in `files[].mutations[]` (gremlins v0.10 reports run timeouts separately from mutant timeouts; the status strings are defined in gremlins `internal/mutator/mutator.go`).
- The script's `Total` is not the JSON `mutants_total`: `mutants_total` counts all generated mutants (`internal/report/report.go`), including statuses the summary does not print — `ERRORED` (`mutants_errored`) and `FLAKY` (`mutants_flaky`), as well as skipped/runnable ones. Thus `mutants_total = Total + Timed out + Not covered + Not viable` holds only while `SKIPPED`, `RUNNABLE`, `ERRORED` and `FLAKY` are all zero (`internal/report/internal/structure.go`).
