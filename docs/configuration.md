# Configuration

Environment variables that control where `ticket` stores data, who it records as author, and which language it speaks.

## Environment variables

| Variable | Purpose |
|----------|---------|
| `TICKETS_DIR` | explicit tickets directory override |
| `TICKET_WHO` | ticket author; chain `TICKET_WHO → USER → USERNAME → agent` |
| `TICKET_LANG` | language of `ticket help` and of files created by `ticket new`; chain `TICKET_LANG → LC_ALL → LANG`; a known prefix selects the language, an unknown prefix falls back to EN, all unset → RU (default) |
| `TICKET_LOCK_TIMEOUT` | how long the tickets-directory lock (`.lock`) may remain without holder progress before `ticket` gives up with a `lock: ... still held by another process` error; default `5s` |
| `TICKET_LOG` | debug-log destination file; when set, logging is enabled and records go to this file instead of stderr |

Each chain is evaluated left to right: the first non-empty value wins. `TICKET_WHO` falls back to `USER`, then `USERNAME` (Windows), then the literal `agent`. `TICKET_LANG` falls back to `LC_ALL`, then `LANG`. Its prefix (up to the first `_` or `.`, case-insensitive) selects a known language; an unknown prefix falls back to English. Only when all three are empty is the default Russian used.

`TICKET_LOCK_TIMEOUT` is read on every lock acquisition, so it applies to each invocation independently. The value is a Go duration and must carry a unit: `30s`, `2m`, `500ms`, `1h`; the only unit-less value Go accepts is the literal `0`. The default `5s` is defined in the code (`internal/store/store_lock.go`, `defaultLockTimeout`) — there is no second place where it is set. An empty or unparsable value — including one without a unit, such as `5` — silently falls back to that default, without any warning. A value `<= 0` means a single lock attempt, without waiting. While a lock holder is alive and working, it refreshes the lock file and the wait is extended on every observed holder progress — up to 12× the configured timeout in total — so a busy (not stuck) peer does not fail the command on a slow or oversubscribed machine (T-0226). A holder that makes no progress for the whole timeout — an older binary, or a genuinely stuck one — is still reported as before. The extension needs a configured timeout comfortably above the ~250 ms holder-refresh interval (plus one ~50 ms poll); shorter values expire on the plain timeout, exactly as before the change. On filesystems with coarse mtime granularity (FAT 2 s, HFS+ 1 s) progress is observed at most once per granularity unit, so keep the timeout above that granularity. The variable affects only the mutating commands (`new`, `set`, `edit`, `archive`, `delete`); the reading ones (`list`, `show`) open the tickets directory read-only and never take the lock — the only write such an open makes is the removal of orphaned `.tmp` files left by writers that already finished, and no ticket file is touched.

Raise it when the tickets directory lives on a slow disk or on a network filesystem, or when many `ticket` processes run in parallel (CI, several agents at once) and the lock is held long enough to exceed 5 s. Lower it when a busy directory should fail fast instead of waiting.

## Debug log (--verbose / TICKET_LOG)

`ticket` can keep a structured debug log of its own operation. Logging is off by default and is controlled by one global flag and one environment variable.

**Enabling.** Logging starts when the global flag `--verbose` is placed BEFORE the command name (`ticket --verbose list`) or when `TICKET_LOG` is non-empty. When neither is set, there is no logging at all and every output byte is identical to an invocation without the feature. This applies to the nine logged commands (`new`, `list`, `show`, `set`, `archive`, `recover`, `delete`, `normalize`, `edit`) — except their `-h`/`--help` subcommand form, which prints usage and builds no logger; `init`, `help`, `version` and a bare `ticket` build no logger at all and ignore `TICKET_LOG` entirely — see "Open failure" below.

**Destination.** `TICKET_LOG` wins over `--verbose`. With `--verbose` alone records go to stderr; with `TICKET_LOG` set they are appended to that file: the file is opened for append, created owner-only when absent, an existing file keeps its current mode, and parent directories are never created. No record ever reaches stdout — stdout stays pure command output. Both destinations receive byte-identical records — the same handler, only the writer differs.

