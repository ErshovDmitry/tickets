# Development

Building `ticket` from source, cross-compiling for all supported targets, and the checks that must pass before a commit.

## Requirements

- Go >= 1.26.
- The only external dependency is `golang.org/x/sys`, needed for file locking on Windows.
- Build with `CGO_ENABLED=0` — the result is a static binary with zero runtime dependencies.

## Build from source

The binary version comes from the git tag (fallback `dev`). 🔴 Build gate: the tree MUST be clean (`git status --porcelain` empty) — do NOT build from a dirty tree. Compute `VER` from the EXPLICIT SHA of the commit being built, never from a guessed `HEAD`: `git describe` could name a foreign commit, and `ticket version` would stop identifying the built code. Set the variables once before building:

```bash
SHA=$(git rev-parse HEAD)
VER=$(git describe --tags --always "$SHA" 2>/dev/null | sed 's/^v//'); VER=${VER:-dev}
```

Current platform:

```bash
CGO_ENABLED=0 go build -ldflags "-X ticket/internal/cli.version=$VER" -o ~/bin/ticket ./cmd/ticket
```

Installing to `PATH` and per-project setup: [installation.md](installation.md).

### Cross-compilation

All targets use `CGO_ENABLED=0`, format `GOOS=... GOARCH=... go build -o dist/<name> ./cmd/ticket`:

| Target | Command |
|--------|---------|
| linux/amd64 | `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "-X ticket/internal/cli.version=$VER" -o dist/ticket-linux-amd64 ./cmd/ticket` |
| linux/arm64 | `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags "-X ticket/internal/cli.version=$VER" -o dist/ticket-linux-arm64 ./cmd/ticket` |
| windows/amd64 | `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags "-X ticket/internal/cli.version=$VER" -o dist/ticket.exe ./cmd/ticket` |
| windows/arm64 | `CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -ldflags "-X ticket/internal/cli.version=$VER" -o dist/ticket-windows-arm64.exe ./cmd/ticket` |
| darwin/amd64 | `CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -ldflags "-X ticket/internal/cli.version=$VER" -o dist/ticket-darwin-amd64 ./cmd/ticket` |
| darwin/arm64 | `CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags "-X ticket/internal/cli.version=$VER" -o dist/ticket-darwin-arm64 ./cmd/ticket` |

> ⚠️ On filesystems without hardlink support (FAT/exFAT, common on Windows removable media) the `set` and `archive` commands fail with a `link` error. This is fail-safe: no data is lost. Keep `tickets/` on NTFS or a POSIX filesystem with hardlink support.

## Hygiene

Must be clean before a commit, green before marking work done:

```bash
gofmt -l . && go vet ./...      # must be clean before commit
go test ./...                   # must be green before marking done
go install github.com/securego/gosec/v2/cmd/gosec@v2.30.0   # install gosec (same version as CI)
"$(go env GOPATH)/bin/gosec" -exclude-rules='internal/store/tmpfile\.go$:G304,G302;internal/store/store_lock\.go$:G304,G302;internal/store/safeopen_open_unix\.go$:G304;internal/store/probe\.go$:G304;internal/lock/lock\.go$:G304;internal/store/archive\.go$:G301;internal/cli/cmd_init\.go$:G301;internal/store/safeopen\.go$:G104;internal/cli/log\.go$:G304;internal/releasecheck/cache\.go$:G304' ./...   # must report Issues: 0; same exclusions as .github/workflows/ci.yml (job Lint)
go install honnef.co/go/tools/cmd/staticcheck@v0.8.1   # install staticcheck (same version as CI)
"$(go env GOPATH)/bin/staticcheck" ./...   # must be clean, no exclusions — same as CI job Lint; call it by absolute path for the same reason as gosec above
```

## Code gates

`scripts/code-gates` is the project-local copy of the code-gates quality gate and the only source of truth for it (moved from `~/.local/bin/code-gates` on 2026-12-24 by owner decision); the installed `~/.local/bin/code-gates` is neither used nor edited. Run it as `python3 scripts/code-gates [--diff] [--base REF] [--no-tests] [--mutation]`: `--diff` checks static gates over changed files only, `--diff --base REF` adds the files changed between merge-base(`REF`, `HEAD`) and `HEAD`; `--base` without `--diff` is rejected. Thresholds: file 400 lines (warn 300), function 80 lines / CCN 25 (warn 50/15), comments only `WHY:` or a `TODO` with a ticket link, CRAP ≤ 30, secrets via gitleaks; the `CRAP[go]` gate uses `go test -coverprofile` plus lizard. Tool changes go through an ordinary pull request.