**Open failure.** If the log file cannot be opened, `ticket` prints ONE stderr line naming the path twice and wrapping the OS error text, and exits 1 BEFORE the command runs. For the nine logged commands (`new`, `list`, `show`, `set`, `archive`, `recover`, `delete`, `normalize`, `edit`) a missing parent directory therefore fails pre-dispatch: stdout stays empty, the exit code is 1, there is no fallback and no ticket is mutated. `init`, `help`, `version` and a bare `ticket` build no logger at all and ignore `TICKET_LOG` entirely. Example (Linux; the OS error text on other platforms is illustrative only):

```text
ticket: open log file /home/user/logs/ticket.log: open /home/user/logs/ticket.log: no such file or directory
```

The `ticket: open log file ...:` prefix is hardcoded English wrapped around the OS error text, so the line is locale-independent: it looks the same under any `TICKET_LANG`.

**Write/close failure.** A failed record write is reported as ONE stderr line after the command output — `ticket: log write: ...`; a failed close of a file destination as ONE stderr line — `ticket: close log file <path>: ...`. If BOTH the write and the close fail, the two errors are joined and the two lines are emitted together. The exit code is unchanged: after a successful open the log is diagnostic and never fatal.

**Record format.** One record per line: `ticket: <level>: <event> key=value ...`. Levels are `debug`, `info`, `warn` and `error`; there is no level switch and no threshold — every record the code emits is written. Strings are double-quoted with Go `strconv.Quote` (`command="new"`, empty `path=""`); numbers, booleans and durations are bare (`code=0`, `timeout=5s`). The event name and keys stay bare unless they contain spaces, `=`, quotes, backslashes, control characters or non-printable runes. Attributes render in emission order, never sorted; group attributes render as `group.key`. There is no timestamp, no caller and no source file/line.

**Privacy.** Records carry only paths and operational metadata — never a ticket title, details, comments, ticket body, or environment-variable values. The CLI does not enforce the log location: keeping the log file outside `tickets/` is your responsibility, because `tickets/` is scanned and parsed by the tool.

**Canonical events.** This file is the only place that lists the events; [usage.md](usage.md) and the CLI skill only cross-reference it.

| Event | Level | Attributes | Emitted when |
|-------|-------|------------|--------------|
| `command.start` | info | `command` | each logged command, before the tickets dir is resolved |
| `command.done` | info | `command`, `code` | after the command handler returns; NOT emitted when the run aborts before the handler (tickets-dir resolution, store open, journal `who` check) |
| `dir.resolve` | debug | `source`, `dir` | tickets dir resolved (`source` is `--tickets-dir`, `TICKETS_DIR`, `scan` or `registry`) |
| `dir.resolve.fail` | error | `source` | tickets-dir resolution failed |
| `store.open` | error | `dir` | the store failed to open |
| `store.read.warning` | warn | `path`, `reason` | one record per parse warning surfaced by `new`/`list`/`set`/`archive`/`normalize`/`edit` |
| `store.lock.acquired` | debug | `path` | the tickets-directory lock was acquired |
| `store.lock.released` | debug | `path` | the lock was released |
| `store.lock.error` | error | `path`, `reason` | the lock could not be acquired or released, or its file was replaced (`reason` is `timeout`, `error` or `swapped`) |
| `store.number.assigned` | info | `number` | `new` was given a ticket number |
| `store.number.retry` | debug | `attempt`, `max`, `number` | the number was taken by another process, so `new` retried |
| `store.set.append` | info | `number`, `status`, `path` | a journal entry was appended in place (status unchanged) |
| `store.set.commit` | info | `number`, `from`, `to`, `path` | the status change was committed |
| `store.set.failure` | error | `number`, `to`, `stage` | the status change failed (`stage` is `collision`, `already`, `tmp`, `link` or `old`) |
| `store.set.append.failure` | error | `number`, `stage` | the in-place journal append failed (`stage` is `tmp` or `rename`) |
| `store.edit` | info | `number`, `status`, `path` | the metadata edit was committed in place (status and file name unchanged) |
| `store.edit.failure` | error | `number`, `stage` | the metadata edit failed (`stage` is `ambiguous`, `tmp` or `rename`) |
| `store.archive.commit` | info | `number`, `status`, `path` | the ticket was archived |
| `store.archive.failure` | error | `number`, `stage` | the archive failed (`stage` is `already`, `not_closed`, `collision`, `tmp`, `link` or `old`) |
| `store.delete.commit` | info | `number`, `from`, `path` | the ticket was soft-deleted into `tickets/deleted/` |
| `store.delete.failure` | error | `number`, `stage` | the delete failed (`stage` is `already`, `not_open`, `collision`, `tmp`, `link` or `old`) |
| `store.normalize.rewritten` | info | `number`, `status`, `path` | `normalize` rewrote one ticket file to the canonical layout |
| `store.recover.commit` | info | `number`, `keep`, `discard` | a crash pair was recovered; the stale `discard` file was removed |
| `store.recover.noop` | info | `number`, `keep` | the single file already carried the selected name; nothing was removed |
| `store.recover.failure` | error | `number`, `keep`, `discard`, `stage`, `err` | the recovery was refused or hit an I/O error (`stage` is `selection`, `scan`, `ambiguous`, `state` or `remove`) |

Byte-exact records produced by the built binary (Linux):

```text
ticket: info: command.start command="list"
ticket: debug: dir.resolve source="scan" dir="/home/user/proj/tickets"
ticket: info: command.done command="list" code=0
```

An error record looks the same, e.g. a store-open failure:

```text
ticket: error: store.open dir="/home/user/proj/tickets"
```

**Misplaced flag.** `--verbose` must precede the command name: the global-flag scan stops at the first non-flag token, so after the command name the token is a subcommand argument. These flag/argument error texts follow the ACTIVE LOCALE (RU is the default when no locale is set); the examples below were verified with `TICKET_LANG=en` and are EN-only:

| Invocation | Error (EN-only) | Exit |
|------------|-----------------|------|
| `ticket new "T" -d x --verbose` | `ticket: unknown argument: --verbose` | 1 |
| `ticket new --verbose "T"` | `ticket: title must not start with '-'` | 1 |
| `ticket list --verbose` | `ticket: unknown flag: --verbose` | 1 |

The glued form `--verbose=x` is not recognised and not stripped (`ticket list --verbose=x` fails with `ticket: unknown flag: --verbose=x`, exit 1); `--verbose` after `help` or `version` is ignored.

```bash
# records to stderr
TICKET_LANG=en ticket --verbose list

# records appended to a file (TICKET_LOG wins over --verbose, so the flag can be omitted)
TICKET_LOG=$HOME/ticket.log ticket list
```

## Project registry (`ticket.json`)

The registry is a JSON file at `os.UserConfigDir()/ticket/ticket.json` (Linux `~/.config/ticket/ticket.json`, macOS `~/Library/Application Support/ticket/ticket.json`, Windows `%APPDATA%\ticket\ticket.json` — see [installation.md](installation.md)). The CLI writes it through `ticket projects add|edit|remove`, and the inventory commands (`ticket projects` without arguments, `ticket stores`) plus the resolver only read it. The built-in **general store** sits next to it at `os.UserConfigDir()/ticket/tickets/` under the reserved project name `general`; it is never selected implicitly (no fallback, no auto-init).

Schema version 2 — what every write produces:

```json
{
  "version": 2,
  "projects": [
    {
      "name": "alpha",
      "path": "/home/alice/work/alpha/tickets",
      "description": "Alpha tracker",
      "created_at": "2026-11-13T09:12:44Z",
      "updated_at": "2026-11-13T09:12:44Z"
    }
  ],
  "history": [
    {
      "at": "2026-11-13T09:12:44Z",
      "action": "add",
      "project": "alpha",
      "reason": "no reason given",
      "actor": "alice",
      "changes": [
        { "field": "name", "from": "", "to": "alpha" },
        { "field": "path", "from": "", "to": "/home/alice/work/alpha/tickets" },
        { "field": "description", "from": "", "to": "Alpha tracker" }
      ]
    }
  ]
}
```