The comment gate is disabled in this repository (`COMMENTS_GATE = False`, T-0006): the "comments only `WHY:`/`TODO`" rule applies to new code written under the dev profile, not to the Go documentation convention; enabling it again is a single constant.

`scripts/code-gates` is now a thin launcher (no extension, so outside the gate's own `CODE_EXT`) over the package `scripts/code_gates/` split by responsibility: `core.py` (constants, `Row`, process and file helpers), `gates.py` (size, functions, comments, secrets, architecture), `tools.py` (lint and test gates per stack), `crap.py` (CRAP gates), `mutation.py` (mutation gates and runner parsers), `cli.py` (argument parsing, gate order, report). CLI, exit codes and output are unchanged; the `.py` modules are ordinary code under the gate's own thresholds (each module ≤ 400 lines, functions ≤ 80 lines / CCN ≤ 25) (T-0038).

The package is covered by unit tests in `scripts/tests/`: `test_code_gates.py` and `test_code_gates_units.py` for the CLI and the report, `*_units.py` for the pure helpers, `*_calls_units.py` for the exact arguments of the external commands, the row texts and the threshold boundaries; `scripts/tests/gate_loader.py` loads the package through `importlib` without touching `sys.path`. Coverage is 100 % of statements (825 of 825) and every function is below the CRAP limit of 30 (at full coverage CRAP equals CCN, maximum 12 in the package). Unit tests exercise the pure functions directly and the tool-calling gates with mocked process boundaries, so no statement is left uncovered; what they do not verify is the real behaviour of the external tools themselves (`lizard`, `gitleaks`, `lint-imports`, `radon`, `coverage`, `go test -coverprofile`, `cargo llvm-cov`, `lcov`, `cmake`, `ctest`, `clang-tidy`, `cargo clippy`, `gofmt`, `ruff`, `shellcheck`, `eslint`, `pytest`, `npm test`, `cargo-mutants`, `gremlins`, `mutmut`, `mull-runner`) — that needs the tools, compilers and network, and is exercised by running the gate itself and in CI (T-0038).

### Mutation testing (mutmut)

`scripts/code_gates` carries its `mutmut` configuration in `setup.cfg` (`[mutmut]`: `source_paths = scripts/code_gates`, `also_copy` for `scripts/tests` and `scripts/code-gates`, test selection `scripts/tests`); artifacts go to `mutants/`, which is gitignored. Run it from the repository root with mutmut 3.10.0 (`pipx install mutmut`):

```bash
~/.local/bin/mutmut run        # full run over the package
~/.local/bin/mutmut results    # everything that was not killed
```

Last full run from scratch (no cached statuses): 3425 mutants in about 3 minutes — 3391 killed, 34 survived, 0 timeouts, 0 without tests; the round-2 review run of the same package before these tests had 1708 survivors and 47 mutants without tests. CI does NOT run the Python mutation gate — it stays a manual run before large changes to the package, while Go code is covered by the diff-scoped `scripts/mutation-gate.sh` in the `Mutation` job; re-checking only the surviving names (`mutmut run <names…>`) takes about a minute.

All 34 survivors are equivalent mutants — killing one would mean changing behaviour, not adding a test:

| Module | Mutants | Why they survive |
|--------|---------|------------------|
| `cli.py` | `collect_rows` 4 | the initial `failure = ""` is never read: `--diff` reassigns it, and without `--diff` the only read is guarded by `args.diff` |
| `gates.py` | `allowed_secret_digest` 4, 6, 10 | a mutated default of `item.get("File", …)` still ends in `False` — the early return, or `OSError` on a path that does not exist |
| `gates.py` | `allowed_secret_digest` 38 | `"UTF-8"` is the same codec as `"utf-8"` |
| `gates.py` | `code_leaks` 10, 17, 19, 23 | the mutated defaults sit in the second condition, which the first condition already filtered out; `Path("XXXX").suffix == ""` does not change the filter |
| `gates.py` | `comment_body_line` 25, 26, 31, 32 | both ternary branches are equivalent: after `lstrip("/*")` the first character is never `*`, and `lstrip(None)` strips what `.strip()` strips anyway |
| `gates.py` | `comment_violations` 3, 5, 28 | `None` instead of `False` is falsy in every use |
| `crap.py` | `go_crap_bad` 15, 17; `lcov_crap_bad` 15, 17; `python_crap_bad` 21, 23, 25, 27 | the mutated `.get` defaults are unreachable: a non-empty `key` comes from `pick` over the same mapping, so it is always present there (`python_crap_bad` 25, 27 mutate the outer `report.get("files", …)` default, which is only evaluated when `key` was already found in that mapping) |
| `crap.py` | `go_crap_bad` 13; `lcov_crap_bad` 13; `python_crap_bad` 19 | the `if key else` guard is dropped, but `key` is `None` exactly when `pick` found no match, and `.get(None, …)` returns the same default as the `else` branch — an empty block list/dict, after which the function skips the entry with `continue` |
| `crap.py` | `parse_lcov` 2 | `current = ""` is as falsy as `None` |
| `crap.py` | `python_crap_bad` 53 | default `lineno` 1 instead of 0: coverage line numbers start at 1, so the ranges `0..end` and `1..end` are the same |
| `crap.py` | `python_crap_bad` 81 | default `complexity` 2 instead of 1: `crap(1, 0) = 2` and `crap(2, 0) = 6`, both below `CRAP_LIMIT` 30 |
| `tools.py` | `cpp_status` 9, 10, 11, 12 | mutated keys `configure-failed` and `build-failed` fall through to `.get(status, FAIL)`, which is the same `FAIL` |

## Race detector

`go test -race ./...` runs the whole suite under the Go race detector. It needs cgo (`CGO_ENABLED=1` and a C compiler) and is several times slower than a plain `go test ./...`:

```bash
go test -race ./...
```

CI runs it as a separate job `Race` (`.github/workflows/ci.yml`, `ubuntu-latest`, build cache disabled) so the instrumented run never slows the three build legs. If the step log contains a `WARNING: DATA RACE` report, it is a real data race: reproduce it locally with the command above and fix the code — rerunning the job only repeats the same race. A red `Race` job without such a report is an ordinary test failure, a timeout or an infrastructure problem: triage it as described in `docs/ci-triage.md`.

## Fuzzing parsers

Each parser listed below ships a fuzz target; a new or changed parser gets its target in the same change: `FuzzParseFilename`, `FuzzParseSectionName` and `FuzzParseHeader` in `internal/domain`, `FuzzParseVersion` in `internal/releasecheck`.

A plain `go test ./...` runs only the seed corpus plus every entry under `testdata/fuzz/<FuzzName>/` — milliseconds, and it does NOT explore new inputs. Exploration is a separate bounded run:

```bash
go test -run=^$ -fuzz=FuzzParseHeader -fuzztime=60s ./internal/domain
go test -run=^$ -fuzz=FuzzParseVersion -fuzztime=60s ./internal/releasecheck
```

`-run=^$` skips the ordinary tests, `-fuzz` selects exactly one target per package, `-fuzztime` bounds the run. A panic or a violated invariant is a finding in the production parser, and Go writes the minimal input to `testdata/fuzz/<FuzzName>/` by itself. Commit that file as a regression corpus entry and open a ticket carrying the input and the violated invariant: the entry keeps the suite red until the parser is fixed, and the invariant is never weakened to make it green.

## Mutation gate

`./scripts/mutation-gate.sh --base <rev>` is the diff-scoped mutation gate: from merge-base(`<rev>`, `HEAD`) to `HEAD` it finds production Go files changed with status AMCR (added, modified, copied, renamed; `*_test.go` excluded), and runs gremlins `unleash --diff <merge-base>` per changed package directory. It runs from the repository root on a clean working tree under the lock `.cache/mutation.lock` (shared with `scripts/mutation.sh`), looks up `gremlins` in `$GOBIN` or `./.cache/gobin` (never `PATH`) and verifies its build version against `GREMLINS_VERSION` before mutating anything. Surviving mutants are rolled back on every exit path.

Exit codes:

- `0` — PASS (mutants were generated and all were killed) or an explicit `SKIP` line when the diff has no production Go changes (SKIP means nothing was checked).
- `1` — FAIL: surviving (`LIVED`) mutants; the script prints them as `file:line  mutator  LIVED`.
- `2` — bad arguments: missing, duplicate or unresolvable `--base`, unknown or extra arguments.
- `3` — NO-MUTANTS: production Go files changed, but gremlins generated 0 mutants. This is NOT a pass: gremlins v0.10.1 does not mutate constructs such as boolean assignments and unary `!`, so a clean diff can produce zero mutants and green tests alone would miss it.
- `4` — environment or gremlins error: not the repo root, dirty tree, lock busy, missing/wrong binary, failed run or missing report.

In CI the job `Mutation` (`.github/workflows/ci.yml`) runs only on `pull_request` (`if: github.event_name == 'pull_request'`, skipped on push, tag and dispatch) and passes `github.event.pull_request.base.sha` via the `BASE_SHA` env variable as `--base "$BASE_SHA"`. It checks out with `fetch-depth: 0` (merge-base needs full history), installs gremlins using the `GREMLINS_VERSION` read from `scripts/mutation-gate.sh` into `.cache/gobin` (ignored by git, so the tree stays clean) and uses Go `1.27.x` with build cache disabled.

Both `scripts/mutation-gate.sh` and `scripts/mutation.sh` pin gremlins to `v0.10.1`. Why v0.10.1: gremlins v0.6.0 `--diff` keys diff files repo-relative (`internal/paths/x.go`) but matches token positions package-relative (`x.go`), so it silently skips mutants in subpackages; v0.10.1 fixes that matching. gremlins v0.10.1 itself requires Go >= 1.27 to build/run, whereas `go.mod` is still on Go 1.26 — build gremlins with a Go 1.27 toolchain. For the non-diff runner and report fields see [mutation-testing.md](mutation-testing.md).

## CRAP advisory job

`scripts/crap.sh` ranks production Go functions by CRAP = CC^2 * (1 - cov/100)^3 + CC, from gocyclo v0.6.0 complexity and `go test ./... -coverprofile` coverage; it writes nothing into the repository. Without `--threshold` it prints the report and exits 0. With `--threshold N` (integer >= 0; any other value exits 2) it prints a `threshold: CRAP > N — M function(s) exceed` block and exits 1 as soon as one measured function is strictly above N, and `threshold: CRAP > N — none exceed` with exit 0 otherwise.

In CI the job `CRAP (advisory)` (`.github/workflows/ci.yml`) runs only on `pull_request` (`if: github.event_name == 'pull_request'`) and executes `./scripts/crap.sh -n 800 --threshold 30`, i.e. the full ranking with the `> 30` threshold. The job is advisory: it is not a required check, so a red status does not block a merge, and `main` is not gated (T-0036). Treat a red job as an ordinary finding: cover the function with tests, simplify it, or open a ticket — never lower the threshold in the workflow to make the check green.

## Benchmarks

Store benchmarks come in two tiers:

- `BenchmarkList` (`internal/store/benchmark_test.go`, n=100) is a fast smoke benchmark and runs with a plain `go test -bench . ./internal/store`.
- The heavy 10,000-ticket benchmarks in `internal/store/benchmark_10k_test.go` cover `List`, `scan`, find/show (`FindShowAcross`, `FindExactShowAcross`, `Find`), `Search` (main match, all locations over 7,000 main + 2,500 archive + 500 deleted, and miss), `Duplicates` and parallel readers. Each fixture takes about 0.45 s to create (plus cleanup), and CI does not run them because `go test ./...` skips benchmarks.

Run the 10k suite with:

```bash
export GOTOOLCHAIN=go1.26.11
go test -run '^$' -bench '10k' -benchmem ./internal/store
```

For `BenchmarkSearch10k` pass `-benchtime=5s` or `-benchtime=10x`: one `Search` call takes ~1.1 s, so the default `-benchtime=1s` yields `N=1` with up to ~12% spread between runs. `-benchtime=1x` is only a smoke check that the fixtures build and parse (10,000 tickets, 0 warnings) — its `ns/op` is a single cold sample with setup dominating wall-clock, so never quote it as a measurement.

Record the environment alongside any numbers: `go version`, CPU model (printed on the `cpu:` line), `GOMAXPROCS` (or `-cpu`) and the filesystem backing `$TMPDIR` where `b.TempDir()` creates the store. On this host tmpfs (`TMPDIR=/tmp`) is faster than btrfs in `$TMPDIR` (~17% faster `List` and ~3x faster fixture setup). All numbers use a warm page cache; cold-cache behaviour is not measured.

To compare before/after changes, run at least `-count=5` into files and compare them with `benchstat` (`go install golang.org/x/perf/cmd/benchstat@latest`), looking at `ns/op`, `B/op` and `allocs/op` together (`B/op` and `allocs/op` are far more stable than `ns/op` on a shared VM):

```bash
go test -run '^$' -bench '10k' -benchmem -count=5 ./internal/store > before.txt
go test -run '^$' -bench '10k' -benchmem -count=5 ./internal/store > after.txt
benchstat before.txt after.txt
```

Reference numbers on this host (2026-12-23, AMD Ryzen Embedded V1605B, 6 vCPU, go1.26.11, btrfs `$TMPDIR`, warm page cache — reference only, not an SLO): `List` 10k ≈ 298 ms/op, 65.2 MB/op, 420k allocs/op; `scan` ≈ 12.8 ms/op; `FindShowAcross` ≈ 13 ms/op; `Search` (main, 10k hits) ≈ 1.1 s/op and ~265 MB/op; `Duplicates` ≈ 17 ms/op; parallel `List` ≈ 94 ms/op.

## Agent worktrees

Agent worktrees live outside `$TMPDIR` and outside the repository tree; on the dev machine the convention is `/nob/dmitry/.wt/<ticket>` (lowercase ticket id, e.g. `/nob/dmitry/.wt/t0200`), created from the repository root:

```bash
git worktree add /nob/dmitry/.wt/<ticket> -b <branch> origin/main
```

The reason is pi-lens 4.5.0: `computeProbeHomeDir()` in that package drops a `.pi-lens-probe-home/` directory of probe logs into the worktree — into the current directory when it is inside `os.tmpdir()`, or into the `.claude/worktrees/<x>/` root for that layout — so a worktree created under `/tmp` collects the residue (936K per worktree, as reported in the ticket), which pollutes `git status` and can be swept into a commit by `git add -A`.

Defense in depth: `.gitignore` carries the pattern `**/.pi-lens-probe-home/` (added in the same pull request), so the residue never shows up in `git status` and can never be staged, whatever the worktree layout is.

## Markdown lint

Documentation is linted with [markdownlint-cli2](https://github.com/DavidAnson/markdownlint-cli2); the config lives in `.markdownlint-cli2.jsonc`.

What it checks: Markdown structure and hygiene — blank lines around headings (MD022) and code blocks (MD031), lists surrounded by blank lines (MD032), no inline HTML where a Markdown construct fits (MD033), no bare URLs (MD034), and a language tag on every fenced code block (MD040).

Disabled rules, and why:

- **MD013** (line length) — prose in `docs/` is written as long single lines (hundreds of characters); wrapping it would be a mass reflow of every document, outside the scope of this change.
- **MD060** (table column style) — violations across several tables that mix compact and padded column styles; unifying table formatting is a separate task.

Scope: `tickets/**` is ignored entirely by the config — ticket files are local-only and untracked, so neither CI nor local runs lint them. Also excluded: `docs_api/**`, `AGENTS.md`, `AGENTS_ARCHITECTURE.md`, `DEPLOY.md`, `node_modules/**`, `dist/**`, `internal/cli/testdata/golden-*.md` — the byte-exact golden fixtures of the generator are outside the lint scope; their format is checked by the golden test.

Local run — use the same markdownlint-cli2 version that CI pins in `.github/workflows/ci.yml`:

```bash
npx --yes markdownlint-cli2@0.23.3 --no-globs $(git ls-files '*.md')
```

CI runs `npx --yes markdownlint-cli2@0.23.3 "**/*.md"`, but the CI checkout has no untracked `tickets/` directory, so in CI the glob resolves to exactly the tracked files — the `--no-globs` command above is therefore the CI-equivalent gate.

A plain `markdownlint-cli2` run (without `--no-globs`) uses the config globs minus the same ignores — with `tickets/**` ignored it no longer lints ticket files.

## Windows smoke

Cross-compile `dist/ticket.exe` (windows/amd64, see the table above) and run `scripts/smoke-windows.ps1` on a Windows host (manually over SSH):

```powershell
powershell -ExecutionPolicy Bypass -File scripts\smoke-windows.ps1
```

The script runs entirely inside a temp sandbox — the repo and user data are untouched. Exit code 0 means all steps passed, 1 means at least one failed. Seven steps:

1. `new` — creates the ticket and prints its path;
2. `list` — shows the ticket;
3. `show` — prints the ticket body;
4. `set` — renames the file, updates the status line and journal;
5. global `-C` / `--tickets-dir` flag from a foreign working directory;
6. `TICKETS_DIR` environment override;
7. parallel `new` ×5 — five unique sequential numbers via OS lock.

## The `ticket-migrate` binary and migration signatures

`ticket-migrate` is the second binary of the repository: it applies the built-in database migrations to an existing base (see [configuration.md](configuration.md)). It is built and tested like `ticket`:

```bash
go build ./cmd/ticket-migrate
go test ./cmd/ticket-migrate
```

Every migration `internal/db/migrations/NNNN_name.sql` carries a detached armored signature `internal/db/migrations_sig/NNNN_name.sql.asc`, and both binaries refuse to apply migrations (`ticket db init`, `ticket-migrate`) when a signature is missing or does not verify against one of the embedded trusted keys in `internal/db/trusted_keys/`; the read-only `db ping` / `db status` and `--help` / `--version` do not verify signatures. The numbering must stay gap-free, and a signature without its migration fails the gate. The CI gate for all of that is `go test ./internal/db -run TestEmbeddedMigrationsSigned`; it reads only embedded files and needs no database stand.

Signing a new migration: write the detached armored signature into `internal/db/migrations_sig/` under the same file name plus `.asc`, and verify it before committing:

```bash
gpg --detach-sign --armor --output internal/db/migrations_sig/NNNN_name.sql.asc internal/db/migrations/NNNN_name.sql
gpg --verify internal/db/migrations_sig/NNNN_name.sql.asc internal/db/migrations/NNNN_name.sql
```

The signing key must be one of the embedded trusted keys; private keys and passphrases live outside the repository and are never committed or written into the documentation. `.gitattributes` pins `*.sql` and `*.asc` to `text eol=lf`, so a signature is always made over the LF bytes the binaries embed.

## PostgreSQL dev environment (MVP-02)

Mode D (database mode, part 1) is developed against a local PostgreSQL 18 stand in `~/podman/pg_tickets/`. It is a development stand: never point `ticket db …` or the database tests at production data.

The directory holds:

- `compose.yaml` — the stand definition: image `docker.io/library/postgres:18`, port mapping `127.0.0.1:55432:5432`, `PGDATA=/var/lib/postgresql/data/pgdata`, host auth method `trust`;
- `up.sh` — creates or starts the container `pg_tickets` and waits for `pg_isready`;
- `down.sh` — stops and removes the container, keeps the data;
- `psql.sh` — `psql` inside the container as `ticket_owner` on the database `tickets`;
- `reset.sh --yes` — removes the container and `data/`, then runs `up.sh`;
- `README.md` — the stand's own notes;
- `data/` — the bind-mounted cluster (`data/pgdata`).

Authentication is dev-only: `trust` on loopback, so any local process connects as the superuser `ticket_owner` without a password, and the port is published on `127.0.0.1` only. `reset.sh` refuses to delete `data/` unless the marker `data/.ticket-dev-env` written by `up.sh` is present.

Two roles are used: `ticket_owner` owns the databases and is the role migrations need; `ticket_app` is the application role created by migration `0003_rls.sql` (LOGIN, NOSUPERUSER, NOBYPASSRLS, `row_security = on`) and the role of the default DSN. Both exist on the stand:

```bash
podman exec pg_tickets psql -U ticket_owner -d postgres -Atc "select rolname from pg_roles where rolname in ('ticket_owner','ticket_app')"
```

Database tests need the stand and two environment variables; without them every database test skips:

```bash
export GOTOOLCHAIN=go1.26.11
export TICKETS_TEST_DB_ALLOW=1
export TICKETS_TEST_DB_DSN='postgres://ticket_owner@127.0.0.1:55432/tickets?sslmode=disable'
go test -p 1 ./internal/db/... ./internal/cli/...
```

- `TICKETS_TEST_DB_DSN` must target `127.0.0.1:55432` (`internal/db`) or a loopback host (`internal/cli`) and carry an owner user. The tests create and drop their own `tickets_test_<pid>_<n>` databases through the `postgres` admin database; the database named in the DSN is not modified.
- `-p 1` is required: migration `0003_rls.sql` alters the cluster-wide role `ticket_app`, and two packages migrating at the same time fail with `ERROR: tuple concurrently updated (SQLSTATE XX000)`.
- Start the stand before a run and do not run `up.sh` or `reset.sh` while tests are running.

Mode D configuration itself: [configuration.md](configuration.md).