`history` is optional on read (a v1 file has none) and records are only ever appended.

**Writing the registry.** `ticket projects add <name> <path> [--description <text>] [--reason <text>]` appends an entry, `ticket projects edit <name> [--path <path>] [--description <text>] --reason <text>` rewrites only the fields named by the flags, and `ticket projects remove <name> --reason <text>` drops an entry. `--reason` is required for `edit` and `remove` (absent or blank after trimming is exit 1) and optional for `add`, whose record gets the localized default `no reason given`. `edit` refuses a write that changes no field (exit 1, file untouched).

Every successful write appends one audit record to `history`: `at` (RFC3339, UTC), `action` (`add`, `edit`, `remove`), `project` (the project **name**, never the path), `reason`, `actor` (`os/user.Current().Username`, the literal `unknown` when unavailable) and `changes` (`field`/`from`/`to` — `add` records the created values, `remove` a snapshot as value → `""`, `edit` only the differing fields in the order `path`, `description`). Entry timestamps are `created_at` (preserved by `edit`, empty for a v1 entry) and `updated_at` (the new stamp).

A write creates the config directory when missing and then runs one read-modify-write cycle under the exclusive lock `ticket.json.lock` in the same directory (`internal/lock.Acquire`), so concurrent writers are serialized; the lock file itself stays on disk after release. The new content goes to a temp file and is atomically renamed over `ticket.json`, so a crash never leaves a half-written registry, and a failed mutation — a broken registry included — leaves the file byte-identical and exits 1: a registry the CLI cannot read is never overwritten. On Unix the file is `0600` and a created directory `0700`; on Windows these bits do not apply and the file inherits the ACL of `%APPDATA%`. The config directory is checked with `Lstat` before anything is created, locked or chmod-ed: a symlink (or a regular file) at that path is a refused write — the localized "config directory `<path>` is a symlink or a file" refusal naming the path, exit 1, the link target untouched (`T-0011`, the same rule `ticket init` applies to a store directory). Reading, unlike writing, follows a symlink at that path — an accepted risk documented in `docs/security-accepted-risks.md` §(e) (T-0023).

**Version 1 compatibility.** Reading accepts both versions: a v1 file (`version: 1`, entries without `created_at`/`updated_at`) loads unchanged, and `ticket projects edit` on such an entry prints the localized `unknown` in place of its empty `created_at`. Writing always produces version 2 and the upgrade happens on the first write — there is no separate migration command and no forced migration. The downgrade risk is real and one-way: a binary that only knows v1 refuses a v2 registry (`unsupported version 2`, exit 1), so upgrade the binary before writing and never point an older `ticket` at a registry a newer one has rewritten.

`path` is the full absolute path to the tickets directory itself, not the project root. Loading is strict:

- `version` (must be `1` or `2` — every version this binary can read) and `projects` are required. An absent `projects` key, an explicit `null` and a non-array are configuration errors; `[]` is an empty registry. Unknown fields and trailing JSON after the object are rejected.
- `name`: non-empty after trimming surrounding whitespace, no CR/LF and no comma; names are case-sensitive and TrimSpace-normalized on load (the normalized value is used for matching and output). `general` is reserved. Duplicate names and two names mapping to the same physical directory (`sameDir`) are configuration errors, and a `projects` entry pointing at the built-in general store is rejected the same way.
- `path`: non-empty and absolute (`filepath.IsAbs`). There is no tilde or environment-variable expansion and no automatic cleaning — the path is stored verbatim.
- `description`: optional, but no CR/LF.

An absent registry file is an empty registry, not an error. A registry the CLI cannot read or that violates the schema is a configuration error: inventory commands (`projects`, `stores`, `list --all-projects`/`--stores`, `show --project`) fail with a localized exit 1; during ordinary resolution the registry tier degrades to the pre-registry "cannot locate tickets dir" error plus a stderr warning, and an already-resolved explicit/scan store is never replaced — only its attribution falls back to the legacy name with a stderr warning. If `os.UserConfigDir` itself fails (no `%AppData%`/`$HOME`), the registry is unavailable and the general store reports `exists=no`: the same degrade rules apply, and nothing is auto-created.

On Windows the registry and the general store follow `os.UserConfigDir()` and therefore live under `%APPDATA%` (roaming); the update-check cache continues to use `os.UserCacheDir()` under `%LOCALAPPDATA%` and does not move.

**Stale and moved projects.** `ticket projects` and `ticket stores` stat every path: a missing or non-directory path is shown as `exists=no` with the ticket count `-`. For registry entries only, that also sets `stale=yes` and prints a localized "project moved or deleted" diagnostic naming the project and its path — diagnostics only, never an automatic fix. The built-in general store is exempt: `exists=no` before `init` is normal and it is never reported as stale. If the resolver's registry tier picks an entry whose path is stale, the command fails (exit 1) with that diagnostic; the resolver does not keep walking to farther ancestors.

## Temporary files (`.tmp/<host>/`)

Every write commits through a temporary file, and every temporary file lives in a per-host directory: `<dir>/.tmp/<host-tag>/<name>`, where `<dir>` is the directory the commit targets (the main directory, `archive/` or `deleted/`) and `<host-tag>` is derived from `os.Hostname()` — lower-cased, restricted to `[a-z0-9._-]` with every other character replaced by `_`, and `unknown` when the hostname is empty or unavailable, or when the normalised tag is `.` or `..` (a kernel accepts both as a hostname, and joining them into `<dir>/.tmp/<tag>` would collapse the host directory away). The host directory is created owner-only (`0700`) when the write starts. The file name is unchanged (`.T-NNNN-<status>.<pid>-<nanos>.md.tmp`), and the commit (no-replace link or rename-over) still happens inside the same filesystem, because the host directory is a subdirectory of the commit target's directory.

Opening a store — read-only commands included — sweeps those directories best-effort; an unreadable or unwritable directory never fails the open. Whose `.tmp` it is decides the rule:

- **This host's directory** (`<dir>/.tmp/<own-tag>/`): the pid rules — a `.tmp` of the current process is never touched, a `.tmp` whose creator is provably gone is removed, a `.tmp` of a live creator is kept, and a `.tmp` the platform cannot judge is removed once it is older than 30 minutes.
- **Another host's directory** (`<dir>/.tmp/<other-tag>/`): only the age decides — a `.tmp` older than 7 days is removed, a fresher one is kept even when its pid does not exist on this machine. A foreign directory that ended up empty is removed best-effort.
- **Legacy flat files** (a `.tmp` lying directly in `<dir>`, written by a binary that tagged no host): treated as foreign, so the same 7-day age rule applies. Their pid proves nothing, because such a file may belong to another machine.
- **A file directly in `.tmp/`** (not in any host directory): the same 7-day age rule, for the same reason — it carries no host tag, so its pid proves nothing. Nothing writes there today; the rule exists so a future writer cannot leak files that would never be swept.

A `<dir>/.tmp` root that exists but is not a real directory (a symlink or a regular file) is rejected at check time: the sweep does not enter it — it reports `store.tmp.cleanup.failed` for that path and leaves the tree behind it untouched. A host directory under the root that is not a real directory is handled without any record: a symlinked entry in the root listing is skipped silently, and a regular file in that position is swept by the 7-day age rule when its name carries both the `.T-` prefix and the `.md.tmp` suffix. A symlinked entry inside a host directory is neither entered nor unlinked. The write path validates both the root and the host directory and fails with `ErrTmpDirInvalid` before creating anything. The check is an `Lstat`; a symlink swapped in between that check and the read that follows it — for the root and for a host directory alike — is not defended against: the sweep runs on store open without the store flock, so both windows are accepted and recorded in [docs/security-accepted-risks.md](security-accepted-risks.md) §(g).

**Equal hostnames.** Two hosts whose normalised hostnames are equal share `<dir>/.tmp/<tag>/` and therefore apply their own pid rules to each other's files: a pid that is dead on one machine is removed while the other machine is still writing. That is the pre-T-0025 behaviour for the whole store, now confined to colliding tags; the accepted residual risk is recorded in [docs/security-accepted-risks.md](security-accepted-risks.md) §(f).

The per-host layout exists because the tickets directory may live on a shared network filesystem (NFS, SMB, a mounted directory in a fleet): the pid of another host cannot be probed locally, so judging a foreign writer dead deletes a file that is still being written (T-0025). Ticket files are never touched by the sweep.

The sweep reports `store.tmp.cleanup` (one warn record per swept directory, with `path` and `removed`) and `store.tmp.cleanup.failed` (one warn record per `.tmp` that could not be removed) on the existing log route.

## Legacy store (`os.UserConfigDir()/tickets`)

Before T-0249 the global store lived one level higher, at `os.UserConfigDir()/tickets` (Linux `~/.config/tickets`, macOS `~/Library/Application Support/tickets`, Windows `%APPDATA%\tickets`). That path is not part of resolution any more — `ticket` never reads it, never writes it and never falls back to it — but an installation upgraded from such a binary still has it on disk.

`ticket stores` and `ticket projects` point at it on stderr (one line naming the path and the migration command) and change nothing else: the table on stdout and the exit code are the same with and without that directory. The check is a single `Lstat`, so a symlink or a regular file at that path is not reported and no ticket is ever counted.

`ticket stores migrate` moves it into the general store:

```bash
ticket stores migrate          # dry run: print the plan, write nothing
ticket stores migrate --yes    # apply
```

A dry run prints one `<name> <new|present>` line per transferable ticket plus a summary and creates nothing — no directory, no lock, no temp file, no backup. `--yes` is a bare switch: the glued `--yes=true`, `-y`, `--force` and a repeated `--yes` are exit 1. Before creating directories or narrowing modes, `--yes` checks `<config>/ticket`, the target store and `<config>/ticket/backups` with `Lstat`: a symlink or a regular file at any of those three paths refuses the run before the first write (localized "config directory `<path>` is a symlink or a file; migration refused", exit 1) — nothing is created and the link target is untouched (the `T-0011` rule).

The apply run is all-or-nothing and two-pass. It first inventories `tickets/`, `tickets/archive/` and `tickets/deleted/` of the legacy store and compares every file with the target store byte for byte: a same-named file with different bytes aborts the whole run before a single write (exit 1, the legacy store untouched), while identical bytes count as already migrated. Only then does it publish the remaining files with a no-replace link (temp file, `fsync` before close, link, temp removal) and finally move the legacy directory into `<config>/ticket/backups/legacy-tickets-<ts>` in one rename — a verified copy plus delete only when the rename reports a cross-device move. A failed run leaves the legacy store intact, and a repeated run picks up the remainder.

Names, numbers, statuses and bodies are never rewritten: the numbering is per store, so `T-0001` keeps its number, its status and its bytes, and it is not deduplicated against the numbers already in the target store. The registry (`ticket.json`) is neither read nor written and gains no `general` entry. `-C`/`--tickets-dir` and `$TICKETS_DIR` are ignored — the source and the target are the global locations. Exit codes are 0 (plan printed, migration applied, nothing to migrate) and 1 (usage, unsafe legacy path, held lock, conflict, failed publication or backup).

## Flag precedence

The global `-C` / `--tickets-dir` flag overrides `TICKETS_DIR` for a single invocation. Full resolution order for the tickets directory is in [installation.md](installation.md).

## Examples

```bash
# run against a sandbox tickets directory for one command
ticket -C /tmp/sandbox/tickets list

# same, via environment
TICKETS_DIR=/tmp/sandbox/tickets ticket list

# English help output
TICKET_LANG=en ticket help

# record a specific author
TICKET_WHO=ivan ticket new "Export breaks" -t BUG -p high

# wait up to 30 seconds for the tickets-directory lock (mutating commands only)
TICKET_LOCK_TIMEOUT=30s ticket new "Export breaks" -t BUG -p high
```

Building the binary and running the test suite: [development.md](development.md).
