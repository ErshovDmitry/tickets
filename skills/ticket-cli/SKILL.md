---
name: ticket-cli
version: "1.51"
verified_on: "2027-01-01"
created: 2026-09-04
modified: 2027-01-01
type: guide
tags: [ticket, tickets, t-nnnn, cli, task-tracker, dogfooding, index, watch]
description: "Workflow for the `ticket` CLI — file-based task tracker (tickets are plain `T-NNNN-<status>.md` files, no DB). Keywords: ticket, tickets, T-NNNN, CLI task tracker, dogfooding, index, watch, ticket new/list/show/search/set/edit/comment/section set/archive/recover/delete/normalize/projects/stores, projects add, projects edit, projects remove, registry audit, project registry, проекты, реестр проектов, аудит реестра. PROACTIVELY activate for: (1) any ticket CRUD via the `ticket` binary, (2) working on a ticket T-NNNN, (3) closing/archiving tickets, (4) resolving a crash pair (two files, ambiguous number) with `ticket recover`, (5) editing ticket metadata with `ticket edit`, (6) appending working notes with `ticket comment` or replacing a section body with `ticket section set`."
---

# ticket-cli

Workflow for operating the `ticket` CLI. Tickets are plain Markdown files — the files are the single source of truth; ticket data lives in the files, the database of part 1 is used only by the `ticket db …` commands, and the store commands in mode D are not implemented yet (part 2). Commands below are imperative: MUST / NEVER / ONLY.

## Context

- Tickets are plain files `tickets/T-NNNN-<status>.md`; files are the single source of truth; ticket data lives in the files, the database of part 1 is used only by the `ticket db …` commands, and the store commands in mode D are not implemented yet (part 2).
- The CLI is `ticket` on your `PATH` (`~/bin/ticket`; `%USERPROFILE%\bin\ticket.exe` on Windows); `-P <project>` flag: see README.
- Numbers are issued atomically via OS locks and are never reused — a soft-deleted ticket keeps its number, too. Status lives in the file name — NEVER rename ticket files manually.
- Ticket directory discovery for the store commands, first match wins: `-C`/`--tickets-dir` → `$TICKETS_DIR` → upward scan from cwd for `tickets/` → the project registry (see README Installation). `init` is the exception: it honours `-C`/`$TICKETS_DIR` but never scans upward — without them it creates `<cwd>/tickets`, even when a parent already has one.
- i18n: language chain `TICKET_LANG → LC_ALL → LANG`, default **RU**; `TICKET_LANG=en` opts into English help and English-label ticket files.
- 🔴 Ticket CONTENT language: write titles, Details, comments and journal entries in **Russian** (project rule since 2026-11-06). The `-t`/`-p` flag values and file names stay English (`T-NNNN-<status>.md`); the i18n setting above only governs help text and section labels, not what you write.
- 🔴 One exception to a quiet success, on Unix only: when the store's `.lock` file was replaced while a mutating command held it, the mutation IS applied (exit 0, stdout unchanged) and `ticket` prints ONE localized warning line to stderr — `ticket: warning: the lock file was replaced while held — the change was applied; verify the result` (EN) or `ticket: предупреждение: файл блокировки был подменён во время удержания — изменение применено; проверьте результат` (RU). Treat that line as informational: never read it as a parse failure or as a failed mutation, and verify the result as it says. It appears only on a mutating command that takes the store lock; read-only commands never take it, and on Windows it never appears — an open lock file cannot be unlinked there.

## Store scopes: project vs general

ONE invocation resolves exactly ONE directory through four tiers (first match wins: `-C` → `$TICKETS_DIR` → upward scan → project registry); there is NO merged default view — the multi-store commands below are the only combined output.

| Scope | Directory | How it is used |
|-------|-----------|----------------|
| Project | the `tickets/` found by the upward scan or a registry entry | plain commands from inside the project tree: `ticket new "..." -t BUG -p high`, `ticket list`, `ticket set N done "..."` |
| General | the BUILT-IN general store `os.UserConfigDir()/ticket/tickets/` (Linux `~/.config/ticket/tickets/`, macOS `~/Library/Application Support/ticket/tickets/`, Windows `%APPDATA%\ticket\tickets\`), reserved project name `general` | explicit access only: `ticket -C "$HOME/.config/ticket/tickets" ...`, `TICKETS_DIR`, `ticket show N --project general`, `ticket list --stores general` |

The **project registry** is `ticket.json` next to the general store (`os.UserConfigDir()/ticket/ticket.json`): schema `version` 1 (accepted and upgraded on the first write) or 2 (written), required `version`/`projects`, absolute paths only, case-sensitive TrimSpace-normalized names, `general` reserved, duplicates refused — the full contract lives in `docs/configuration.md`. The CLI writes the registry through `ticket projects add|edit|remove`; every other command only reads it. An absent file is an empty registry. The registry tier runs only when the scan found nothing: the resolver walks the cwd ancestors and picks the entry whose path or project root contains the cwd.

```bash
ticket -C "$HOME/.config/ticket/tickets" init                     # general store, once: store + archive/ + deleted/
ticket -C "$HOME/.config/ticket/tickets" new "..."                # a general ticket (attributed to general automatically)
ticket list --all-projects                                        # general + every registry project
ticket show N --project general                                   # read one general ticket from anywhere
ticket init                                                       # project store, once (creates ./tickets)
```

Rules that keep the two scopes apart:

- 🔴 The general store is NEVER a fallback and is never auto-created: without an explicit selector the CLI sees only the project tree, and outside such a tree exits 1 with `cannot locate tickets dir` — even when the general store is fully populated. `mkdir` alone enables nothing; create it via `init`.
- 🔴 A `TICKETS_DIR` exported in the shell profile OVERRIDES the project scan for every command in every cwd (the env tier beats the scan tier), so a plain project `ticket list` silently reads the general store instead. Prefer a per-command assignment or no export at all.
- Attribution is automatic: the built-in general store is attributed to `general`, a registry path to its registry name, anything else keeps the legacy `basename(dirname(store))` name. `ticket stores` shows the resolved store, tier and path. `-P general` is no longer needed for general tickets.
- 🔴 `-P <project>` is ticket METADATA, NEVER a store selector: `new` sets it, `list` filters on it, `normalize` limits the run to it and `edit --project` rewrites it — but `ticket list -P general` outside a store still exits 1 with `cannot locate tickets dir`. The store selectors are `--project <name>` (`show` only) and `--all-projects`/`--stores` (`list` only); the mutation commands (`set`, `edit`, `comment`, `section set`, `archive`, `delete`) take NO selector — use `-C`.
- The path is NEVER tilde-expanded: write `"$HOME/.config/ticket/tickets"`, not a quoted `'~/...'` (that resolves to `<cwd>/~/...`).

## Documentation verification

`verified_on` (frontmatter) is the date of the last verification pass of this document against a real `ticket` build. There is NO binary-version field in the frontmatter: the verified build is recorded in WORDS in the File History table below (the latest pass, on 2026-12-02, ran the mandatory fence check against the build of this branch — `ticket help` output unchanged, `diff` exit 0 — and checked the documented `Tool` slot against that build; the release build `ticket version 2.2.0`, commit 1dfa7e9, does NOT contain the slot yet — details in the 1.34 row), and the actual version is always available from `ticket version` of the installed binary. `verified_on` MUST be refreshed with `version` and `modified` on every verification pass and on every change to the documented behaviour.

The INSTALLED copy (`~/.agents/skills/ticket-cli/`) is a BYTE-FOR-BYTE copy of this REPOSITORY copy (`skills/ticket-cli/`): `cp skills/ticket-cli/{SKILL.md,reference.md} ~/.agents/skills/ticket-cli/`. There is exactly ONE mandatory check, run against the real binary: the `reference.md` fence body equals `ticket help` of the installed binary with its version line replaced by the `ticket version <ver>` placeholder — `diff` must report 0 differences. Metadata rebuilds (`version`/`modified`/`verified_on`) and new File History rows belong to the repository copy only.

A fence that disagrees with the binary means the BINARY is stale or newer than the skill: rebuild it by the build gate in `AGENTS.md` ("Commands (Go)": clean tree, `VER` from an explicit SHA) and repeat the check — never patch the skill with a post-merge commit. Because the version line no longer depends on a merge commit, a skill publication fits entirely INSIDE the pull request; commits to `main` go through a PR with green CI, and there are no exceptions.

## Commands

### Global flags

Two flags are global, and both are accepted ONLY before the command name: a flag-like token after the command name is a subcommand argument and is rejected (e.g. `ticket list --verbose` fails).

`-C <path>` / `-C<path>` / `--tickets-dir <path>` / `--tickets-dir=<path>` — the value is the path to the tickets directory itself (not a parent). Overrides `TICKETS_DIR`. For every store-resolving command (`new`, `list`, `show`, `set`, `edit`, `comment`, `section set`, `recover`, `delete`, `archive`, `normalize`) the target MUST already exist — a missing path is exit 1 with `invalid tickets dir (--tickets-dir): path does not exist: <path>`. The store is NOT resolved by a bare invocation (usage), `help`/`--help`, `version` and `update-check`: a nonexistent target is simply ignored there (exit 0, and `3` for update-check when a release exists). `init` is the one command that accepts and CREATES a missing target, and its value is the store directory itself, not a parent: `ticket -C "$HOME/.config/tickets" init` creates exactly that directory (see `init`); it is also the only command that skips the upward scan — it creates, it does not resolve. An ordinary `-C` on an existing empty directory is accepted too (bootstrap via `new`). The value is never tilde-expanded.

`--verbose` enables the debug log; `TICKET_LOG=<path>` sends the records to that file instead — the file wins over the flag. Log records NEVER reach stdout: stdout stays pure command output.

Record format, destinations, failure behaviour and the complete event list are owned by `docs/configuration.md` (`## Debug log (--verbose / TICKET_LOG)`) — this skill cross-references them and does not repeat them.

### Database mode (part 1)

`ticket db ping|status|init` switches the CLI to PostgreSQL (mode D). Mode D is also switched on by a store command that carries a DSN — `--db <dsn>`, key `db` in `--config <path>` or `TICKETS_DB_URL`; `version`, `help`, `update-check`, `projects`, `stores`, `init` and `comment --schema` never switch. In mode D no ticket files are opened, written or locked and no tickets directory is needed; the store commands are NOT implemented yet in part 1 — they exit 1 with `mode D: command not yet implemented (part 2)`.

DSN, first match wins: `--db <dsn>` → key `db` in `--config <path>` → `TICKETS_DB_URL` → default `postgres://ticket_app@127.0.0.1:55432/tickets?sslmode=disable`. A password inside `--db` is refused — use `TICKETS_DB_PASSWORD`, `PGPASSWORD` or key `db_password` in a `0600` `--config` file. `--db`, `--config` and `--as <login>` are accepted before the command and after the `db` subcommand; `--env PROD|TEST` belongs to `db init` only.

`db init` needs an owner-role DSN — the role `ticket_owner` or a member of it — from `--db`, key `db` in `--config <path>` or `TICKETS_DB_URL`; the default `ticket_app` is not an owner, and the GPG signatures of the built-in migrations are verified before any change to the base (the read-only label and schema probes run first). `db init` applies the schema changes and writes the environment label (default `TEST`); it fails closed BEFORE any change when the base is labelled PROD by ANY source — the `ticket.env_meta` row or the `ticket.env_label` parameter — and when the label cannot be read (exit 1), while `--env PROD` on a non-PROD base is allowed. An existing schema `ticket` is refused without `--reset` (exit 1); `--reset` is a bare switch of `db init` (a glued `--reset=…` is a usage error) that drops only that schema (`DROP SCHEMA ticket CASCADE`) and initialises from scratch. In part 1 `db init` is the only command that uses `--as` — as the audit field `set_by` of the label (the flag value, or `db init` without the flag), while key `as` in `--config <path>` and `TICKETS_AS` do not affect it; the principal of the data commands comes with part 2+. `db ping` and `db status` need neither an owner role nor `--as`, and `db status` prints the label state first and exits 0 in every label state. Exit codes: `0` success; `1` configuration, connection, owner-DSN or label error, unknown subcommand, and every store command in mode D.

Schema migrations on an existing base are applied by the separate binary `ticket-migrate [--db <dsn>] [--config <path>] [--prod] [--dry-run]`: the GPG signatures of the built-in migrations are verified before anything else, `--prod` is required on a base labelled PROD (without it the run refuses with `base is labelled PROD; pass --prod to apply migrations`, exit 1), a successful run prints `ticket-migrate: applied N migration(s); schema version N`, and `--dry-run` changes nothing while printing the label line, `schema version N` or `no schema`, then `pending N <name>`, `signer <fingerprint>` and the full SQL of every pending migration — or `no pending migrations`.

The full help text is not duplicated here: the RU fence is `reference.md`, the EN fence is `docs/usage.md`.

### `init`

```text
ticket init
ticket -C <path> init
```

Creates the store itself plus `archive/` and `deleted/` inside it. The store is, first match wins (NO upward scan): `-C`/`--tickets-dir` → `$TICKETS_DIR` → `<cwd>/tickets`. An explicit target is made absolute but NOT existence-checked and NOT symlink-resolved — `init` is exactly the command that creates a missing target — and `tickets` is NEVER appended to it: `ticket -C /tmp/gen init` creates `/tmp/gen`, `/tmp/gen/archive` and `/tmp/gen/deleted`, NOT `/tmp/gen/tickets`; run with no flag or env, it creates `<cwd>/tickets`, `<cwd>/tickets/archive` and `<cwd>/tickets/deleted`. It prints the localized initialized message naming the created store.

Idempotent: a repeat run prints the same message and exits 0. Exit 1 if the store or either subdirectory exists as a non-directory (file/FIFO/broken link) — never overwrites, and a conflict is detected before anything is created, so no partial structure is left behind. It does NOT install the binary.

`-C` MUST precede the command name like every global flag: `ticket init -C <path>` is NOT parsed as a flag — the init does not run at all. It prints the full usage text to stdout (byte-identical to `ticket help`), leaves stderr empty, exits 1 and creates nothing.

### `new`

```text
ticket new "<brief>" [-t BUG|OPS|TD|ENH] [-p low|normal|high] [-d "<details>"] [-w who] [-P <project>]
```

Creates a ticket with status `open` and prints the file path. `-w` sets the author. `-P` overrides the project (default: basename of the tickets-dir parent); a stderr warning is printed when a project name is seen for the first time.

Details input (`-d`): plain text is used literally; `@<file>` reads that file; `@@name` reads the file named `@name` (exactly one `@` is stripped — `@@` is NOT an escape); `-` reads stdin; a bare `@` (no path) is an error. A payload path is NOT tilde-expanded: `-d @~/x` fails with a read error for a file that plainly exists, because the shell expands a tilde only at the start of a word — `--file ~/x` works only because the shell expanded it before `ticket` ran. Pass absolute paths (`$HOME/x`) for every payload. 🔴 stdin is the BARE `-d -`: `-d @-` is NOT stdin — it names the file literally called `-` and fails with a read error, creating no ticket. The content is copied byte for byte — no trimming, no newline conversion, no size limit (more than 64 KiB is accepted); an empty file or empty stdin gives an empty `Details` value — the created ticket then shows the Details format block (the same as `-d ""`). A failed read prints a localized message and creates NO ticket.

Details format: a numbered list, one item per line — `N. <what> — <file:line>; <fix>` (RU: `N. <что> — <файл:строка>; <решение>`). The payload must carry real newlines: an inline `-d` argument is a single line, so items written as `1. … 2. … 3. …` inside one argument are stored as one line and the list is lost — write the payload to a file and pass `-d @<file>`. A ticket created without `-d` — or with an empty `Details` value, e.g. from an empty file or stdin — gets the same rule as a format block in `Details`.

### `list`

```text
ticket list [active|open|wip|done|closed|archive|deleted|all] [-P <project>] [--type BUG|OPS|TD|ENH] [--priority low|normal|high] [--json] [--all-projects | --stores <name,name>]
```

Default is `active` (= open + wip). `archive` lists tickets already moved into `tickets/archive/` (done/closed only). `deleted` lists soft-deleted tickets from `tickets/deleted/`; every OTHER mode — `active`, `open`, `wip`, `done`, `closed`, `archive` and `all` — HIDES them, and `all` keeps its old meaning: the main directory only. `-P` filters by project (exact, case-sensitive); the project column appears when projects in the output differ. `--json` (since v1.2.3, T-0081) prints a JSON array with 6 fields (`number, status, type, priority, title, created`); empty result = `[]`.

`--type` (`BUG`/`OPS`/`TD`/`ENH`) and `--priority` (`low`/`normal`/`high`) filter by the ticket metadata: exact values, case-sensitive. They combine with the status and `-P` filters by AND, so `ticket list open --type BUG --priority high -P proj` needs all four to match.

Each of these flags takes the NEXT token as its value, even when that token looks like a status or another flag: `--type open` is an invalid type, not a status filter. An invalid or empty value is an error (exit 1) — `ticket list --type BUGX` prints `ticket: type must be one of: BUG OPS TD ENH` to stderr. No matches is NOT an error: the plain output prints `No tickets (active --type BUG).` and `--json` prints `[]`, both with exit code 0. `archive` selects the archive as the source and `deleted` selects `tickets/deleted/`; the status filter does not apply to either, but `--type`, `--priority` and `-P` do (AND).

**Multi-store mode.** `--all-projects` lists the built-in general store first, then every registry project in JSON order; `--stores a,b` lists only the named stores (general and/or registry entries) in the given order — empty, repeated or unknown names are exit 1 before any output. The two flags are mutually exclusive, never repeat, REPLACE `-C`/`$TICKETS_DIR`/the scan (the current store is not added) and work from any cwd, even one where no store resolves. Every row carries the STORE column — the resolved store name (general / registry name / legacy basename), NOT the ticket's `Project` field; numbers are never globally sorted or deduplicated (the same `T-0001` in two stores is two rows). Filters apply per store with the usual semantics. `--json` with a scope flag is exit 1 (the six-field DTO is not extended); an unavailable store is a stderr warning and a skip (exit 0); duplicate/parse warnings get a `[store]` prefix. A single name (`--stores a`) is still multi-store mode.

### `search`

```text
ticket search <term…> [--type BUG|OPS|TD|ENH] [--priority low|normal|high] [-P <project>] [--status open|wip|done|closed] [--where main|archive|deleted] [--limit N] [--json]
```

Read-only (never takes the store lock) full-text search across the main directory, `archive/` and `deleted/` at once. It updates the `.ticket-index.gob` cache itself and falls back to a direct scan when the index is missing, unavailable or corrupt. Matching is a case-insensitive start of a Unicode word over seven sections (`title`, `summary`, `details`, `user-comments`, `comments`, `journal`, `other` — unknown headings); every term must occur at least once (AND), though different terms may match in different sections.

- `--where main|archive|deleted` restricts the locations and is repeatable (default: all three). `--type`/`--priority`/`-P`/`--status` filter by exact case-sensitive values and combine with the terms by AND; `--status` accepts `open|wip|done|closed` only; `-P` is a metadata filter, NEVER a store selector. Value flags keep the last value on repeat; a repeated `--json` is exit 1.
- Plain output prints two lines per hit: a header formatted as `T-%04d  %-7s  %-7s  %s` (number, status, where, `TYPE: title`) and a four-space-indented line `[sections] snippet` (matched sections in canonical order plus the first matched line). Order is `main` → `archive` → `deleted`, then by number; the same number in different directories yields two hits (never deduplicated).
- `--json` prints an array of 7-field objects (`number`, `status`, `where`, `type`, `title`, `sections`, `snippet`); empty result = `[]`.
- `--limit N` caps the output (default 50, `0` = no limit; negative/non-integer is exit 1); truncation prints `ticket: showing N of M matches (--limit 0 shows all)` (RU: `ticket: показано N из M совпадений (--limit 0 — без лимита)`) on stderr with exit 0.
- Exit codes: `0` on success including NO matches (plain prints `No matches.` / RU `Совпадений нет.`, `--json` prints `[]`); `1` on usage errors (no/blank terms `ticket: search requires at least one term`, invalid enum/`--where`/`--limit` values, missing flag value, unknown flag, repeated `--json`). Parse, duplicate and index write warnings go to stderr with exit 0; unreadable sources are not searched. Code `2` is never returned.

### `index`

```text
ticket index rebuild|status|dump|watch
```

`.ticket-index.gob` is a derived gob cache, not a source of truth (files are authoritative; the index can be deleted at any time). Every single-store command reconciles it and writes it when changes are pending; a missing, unavailable or corrupt index falls back to a direct scan. The only access boundary is file-system permissions (fail closed): unreadable sources are excluded with a `not-readable` warning, a read-only store is detected before any write and commands work by scan, and an index write failure warns on stderr without changing the exit code — except `rebuild` (exit 1, old index kept).

- `rebuild` — rewrites the index from all tickets and prints `index rebuilt: N tickets` (RU: `индекс пересобран: N тикетов`).
- `status` — writes nothing; prints state `ok`/`unavailable`/`corrupt`, ticket count, build time, format version, read-only flag, pending changes and unreadable sources; always exit 0.
- `dump [--json]` — writes nothing; `--json` prints an array of `number, status, where, type, title, sections, snippet`; an unavailable or corrupt index prints `[]` plus a stderr warning.
- `watch` — updates the index on file events, rescans every 60 seconds (an event queue overflow also triggers a full rescan) and prints event lines to stderr; a failed subscription is exit 1, Ctrl+C is exit 0, and the store lock is not held.
- Above 10 000 tickets (`internal/index/scale.go`) the index warns on stderr `ticket: warning: index contains N tickets (over 10000); a future DB backend may be preferable` (RU: `ticket: внимание: индекс содержит N тикетов (больше 10000); в будущем предпочтительнее backend на БД`); the exit code is unchanged.

Full contract: repo `docs/usage.md` (`## Search`, `## Index`) and `reference.md`.

### `show`

```text
ticket show <number|filename> [--section <name>] [--json] [--project <name>]
```

Shows a ticket; searches `tickets/`, `tickets/archive/` and `tickets/deleted/`. A duplicate number is exit 2 with every conflicting absolute path on stderr; an exact filename selects one file out of the duplicate. Three mutually exclusive modes: **plain** (no flag) prints the file with control characters escaped — C0 (except LF and TAB) and DEL as `\xNN`, C1 and bidi/zero-width format runes as `\uNNNN`, invalid UTF-8 byte by byte — and only WARNS about extra arguments (exit 0 — a lone glued `--section=<name>` counts as one); **`--section <name>`** prints just the section body plus one LF (`summary`, `details`, `user-comments`, `comments`, `journal`, aliases `brief` and `user_comments`; an empty or absent section is exit 0 with an empty stdout, an unknown name exit 1); **`--json`** prints one JSON document with `number, status, type, priority, project, title, summary, created, who, details, user_comments, comments, journal[], unknown, unknown_encoding, warnings[]` — the status comes from the FILE NAME, dates are RFC3339 or `""`, `journal[]` holds objects (`{at, from, to, who, comment, archived}`) instead of markdown lines, the `unknown` tail is lossless (UTF-8 text or base64), parse warnings ride along, diagnostics go to stderr only and the document ends with one LF. In both new modes the flags are validated BEFORE the ticket is read: an unknown, repeated or glued flag, extra positionals, `--section`+`--json` or a missing ticket argument are exit 1 with an empty stdout. Escaping applies to plain, `--section`, `list`, `search`, help and stderr; `--json` output is unchanged.

`--project <name>` (split form only — the glued `--project=name` is refused, exit 1) selects the store — `general` or a registry entry — then runs the ordinary `show` against it: it works from any cwd and composes with `--section`/`--json`. An unknown name or a stale (moved/deleted) project path is exit 1; an in-store duplicate number keeps the ordinary exit 2. `--project` is a store selector; `-P` stays the filter/metadata flag and never selects a store.

### `projects`

```text
ticket projects
```

Prints the registry inventory as the table `PROJECT PATH EXISTS TICKETS STALE DESCRIPTION`: the built-in `general` store first, then the registry entries in JSON order; stale entries are never hidden. `EXISTS` is `yes`/`no`; `TICKETS` is the parsed-ticket count across main+archive+deleted (`-` when the store is missing); `STALE=yes` applies to registry entries only — the built-in general store legitimately does not exist before `init` and is never stale. Missing/moved entries are diagnostics with a stderr warning, NOT an error (exit 0); a broken registry or an undeterminable user config directory is a localized exit 1.

### `projects add` / `projects edit` / `projects remove`

```text
ticket projects add <name> <path> [--description "<text>"] [--reason "<text>"]
ticket projects edit <name> [--path "<path>"] [--description "<text>"] --reason "<text>"
ticket projects remove <name> --reason "<text>"
```

These are the ONLY commands that write the registry (`os.UserConfigDir()/ticket/ticket.json`); every other command reads it. `add` appends an entry, `edit` rewrites only the fields the flags name, `remove` drops the entry — each one appends an audit record (`at`/`action`/`project`/`reason`/`actor`/`changes`) and refreshes `updated_at`.

- 🔴 `--reason` is REQUIRED for `edit` and `remove`: absent or blank after `TrimSpace` is exit 1 and nothing is written. For `add` it is optional and an empty one becomes the localized default reason.
- `edit` needs at least one of `--path`/`--description` (exit 1 otherwise) and an edit that changes no field is refused (exit 1) with the file untouched. `created_at` is preserved — empty for an entry inherited from a version 1 registry, which renders as the localized `unknown`; backfilling would falsify the history.
- Flags are the SEPARATED `--flag <value>` form only: `--flag=<value>` is an unknown flag (exit 1), a repeated flag keeps the LAST value, and the value is consumed blindly, so a value that looks like a flag is still the value. Which flags exist depends on the subcommand — `add` takes `--description`/`--reason` (its path is a positional), `edit` takes all three, `remove` only `--reason`; an unsupported flag is `unknown flag` (exit 1), never silently ignored. A surplus positional is `unknown flag` too; a missing one prints the usage document (exit 1).
- Names and paths are validated on every write by the same rules the loader applies: the name is TrimSpace-normalized, non-empty, without CR/LF or a comma and never `general`; the path is non-empty and ABSOLUTE — no tilde or `$VAR` expansion, no automatic `Clean`; a duplicate name, a directory already used by another entry (directory identity, not string prefix) or the built-in general store is refused (exit 1). A broken registry is refused BEFORE it is replaced: the bytes stay intact.
- A write replaces the file through a temp file renamed over the original and the read-modify-write is serialized by an OS lock on `ticket.json.lock`, so two concurrent writers do not lose updates; on Unix the file is `0600`.
- 🔴 Downgrade hazard: the registry becomes `version: 2` on the FIRST write and an older binary refuses that version. Upgrade the binary before writing.
- Exit codes: `0` success (a localized `... added|updated (created ..., updated ...)` line, or `... removed` without timestamps, on stdout); `1` for every refusal — usage, validation, unknown project, no change, broken registry, failed write.

### `stores`

```text
ticket stores
```

Prints the selected-store diagnostics: the line `selected=<project|-> tier=<--tickets-dir|TICKETS_DIR|scan|registry|none> path=<...|->`, then the same inventory table as `projects`. An unresolved ordinary store is diagnostics (`tier=none`), not an error — exit 0; a broken registry or a failed explicit `-C`/`TICKETS_DIR` path is exit 1.

### `stores migrate`

```text
ticket stores migrate [--yes]
```

Moves the PRE-T-0249 store — `os.UserConfigDir()/tickets` (Linux `~/.config/tickets`, macOS `~/Library/Application Support/tickets`, Windows `%APPDATA%\tickets`) — into the built-in general store `os.UserConfigDir()/ticket/tickets`, keeping every file name, number, status and byte. It is a DRY RUN unless `--yes` is given.

- 🔴 A dry run writes NOTHING: no target directory, no lock, no temp file, no backup. It prints one `<name> <new|present>` line per transferable ticket (`tickets/`, `tickets/archive/`, `tickets/deleted/`; only canonical `T-NNNN-<status>.md` regular files count) plus a summary naming the target store.
- 🔴 `--yes` is a BARE switch: `--yes=true`, `-y`, `--force`, a positional argument and a repeated `--yes` are usage errors (exit 1). `-C`/`--tickets-dir` and `$TICKETS_DIR` are IGNORED — the source and the target are the global locations.
- 🔴 All-or-nothing, two passes: every file is compared with the target store BYTE FOR BYTE first. A same-named file with different bytes aborts the whole run before a single write (exit 1, the legacy store untouched); identical bytes mean "already migrated" and are skipped, which is what makes a retry pick up the remainder.
- Publication keeps a target file that already exists (a no-replace link, never a rename over an existing name) and syncs before closing; the legacy directory then becomes `<config>/ticket/backups/legacy-tickets-<ts>` in ONE rename (a verified copy plus delete only when the rename reports a cross-device move).
- Names and numbers are never rewritten or deduplicated: the numbering is per store, so `T-0001` stays `T-0001` with its status and its body. The registry `ticket.json` is neither read nor written.
- Exit codes stay inside 0/1: `0` plan printed, migration applied, nothing to migrate; `1` usage, unsafe legacy path (symlink or regular file), held lock, conflict, failed publication or backup.

`ticket stores` and `ticket projects` print a one-line stderr hint naming the legacy store when it exists; it never changes their stdout or exit code.

### `set`

```text
ticket set <number> <status> ["comment"]
```

Renames the file and appends a journal line. Re-setting the SAME status WITH a comment appends a journal entry only (no rename); the same status WITHOUT a comment is an error. Moving an archived ticket to `open`/`wip` returns it from the archive into work.

The comment may be a SOURCE, but only when it is ONE argument: `-` is stdin, `@<file>` is the content of that file, `@@name` is the file named `@name` (exactly one `@` is stripped, `@@` is not an escape); any other single argument is used literally. `@` alone as that ONE argument is an error (exit 1). The content is copied byte for byte, except that exactly ONE trailing LF or CRLF is stripped (the newline `echo` or an editor appends). Any other CR or LF inside it — `x\n\n`, a lone trailing CR, an embedded or multi-line payload — is refused (exit 1) and nothing is written, so the ticket name, its bytes and the journal stay unchanged. An empty source yields an empty comment (a same-status `set` then fails as it does without a comment). TWO or more comment arguments are joined with a single space and used literally (no file, no stdin — a flag-like `-x` stays literal; the join strips nothing, not even a trailing newline). Trade-off: a lone `-` or `@...` argument is never a literal comment, and two arguments are not a byte-exact escape (the join inserts a space); `-` on a terminal reads stdin until EOF (Ctrl-D).

`deleted` is terminal and read-only, and `set` NEVER assigns it: naming that status, or addressing a ticket whose file lives in `tickets/deleted/`, is refused (exit 1, file unchanged). There is no undelete — a reopen to `open`/`wip` is not supported for a deleted ticket.

### `edit`

```text
ticket edit <number> [--title <title>] [--type BUG|OPS|TD|ENH] [--priority low|normal|high] [--project <project>]
```

Edits metadata in place: only title/type/priority/project of an existing ticket; the status and the file name stay unchanged. The body changes only where the edit demands it: a default Summary follows the new title, the Journal gains one line per changed field, and every unrelated section (Details, user comments, comments) is preserved as it was. The number comes first, then ONLY long split-form flags — the glued `--title=value` form is NOT recognised and there are no short flags. Order is free, a repeated flag is last-wins; an unknown flag, a missing value or an extra positional argument is exit 1, and so is a call without any field.

Values are validated before anything is written (the journal-unsafe rule applies to both `edit --title` and `edit --project`): an invalid type/priority, a whitespace-only title/project, a leading dash in the title, or journal-unsafe characters (C0 except TAB, DEL, C1 0x80–0x9F, invalid UTF-8) in title or project are exit 1 with no write; empty/whitespace-only and leading-dash titles have their own messages, separate from the journal-unsafe message. ANY explicitly passed value that equals the current one rejects the WHOLE operation (exit 1, nothing written) — even when other fields would change. Success is SILENT: exit 0, empty stdout/stderr — except the lock-swap warning line on stderr (see Context).

Each changed field appends its OWN journal line `<field>: old → new` in the fixed order title → type → priority → project, under one timestamp and one author; the status transition of the line is the current status (From = To), so values with parentheses round-trip. A title change rewrites the H1 and updates Summary only when Summary was the default (empty or equal to the old title); a custom Summary survives. Archived tickets are edited in place — no reopen, no move; `--project` rewrites only the metadata field: there are no per-project directories and nothing moves. A ticket whose file lives in `tickets/deleted/` is refused (exit 1, nothing written): deleted is terminal, `edit` cannot resurrect it.

🔴 The ticket CONTENT language rule applies to the values you pass: write the new title/details in **Russian** (project rule since 2026-11-06); flag values and file names stay English.

Exit codes: `0` — silent success (plus the lock-swap warning on stderr when it applies, see Context); `1` — usage/validation error, an explicitly unchanged field (no write), or a ticket whose file lives in `tickets/deleted/` (refused before any write); `2` — ambiguous number, like `show`/`set`.

### `comment`

```text
ticket comment <number> [-] [--file <path>] [--json] [--schema]
```

Appends a text block to `## Comments` — NEVER a replacement; status and metadata stay untouched. The payload source is exactly one of `-` (stdin) or `--file <path>`; no source or both is exit 1 and the terminal is never read. stdin is the primary channel: heredoc on Unix, pipe on Windows. The input is read and decoded BEFORE the lookup — a refused input leaves the file and journal byte-identical.

- 🔴 An empty payload is refused (exit 1). A payload markdown-heading line (1–6 `#` then whitespace or end of line) is refused (exit 1) with its line number. A bash code excerpt whose lines start with `#` (comments, `# WHY:` headers) is refused too: quote it as an indented block (four spaces) or prefix each such line with a non-`#` word — indentation keeps the line out of the heading guard, a fenced block does not.
- `--file` is read byte for byte (trailing CR/LF trimmed); only separate `--flag value` pairs after the number.
- `--json` — the strict single-field object `{"text":"<payload>"}`; unknown fields, invalid JSON or trailing garbage are exit 1, never a plain-text fallback. `--schema` prints the JSON Schema (exit 0, no lookup, no write) and cannot be combined with a source (exit 1).
- Success is silent (exit 0) — except the lock-swap warning on stderr (see Context); the journal records `comment: +N lines`. Exit codes: `0` ok; `1` usage/IO/empty/heading/deleted/not found; `2` ambiguous number.
- 🔴 Write the comment text in **Russian** (project rule); NEVER write secrets; NEVER write `## User comments`.

### `section set`

```text
ticket section set <number> <section> [-] [--file <path>] [--json]
```

REPLACES the whole body of an editable section: `summary`, `details`, `comments` (canonical CLI tokens, case-insensitive; `brief` = `summary` alias; surrounding whitespace trimmed, inner spaces not normalised).

- 🔴 Protected sections — `user-comments` («Комментарии от пользователя») and `journal` («Журнал») — and unknown names are refused (exit 1) with the editable list. The agent NEVER writes «Комментарии от пользователя».
- Same payload contract as `comment`: exactly one of `-`/`--file`, strict `--json` object `{"text":"<payload>"}`, heading guard, separate flag pairs, input decoded before the lookup.
- An empty payload CLEARS the section (an empty summary renders as the title) — unlike `comment`, empty is allowed here.
- Success is silent (exit 0) — except the lock-swap warning on stderr (see Context); the journal records `section <token>: replaced`. Exit codes: `0` ok; `1` usage/IO/protected/heading/deleted/not found; `2` ambiguous number.

### `recover`

```text
ticket recover <number> <new-file> [--yes]
```

Repairs the pair an interrupted status change leaves behind (`T-NNNN-old.md` + `T-NNNN-new.md`, e.g. `T-0007-open.md` + `T-0007-done.md`): `show`, `set` and `archive` report the number as ambiguous (exit 2) and print both conflicting ABSOLUTE paths. `<new-file>` is the basename from that diagnostic (e.g. `T-0007-done.md`) — it selects the canonical file, and the path is NEVER guessed: the basename is matched against `tickets/`, `tickets/archive/` and `tickets/deleted/` (an identical basename in two dirs is a refusal).

Only the exact crash signature is accepted: the new file must equal the old one plus exactly one trailing journal entry `From=old status → To=new status`, and the old file must LACK that entry. The comparison runs after parse/render (all fields, unknown/RawTemplates included), so any other difference is rejected and the pair is left byte-identical.

What it does NOT do: it deletes ONLY the old file — the new file is never opened for writing, its content and journal stay byte-identical, no `tmp/` and no recovery journal entry are created. Repeating the command when only the new file remains is a conservative no-op with exit 0, and so is a single file that is already named `<new-file>`: recover only checks that the wanted name is on disk, it cannot prove that this is the previously saved file rather than a lone stale one, so exit 0 never proves that a recovery happened. The keep-old choice is refused; roll the status back afterwards with a normal `ticket set <number> <old-status> "reason"`. A crash pair that includes `tickets/deleted/` (an interrupted `delete`: the stale source in the main directory plus `T-NNNN-deleted.md`) is recovered by the same signature rule — keeping the deleted file succeeds, keeping the stale source stays the ordinary keep-old refusal — and it does NOT undelete anything: the ticket stays terminal.

Confirmation: without `--yes` it prints keep/discard and asks yes/no; a non-TTY run without `--yes` exits 1 having done nothing, so automation MUST pass `--yes`. Any error keeps the pair for a retry, but path reporting differs: the ambiguity report (more than two files, also from `show`/`set`/`archive`) prints every conflicting ABSOLUTE path, while a `RecoveryState` refusal prints only the conflicting BASENAMES (same-status names none). Never assume paths appear in every error — pass the bare basename.

🔴 Run `recover` only in a sandbox (`-C /tmp/…` or `TICKETS_DIR`): it deletes a file — NEVER in the live `tickets/`.

### `delete`

```text
ticket delete <number|filename> [--yes] [--force]
```

Soft-deletes a ticket: the file is MOVED into `tickets/deleted/T-NNNN-deleted.md` — body, metadata, unknown sections and the existing journal are preserved, and exactly one journal line records the transition to `deleted`. Success prints the deleted file's path. `<number|filename>` is ONE ref — a number or an exact basename (for example `T-0001-open.md`), never a path; the exact basename is also how one file is picked out of a duplicate number.

Guards: without `--force` only an `open` ticket in the main directory is deletable; `--force` also covers the other main statuses and the archive. Without `--yes` the command prints the candidate path and asks yes/no; a non-TTY run without `--yes` exits 1 having done nothing, so automation MUST pass `--yes`.

Exit codes: `0` — the ticket is now in `deleted/`; `1` — usage error, not-found ref, already deleted, target collision (that name already exists in `deleted/`), refused confirmation or an I/O error — nothing changes; `2` — an ambiguous number or an identical basename in several directories, every conflicting path printed to stderr and nothing changed. A repeat after a successful delete is `1` (already deleted), never a no-op success.

`deleted` is TERMINAL and read-only: `set` (a reopen to `open`/`wip` included) and `edit` refuse such a ticket (exit 1, file unchanged), `set` never assigns the status, and there is no undelete. `archive` ignores deleted tickets; `list deleted` is the only mode that shows them. Numbers are never reused — the deleted file keeps its number.

🔴 `delete` moves a file: run it only in a sandbox (`-C /tmp/…` or `TICKETS_DIR`), NEVER in the live `tickets/`.

### `archive`

```text
ticket archive [<number>]
```

Moves done/closed tickets into `tickets/archive/`; no number = all closed, with a number = only the given one. Deleted tickets are IGNORED: never moved into the archive and never restored from it.

### `normalize`

```text
ticket normalize [-P <project>] [--dry-run]
```

One-shot migration of legacy ticket files to the canonical markdown layout (the blank line before and after every header, one trailing newline, no CRLF). Only files whose bytes differ from the canonical render are rewritten: the file name never changes and the journal stays as it is, and NO migration journal line is appended — that is the whole point, because a plain `ticket set` used to write "статус: X → X" into every legacy file it touched. The file name is authoritative (V19): a status line in the body that disagrees with the name is rendered to the name's status, silently and without a journal entry.

`--dry-run` prints the paths that would be rewritten and rewrites no ticket files (it takes no lock and no write probe, but opening the store still sweeps orphaned `.tmp` files of finished writers — on a read-only `tickets/` directory it works as long as that cleanup does not get in the way). `-P` limits the run to one project (exact match against the ticket's own Project field, case-sensitive). Changed paths are printed one per line on stdout; warnings such as `ticket: T-0007-open.md: bash-era metadata labels, file left unchanged` go to stderr.

Guarded — these files are skipped with a warning, never silently rewritten. If any file is skipped for incomplete metadata, the run still processes the rest of the batch and then exits `1` (also with `--dry-run`); bash-era label skips and parse warnings alone still exit `0`:

- bash-era label lines (`- Статус:`, `- Приоритет:`, `- Создан:`, `- Проект:`; also with a leading indent, a `*`/`+` bullet and a space before the colon): the parser does not know them, so a rewrite would drop the line;
- incomplete metadata (empty type/priority/project, blank title, zero created date): a rewrite would invent a value.

Deleted tickets are normalised IN PLACE as well: the walk order is main → archive → deleted, an unreadable or invalid deleted file is skipped with the same warning an archived one gets, and the file name stays authoritative. `--dry-run` rewrites no ticket files, deleted files included (opening the store still sweeps orphaned `.tmp` files of finished writers).

🔴 Run it in a sandbox first (`--dry-run` on a copy: `rm -rf /tmp/corpus && cp -r tickets /tmp/corpus && ticket -C /tmp/corpus normalize --dry-run`) — the command rewrites files in place, and `-C` is a global flag: it MUST precede the command name. Exit code 2 is never returned: duplicate numbers are reported like `list` does and both files are migrated.

### `update-check`

```text
ticket update-check
```

Explicit check for a newer release on GitHub — never automatic, never blocks other commands. Per-user cache (24 h), 1 h backoff after a failed check. Exit `0` = up to date / no releases / dev build, `3` = update available, `1` = check failed.

## Exit codes

- `0` — success.
- `1` — error (bad arguments, ticket not found, collision, input or store error, failed update check).
- `2` — ambiguous ticket number: the number belongs to several ticket files; the number and the conflicting files are printed to stderr. Duplicates inside `tickets/deleted/` follow the same split: `list` (any mode) warns and exits 0, `show` exits 2 with every conflicting path, and `set`/`edit`/`comment`/`section` refuse a deleted ticket with exit 1.
- `3` — update available: the explicit `ticket update-check` found a newer release on GitHub.

`ticket normalize` uses only `0` and `1`: it never reports an ambiguous number (both files are migrated and the duplicate is warned about) and never returns 2. Exit `0` means no ticket was skipped for incomplete metadata; exit `1` also covers one or more incomplete-meta skips after the batch finishes (including `--dry-run`).

`ticket edit` uses `0`/`1`/`2`: `0` — silent success (plus the lock-swap warning on stderr when it applies); `1` — a usage/validation error or an explicitly unchanged field (the whole operation is refused, nothing is written); `2` — ambiguous number (both conflicting absolute paths on stderr).

`ticket comment` and `ticket section set` use `0`/`1`/`2`: `0` — silent success (parse warnings and the lock-swap warning on stderr); `1` — usage, I/O, a protected/unknown section, an empty comment payload, a heading-guard refusal, a deleted or missing ticket; `2` — ambiguous number (every conflicting absolute path on stderr). A missing ticket is `1` — there is no separate not-found code.

`ticket recover` reuses these codes: `0` also covers a conservative no-op (a repeat after a successful recovery, or a single file already named `<new-file>`) and never proves that a recovery happened; `1` covers a usage error, a refused confirmation, a missing file, an I/O error (archive scan included), the keep-old choice and a selection that is not the crash pair; `2` means the number cannot be recovered automatically — more than two files, diverging content or equal statuses. A divergent pair is `2`, never `1`.

`ticket projects` and `ticket stores` use only `0` and `1`: missing/stale registry entries and an unresolved ordinary store are diagnostics (exit 0); a broken registry, an undeterminable user config directory, a usage error or a failed explicit `-C`/`TICKETS_DIR` path is exit 1. Multi-store `list` keeps the ordinary list semantics: exit 0 with stderr warnings for unavailable stores, exit 1 for scope-flag errors (conflict, repeat, empty/unknown name, `--json` combination).

## Status lifecycle

`open` → `wip` → `done` / `closed`; `deleted` — terminal.

`deleted` is assigned ONLY by `ticket delete` (an ordinary `set` never produces it). Once a ticket is deleted, `set` (including any reopen) and `edit` refuse it and there is no undelete; `recover` only closes crash pairs and never resurrects a deleted ticket. `archive` ignores deleted tickets; `list deleted` is the only mode that shows them.

| Status | Meaning |
|--------|---------|
| `open` | new |
| `wip` | in progress |
| `done` | fixed |
| `closed` | rejected / duplicate |
| `deleted` | soft-deleted into `tickets/deleted/` — terminal, read-only |

Types: `BUG` — breakage; `OPS` — incident/maintenance; `TD` — tech debt; `ENH` — enhancement.

## Ticket file format

Labels are bilingual under the RU default locale:

- Header: `# T-NNNN · TYPE: title`.
- Bullets: `- Status (Статус):`, `- Priority (Приоритет):`, `- Created (Создан): … · by (кем): …`, `- Project (Проект):`.
- `- Tool (Инструмент): ticket v2.2.0` — OPTIONAL provenance slot after `- Project (Проект):`: the `ticket` version that wrote the file LAST (the writer, not the author); a dev build writes `ticket dev` (EN locale: `- Tool: ticket v2.2.0`). `new` always writes it; `set`/`edit`/`comment`/`section set`/`archive`/`delete` update it when they rewrite the file; `list`/`show`/`show --json` never touch the file and `recover` does not render it. A file without the slot is valid and canonical — `normalize --dry-run` reports nothing for such a store, and `normalize` adds the slot only in the files it rewrites anyway. An older binary keeps the line but moves it below the meta block on the next rewrite; `normalize` from a new build restores the layout.
- Sections: `## Summary (Кратко)`, `## Details (Подробности)`, `## User comments (Комментарии от пользователя)`, `## Comments (Комментарии)`, `## Journal (Журнал)`.
- `Details` — specifics as a numbered list, one item per line: `N. <what> — <file:line>; <fix>`.
- With `TICKET_LANG=en` plain labels are produced: `## Summary`, `- Status: open`.
- Journal line format: `YYYY-MM-DD HH:MM — статус: X → Y · comment (who)`.
- `Journal` is append-only, written automatically by `new`/`set`/`edit`/`comment`/`section set`.

## Pitfalls

1. `ticket new --help` now prints help (bug T-0041 fixed; verified on v1.2.3 — no garbage ticket is created). Still: after `new`, check the created file before moving on.
2. 🔴 Test/smoke runs ONLY in a sandbox: set `TICKETS_DIR` or pass `-C /tmp/…`. NEVER experiment in the live `tickets/` dir (incident T-0023).
3. 🔴 NEVER write secrets (passwords, tokens, keys) into tickets.
4. 🔴 Closing gate: verify the fix FIRST, then IMMEDIATELY `ticket set N done "<comment with evidence>"`. The comment MUST state what was checked: command + result, file:line. `done` without evidence is forbidden; NEVER batch status flips "for later". The `set` comment is ONE journal line: when the evidence needs more than one line, append it first with `ticket comment <N> --file <path>` and keep the `set` comment to a single line naming the commits or commands. State the factual basis only — NEVER attribute a decision to the owner («по решению владельца») unless the owner actually gave it: quote his words verbatim (in «…», with «переписка» or the `## User comments` line when they came from chat) in the `ticket comment` that records the decision — a paraphrase cannot be told from the agent's own assumption, while the quote proves the source. an approval you did not receive is a false record, and the next reader will treat it as consent. If a journal entry turns out to be inaccurate, correct it with a same-status `set` plus a comment (that appends a journal line without renaming, and it works on an archived ticket as well — `show`/`set` address `tickets/archive/`), NEVER by hand-editing the file.
5. 🔴 BEFORE working on a ticket, read its `## User comments` section — the user leaves remarks there; the agent NEVER writes there. The agent's working notes go to `## Comments` — append them with `ticket comment N -` (stdin); `section set comments` REPLACES the whole section, never use it for a note.
6. Tickets with Russian-only headers (`## Кратко`, `- Статус:`) are NOT parsed: those fields stay empty and the next `set` rewrites the file in the current format without them — fix such files by hand. There is no migration command. Files in the pre-MD022 format (current format without the blank line after the heading) are read and normalised on the next `set`.
7. `TICKET_LOCK_TIMEOUT` is a holder-STALL budget, NOT the waiter's wall clock: `ticket` fails when the lock holder makes no progress for the configured value, while a holder that keeps working extends the wait — the holder refreshes the `.lock` mtime about every 250 ms and the waiter extends its deadline on every observed progress, capped at 12× the configured value, after which a heartbeating-but-stuck holder fails the waiter exactly as without progress tracking (`internal/lock/lock_progress.go`, T-0226). This holder-stall behaviour is what the build this skill was verified against ships (`2.0.3`); the deadline error reads `still held by another process ... without holder progress`. The value is a Go duration that must carry a unit (`30s`, `2m`, `500ms`) — the only unit-less value accepted is the literal `0`, and any value `<= 0` means a single lock attempt without waiting — and an empty or invalid value silently falls back to the default — a typo never errors out. Keep the value above the filesystem mtime granularity (FAT 2 s, HFS+ 1 s) and above the ~250 ms refresh interval; raise it for parallel agent runs or CI. The default itself is owned by the code (`defaultLockTimeout` in `internal/store`), so this skill does not repeat the number.
8. `-C`/`--tickets-dir` and `--verbose` MUST come BEFORE the command name; after it the token is a subcommand argument and the command fails — except after `help`/`version`, where it is ignored — see `docs/configuration.md` for the exact messages.
9. 🔴 `tickets/deleted/` is NOT `tickets/archive/`: deleted is terminal and read-only, `list deleted` is the only mode that shows it, `all` hides it, `archive` ignores it, and there is NO undelete — `set` (any reopen included) and `edit` refuse such a ticket and change nothing.
10. Numbers are never reused: a deleted ticket keeps its number in `tickets/deleted/T-NNNN-deleted.md`, and the next `new` skips it. Never renumber or hand-copy a ticket file.
11. 🔴 NEVER pass ticket text inline through the shell when it contains backticks, `$(...)` or quotes — the shell runs the substitution before `ticket` sees it, and the agent's own command safety filter can refuse the whole call outright when the text carries a destructive-looking token (a recursive-delete command, a command substitution), so no ticket is created at all. An inline `-d "..."` built by string interpolation executed every backticked fragment (a command name, a file path), silently dropped those fragments from the stored text, and an unquoted metacharacter made the command fail after earlier tickets were already created. Write the payload to a file first and pass `-d @<file>` (or `-d -` / `--file <path>` for `comment` and `section set`); the CLI copies such a payload byte for byte, so nothing is expanded. An inline argument also carries NO newlines, so a numbered `Details` list collapses into one line even when the shell expands nothing — markers like `1.` inside a single argument do not create items, and the stored ticket reads as mangled while the binary did exactly what it was asked. The payload file must contain real line breaks between items. If a ticket was already created with mangled text, repair it with `ticket section set <N> details --file <path>` (or `summary`) instead of hand-editing the file — that works on `done`/`closed` tickets too and only appends a journal line, so keep the text verbatim and change nothing but the line breaks — then read the body back and count the lines that start with `N.` plus a space (`ticket show <N> --section details`) before calling it fixed. When several tickets in one session were written the same way, sweep them all: a collapsed list is invisible in `ticket list` and only shows in the section body. Check every ticket a failed batch produced too — a shell failure mid-batch leaves a partial set with shifted numbers. The same safety filter hits `ticket set N done "<evidence>"`: an evidence line that merely NAMES a recursive-delete command or a command substitution loses the whole call, and a `set` comment cannot be moved into a multi-line payload (an inner CR/LF is refused, exit 1). Put the long evidence in `ticket comment N --file <path>` and keep the one-line `set` comment free of destructive-looking tokens — paraphrase them instead of naming the command.
12. After a batch that creates several tickets, read back what exists (`ticket list`, then `ticket show <N> --section details`) before continuing: a failed `new` returns exit 1 or 2 and creates nothing, so the numbers you quote in a brief or a report must come from the store, not from the order you intended.
13. 🔴 NEVER chain ticket mutations through a pipe: in `ticket ... 2>&1 | tail -1 && ticket ...` the pipeline reports `tail`'s status, so a refused mutation (a `section set` payload rejected by the heading guard, a not-found number) does NOT stop the chain and later steps run against a state you believe changed. Run each mutation bare or capture `PIPESTATUS[0]`, check the exit code before continuing, and after a batch re-read the ticket (`ticket show <N> --section <token>`) instead of trusting the chain's output.
14. Custom `##` headings a ticket carries after `Details` are part of the `details` body: `ticket show <N> --section details` prints them, `--section "<custom heading>"` is an unknown section (exit 1, with the list of allowed tokens), and `ticket section set <N> details --file <path>` rewrites them together with the details text. Because the heading guard refuses payload lines that start with `#`, flatten such headings into plain text lines when rewriting a details body that contains them — the content survives, the structure does not. A flattened label MUST be a plain line (`Label:` or `Label — text`), never a lone `**Label**` line: markdownlint MD036 (no-emphasis-as-heading) fails `fleet-lint` on the ticket. `ticket new -d @<file>` does NOT run the heading guard, so a freshly created Details may carry `##` headings; only `section set` (and `comment`) refuses them.
15. 🔴 A mutation whose output you suppressed is not evidence. The payload of `comment` and `section set` comes ONLY from `-` (stdin) or `--file <path>` — passing the text as a positional argument is a usage error (exit 1, nothing written) — and running it as `… >/dev/null 2>&1 && echo ok` without reading the `ok` line turns a failed write into a reported success, which then travels into a plan header, a handoff and the next review round. Run the mutation bare, read its exit code and stdout, and read the artifact back before telling anyone a finding is closed: `grep -F '<a phrase from the payload>' tickets/T-NNNN-*.md`, or `ticket show <N> --section comments` (the canonical token is `comments`, not the localized heading). `ticket edit` cannot rewrite `Details` — a stale line there is superseded with a `ticket comment`, never by hand-editing the file; that comment names the stale item explicitly («пункт N Details неактуален: …»), so the ticket does not keep the old claim and the correction standing side by side.
16. 🔴 **Check whether `tickets/` is git-tracked before touching git with ticket paths (`git ls-files tickets/ | head -n 1`).** When `tickets/` is gitignored or untracked, NEVER pass `tickets/` or `tickets/T-NNNN-*.md` paths to `git add` or `git commit`: an unmatched pathspec aborts the entire commit, including all product and review files you staged — commit product and `review/` paths by explicit path list only. When `tickets/` IS git-tracked and the project expects a clean tree, commit status transitions explicitly: `ticket set` renames `T-NNNN-open.md` to `T-NNNN-<status>.md`, so stage both the old (deleted) and new exact paths (`git add tickets/T-NNNN-open.md tickets/T-NNNN-done.md …`, plus `git add` for newly created files) and commit with an explicit pathspec list (`git commit -m '…' -- <exact paths>`). Never pass globs like `tickets/*.md` or `git add tickets/`: they sweep sibling tickets edited by other agents and tracked `tickets/.lock`. Verify with `git show --stat HEAD`.

## Bulk ticket triage

When the owner asks to review all open tickets and close those that need no work:

1. Read every active ticket's `Details`, `Comments` and `Journal` before classifying it — an old comment describes the state of its day. Verify the claimed blocker or resolution against the current repository and read-only host evidence; never close from the ticket text alone.
2. Classify each ticket into one outcome: `done` (work is already implemented and verified), `closed` (false positive, obsolete host or feature, duplicate, accepted limitation or waiver, out of current scope, or accepted risk), or leave it open when real actionable work remains. A remaining step that needs a host change or owner permission keeps the ticket open — record the exact blocker in the ticket.
3. Close with the factual basis: `ticket set N done "<command + result or commit>"` or `ticket set N closed "<why and where verified>"`. `closed` is not a silent deletion; the comment must say why no work is required. Never attribute a decision to the owner unless the record proves it.
4. Add a longer current-state note with `ticket comment N --file <path>` (payload in a file, never inline shell), especially for a still-open ticket whose early comments are stale.
5. After the batch run `ticket list` and confirm the remaining active set is exactly the tickets that still need work. Never batch status flips without reading each `set` result.

Closing a batch of tickets whose evidence carries backticks, `$(...)`, brackets or mulit-line commands: write one payload file per ticket into the scratch directory and drive `ticket comment N --file <path>` and `ticket set N done "<one line>"` from a small Python script (`subprocess.run(..., check=True, capture_output=True)`). The shell never sees the payload, a failure on one number stops the script instead of masking itself in a pipeline, and the script reuses the same one-line «verified by» comment for every ticket it closes (pitfall 4). Read the result back with `ticket list` afterwards: `ticket list` shows only active tickets, so an empty list and the set you expect are both easy to check, and the file names move to `T-NNNN-done.md`.

## Triage decisions on a standing mandate

When the owner hands ticket decisions to the agent («решай сам, но советуйся с агентами»), the decision is the agent's and the consultation is part of the job:

1. Consult role profiles BEFORE deciding — one focused question per role, each self-contained: the ticket text, the code anchors, the constraints, the read-only boundary, and what to return. Ask each role only what its role can answer — design and seams to the architect, test strategy to the tester, threat model and isolation to the pentester, tooling and environment to devops — and ask for a verdict with reasons, not prose.
2. Write each reply into a file as soon as it arrives: replies come back as background notifications and a long session can compact them away, so a reply that lives only in the transcript is one you pay for twice.
3. Decide once the replies are in (or record which reply is missing and why the decision does not depend on it). Outcomes beyond `done`/`closed`: group several tickets into one wave of a small plan, close as a duplicate (name the ticket it duplicates), close as an ops/process measure together with the corrected rule, or leave open with the chosen design recorded. A ticket parked as «требуется решение владельца» on a standing mandate is work stopped for a question the owner already answered.
4. Record the decision in the ticket itself — `ticket comment N --file <path>` with the chosen option, each rejected alternative and why it lost, and what breaks if the choice is wrong — then move status and priority (`ticket edit N --priority normal`, `ticket set N closed "…"`). A decision that lives only in chat is re-litigated by the next session, which cannot tell it from an assumption.
5. Write any standing rule the decision changes into the project's own status/handoff file, in terms of what the code actually reads, so the next brief carries it.

## Workflow quick reference

1. `ticket list` — see open tickets (remind the user at session start).
2. `ticket new "..." -t ... -p ... -d "..."` — file a problem/incident found in the project's artifacts or process, with file:line in details; ALWAYS write the details to a file and pass `-d @<file>` (or `-d -`) — inline text with backticks or `$(...)` is expanded by the shell before `ticket` reads it (pitfall 11). A slip of your own already disclosed in chat that reached no artifact gets no automatic ticket: report it in the turn and let the owner decide — such a ticket is treated as noise.
3. `ticket set N <status> "<comment>"` — move statuses; close with evidence only.
4. `ticket comment N -` — append working notes/evidence to `## Comments` (heredoc on Unix, pipe on Windows).
5. `ticket archive` — tidy up closed tickets.
6. `ticket show N` — works on archived and deleted tickets too.
7. `ticket delete N --yes` — soft-delete into `tickets/deleted/` (terminal, read-only; never a substitute for `set done`).

## Structure

```text
ticket-cli/
├── SKILL.md
└── reference.md
```

Tickets directory layout: `tickets/` (main) + `tickets/archive/` (closed) + `tickets/deleted/` (soft-deleted, terminal).

## See also

- `reference.md` — verbatim `ticket` help output (RU).

## File History & Known Issues

| Date | Issue | Fix Applied | Version |
|------|-------|-------------|---------|
| 2026-09-04 | Initial version | Created workflow skill from `ticket` CLI help | 1.0 |
| 2026-09-04 | Review round 1: bilingual file format missing, type non-canonical, no See also | Added bilingual/EN label forms, TICKET_LANG + dir discovery notes, type: guide, See also | 1.1 |
| 2026-09-07 | T-0057: global flag + 3-tier discovery, init simplified | — | 1.2 |
| 2026-09-09 | Stale vs v1.2.3: `list --json` (T-0081) and `-P` on new/list missing; pitfall 1 described fixed bug T-0041 | Added `-P`/`--json` to new+list, rewrote pitfall 1 (verified empirically in /tmp sandbox) | 1.3 |
| 2026-10-27 | T-0094: `TICKET_LOCK_TIMEOUT` not documented; T-0095: migration sed snippet removed | Added the lock-timeout pitfall; rewrote pitfall 6 and See also to match the parser behaviour | 1.4 |
| 2026-10-29 | T-0109: the Details format rule and the `-d @file` / `-d -` input were undocumented | Documented the numbered-list Details format and the file/stdin details input (literal, `@file`, `@@name`, bare `@`, `-`, byte-exact content, no size limit, no ticket on failure) | 1.5 |
| 2026-11-06 | Debug log is not documented in the skill | Added `--verbose`/`TICKET_LOG` to Global flags and a cross-reference to `docs/configuration.md`; version bumped to 1.6 | 1.6 |
| 2026-11-06 | T-0110 Wave 7: pitfall 8 claimed that a misplaced `--verbose` always fails | Added the exception: after `help`/`version` the token is ignored; version bumped to 1.7 | 1.7 |
| 2026-11-10 | T-0158: exit code 2 (ambiguous ticket number) was undocumented | Added the "Exit codes" section | 1.9 |
| 2026-11-11 | T-0159: `ticket recover` was undocumented | Added the `recover` section (exact crash signature, keep/discard confirmation, non-TTY, archive pairs, idempotence, keep-old refusal, rollback via `set`, sandbox warning) and the recover exit-code notes | 1.10 |
| 2026-11-11 | T-0162: a lone stale file whose name equals the wanted `keepBase` yields a conservative no-op (exit 0) without proof that it is the previously saved file | Documented the ambiguity — exit 0 covers a conservative no-op (repeat after a successful recovery, or a single file already named `<new-file>`) and never proves that a recovery happened | 1.11 |
| 2026-11-11 | T-0125: `ticket normalize` was undocumented; the new section had overwritten `ticket archive`, and the sandbox command put `-C` after the command | Restored the `archive` section, added `normalize` after it, fixed the sandbox command to `ticket -C /tmp/corpus normalize --dry-run`, and stated that the file name is authoritative for a disagreeing body status line | 1.12 |
| 2026-11-11 | T-0173: `ticket update-check` was undocumented | Added the `update-check` section and exit code `3` | 1.13 |
| 2026-11-16 | T-0188: the `list` filters `--type`/`--priority` were undocumented | Documented the new `list` syntax and the filter semantics (exact case-sensitive values, AND with the status/`-P` filters, next-token value rule, invalid value = exit 1, empty result = `No tickets`/`[]` with exit 0, archive source) | 1.14 |
| 2026-11-16 | T-0187 (GitHub #20): `ticket edit` was a non-goal and undocumented | Added the `edit` section (long-only split-form flags, per-field journal order title→type→priority→project, whole-operation no-op on explicitly unchanged values, silent success, archive edited in place, `--project` is metadata-only) and the edit exit-code notes | 1.15 |
| 2026-11-16 | Merge of PR #23 (list filters, T-0188) and PR #24 (`ticket edit`, T-0187) | Rebase resolution: both features kept — `list --type`/`--priority` and the `edit` section coexist; version bumped past both parents | 1.16 |
| 2026-11-16 | T-0189 W3 (GitHub #22): `ticket delete`, the `list deleted` mode and the `deleted/` integration were undocumented | Added the `delete` section (soft-delete into `tickets/deleted/`, `--yes`/`--force` guards, exit 0/1/2, repeat = exit 1), the `deleted` list mode and the hiding rule (`all` stays main-only), the `deleted/` notes for `show`/`set`/`edit`/`archive`/`recover`/`normalize`, the `deleted` lifecycle row, pitfalls 9-10 and the tickets-dir layout; version bumped to 1.17 | 1.17 |
| 2026-11-21 | T-0215 (GitHub #35): the `set` comment source rules (single-argument `-`/`@file`/`@@name`, multi-argument literal join, CR/LF refusal) were undocumented | Documented the comment-source contract in the `set` section and the workflow reference: one argument = a source, two or more = literal space-join, byte-exact copy, CR/LF refusal without mutation, and the trade-off (a lone `-`/`@...` is never literal); version bumped to 1.18 | 1.18 |
| 2026-11-24 | Skill drifted from the CLI at v2.0.2: `init` was described as creating only `tickets/`+`archive/` and as never honouring `-C`/`$TICKETS_DIR`; the `set` comment rule claimed that ANY CR/LF is refused | Re-synced against the binary built from HEAD: `init` creates `tickets/`, `tickets/archive/` AND `tickets/deleted/`, resolves `-C` → `$TICKETS_DIR` → `<cwd>/tickets` (no upward scan), and creates nothing when a subdir conflicts; a single trailing LF/CRLF in a `set` comment source is stripped and accepted, while `x\n\n`, a lone CR and multi-line payloads stay refused (T-0223, T-0225); version bumped to 1.19 | 1.19 |
| 2026-11-24 | T-0234: the skill versioned only itself and did not record which CLI build it was checked against; the installed copy lagged behind (v1.14 vs v1.18); the `init` section omitted `tickets/deleted/` and the subdirectory conflict probe | Added `verified_with_cli: "2.0.0-8-g07701fe"` plus the Documentation verification rule (exact checked version, refreshed on every pass, not a compatibility claim); corrected the `init` section to the current CLI (creates `deleted/` too, conflicts are probed before any creation) and pitfall 7 (unit-less `0` is accepted; `<= 0` = a single attempt without waiting, per `docs/configuration.md`); re-verified against `ticket help` of v2.0.0-8-g07701fe and synced the installed copy; version bumped to 1.19 | 1.19 |
| 2026-11-24 | T-0235: the skill claimed `-C` does not work with `init` and described `init` as always creating `<cwd>/tickets` | Verified against v2.0.0-8-g07701fe: `init` honours `-C`/`$TICKETS_DIR` and creates that directory itself (plus `archive/` and `deleted/`, no `tickets` suffix appended; an explicit target is absolute but not existence-checked or symlink-resolved); removed the "except `init`" claim from Global flags, added the existence requirement for ordinary commands and the `-C`-must-precede-`init` rule; post-review: pitfall 7 now states only the installed binary's lock-wait semantics (at T-0235 the source-only extension was omitted from pitfall 7; the 1.21 reconcile re-added it with explicit source-only scope), the Documentation verification section scopes `verified_with_cli` to `SKILL.md` plus the installed `reference.md` and explains why the repository snapshot may differ, and the installed snapshot was re-captured from `ticket help` | 1.20 |
| 2026-11-24 | T-0236: the general (`~/.config/tickets`) vs project (`./tickets`) split was undocumented, including the global `TICKETS_DIR` override and the `-P` vs `-C` confusion | Added "Store scopes: project vs general" (no auto-discovery, no merged list, one store per invocation, explicit `-C` or per-command `TICKETS_DIR`, `-P` is metadata only, `-P general` recommended because the implicit name is `.config`, no tilde expansion) and noted that `-P` is used by `new`, `list` and `normalize` | 1.20 |
| 2026-11-24 | The local 1.20 series (T-0234/35/36: store scopes, `verified_with_cli`, `init`/`-C` and lock semantics, installed reference) and the remote 1.19 series (T-0223/25/26: `init` corrections, one trailing LF/CRLF allowed in a `set` comment source, lock line reworded as a holder-stall budget) were written on parallel branches | Reconciled by a fast-forward merge of `origin/main` (`868d2cf`) with the local file stashed: every local addition and every remote correction is kept — `init` honours `-C`/`$TICKETS_DIR` but never scans upward, exactly one trailing LF/CRLF is stripped while every other CR/LF stays refused, and the source help snapshot carries the holder-stall wording; re-verified against the `PATH` binary (`2.0.0-8-g07701fe`): `init -C` creates the target itself (no `tickets` suffix, `archive/`+`deleted/`, nothing created on a subdir conflict), trailing-LF/CRLF comments accepted while `x\n\n` and a lone CR are refused, multi-argument join strips nothing, `TICKET_LOCK_TIMEOUT=0` is a single attempt and unit-less/`bogus` values fall back to 5s — the holder-progress extension is source-only (T-0226, newer than the installed build); repo `reference.md` re-diffed against `internal/cli/templates/usage.ru.txt` and the installed copy against `ticket help` — both bodies match; installed `SKILL.md` synced byte-identical | 1.21 |
| 2026-11-24 | The candidate build for the next release is `2.0.3`, and pitfall 7 still posed the holder-stall lock budget as source-only versus `2.0.0-8-g07701fe`, although that behaviour shipped in v2.0.1 | Re-verified against the `2.0.3` candidate built from `d30fe97` (normal clone, `-ldflags -X ticket/internal/cli.version=2.0.3`, `ticket version` = 2.0.3): holder-stall semantics confirmed from `internal/lock/lock_progress.go`/`lock.go` (heartbeat ~250 ms, patience cap 12×, deadline error `... without holder progress`) and from `internal/lock` tests `TestAcquireLockedExtendsOnHolderProgress`/`...TimesOutWithoutProgress`/`...ProgressPatienceCap` (all pass); `ticket help` states the same rule. Sandbox probes: a single trailing LF or CRLF in a `set` comment source is accepted and stripped, while `x\n\n`, a lone CR and an embedded LF are refused (exit 1, bytes unchanged); two arguments stay a literal space-join; repo `reference.md` body still equals `internal/cli/templates/usage.ru.txt` exactly. Pitfall 7 rewritten without the source-only/binary split, `verified_with_cli` set to `2.0.3`; version bumped to 1.22 | 1.22 |
| 2026-11-25 | The installed copy was reverted to the `2.0.3` PATH-binary snapshot (the newer `show` section/JSON modes of T-0241 are newer than the release) without a File History entry, while the repo copy `skills/ticket-cli/` documents those new modes | Appended this row to record the revert: the installed `SKILL.md` and `reference.md` describe only `2.0.3` behaviour, `verified_with_cli` stays `2.0.3`, and the new `show` modes are documented in the repo copy only | 1.23 |
| 2026-11-25 | T-0240: the text-write commands `ticket comment` and `ticket section set` were undocumented | Added `comment`/`section set` subsections (payload source contract, strict `--json`/`--schema`, protected sections, heading guard, exit codes 0/1/2), the store-command list, an exit-code paragraph, Journal/pitfall 5/quick-reference updates; verified against the build `2.0.3-7-g240d10b` (branch `feat/t-0240-0241-cli-sections-json`, `ticket help` body byte-identical to the RU/EN templates) | 1.24 |
| 2026-11-25 | T-0240 review pass 1: the `comment` bullet wrongly refused whitespace-only payloads and the `--file` note still said trailing-LF-only | Corrected to "An empty payload is refused" (a whitespace-only payload is written verbatim) and "trailing CR/LF trimmed"; re-verified against the binary built from `feat/t-0240-0241-cli-sections-json` (`2.0.3-8-g3615465`) | 1.25 |
| 2026-11-25 | T-0240 review pass 2: the frontmatter still cited `2.0.3-8-g3615465` although the text carries the `1391e13` edits, and the installed-copy policy named only the PATH binary | Re-verified SKILL.md and the installed reference.md against the binary built from branch `feat/t-0240-0241-cli-sections-json` at `3f7883f` (`2.0.3-10-g3f7883f`): `ticket help` body byte-identical to the RU template, unknown-fields refusal didactic (fields + format + example); the policy now names the PATH release or a recorded branch build as the snapshot source; `verified_with_cli` refreshed | 1.26 |
| 2026-11-27 | Release v2.1.0 published (tag on commit `0bd2ce7`); the skill still cited the pre-release branch build `2.0.3-10-g3f7883f` | Re-verified every documented behaviour against the published binary `ticket version 2.1.0` (`~/bin/ticket`) in a `/tmp` sandbox: `comment`/`section set`/`show --section`/`show --json` syntax and exit codes, the payload rules (empty comment refused, empty section cleared, heading guard, strict `--json`, `--schema`), the deleted-ticket refusals (`set`/`edit`/`comment`/`section` exit 1, `list deleted` the only showing mode) and the `TICKET_LOCK_TIMEOUT` fallbacks — all match the text, no wording changes; the actual `ticket help` body is byte-identical to the RU/EN templates at `0bd2ce7`; `verified_with_cli` set to `2.1.0` | 1.27 |
| 2026-11-30 | T-0249: the project registry, the built-in general store, the four-tier resolution and the new commands (`projects`, `stores`, `list --all-projects`/`--stores`, `show --project`) were undocumented; "Store scopes" still described the `~/.config/tickets` convention with the `-P general` workaround | Rewrote "Store scopes" for the built-in general store (`os.UserConfigDir()/ticket/tickets/`, automatic `general` attribution, no fallback/no auto-init) and the registry tier; documented `projects`/`stores`, the multi-store list mode (STORE column, no dedup, no multi `--json`) and `show --project` (split-only store selector vs the `-P` metadata flag); added the exit-code paragraph for the new commands; verified against the build `2.1.0-4-g16c1915` (`ticket help` body byte-identical to the repo `reference.md` fence, `diff` exit 0) | 1.28 |
| 2026-11-30 | T-0249 final build re-verification | verified_with_cli → 2.1.0-5-gfa4a1be (help↔reference diff 0) | 1.28 |
| 2026-12-01 | T-0255: the registry was documented as read-only (the CLI was described as not touching it), and `projects add\|edit\|remove` were undocumented | Rewrote the registry paragraph (the CLI writes it, absent file = empty registry, schema 1 accepted / 2 written) and added the `projects add/edit/remove` section: required `--reason` for `edit`/`remove`, per-subcommand flags, separated `--flag <value>` form, name/path validation, `0600`+lock+temp-rename write, v2 downgrade hazard, exit codes; `reference.md` fence re-synced to `usage.ru.txt` (help↔reference diff 0) | 1.29 |
| 2026-12-01 | T-0256: the documented provenance build `2.1.0-11-g91c73f0` predates the `stores migrate` block recorded in `reference.md`, so the file claimed a verification it no longer had | `verified_with_cli` → `2.1.0-17-g557a083`: the fence in `reference.md` is byte-identical (version line excluded, `diff` exit 0) to `ticket help` of the binary built from the clean tree at `557a083`; `modified` refreshed | 1.30 |
| 2026-12-01 | T-0256 post-merge publication: the installed `~/bin/ticket` was the stale `2.1.0-11-g91c73f0` build, so the `stores migrate` block and the legacy-store hint were not live on the host | Rebuilt from the clean tree at `main` = `6849af2` (`ticket version 2.1.0-20-g6849af2`), installed atomically to `~/bin/ticket` (temp file + `mv`); `ticket help` of that binary is byte-identical to the `reference.md` fence (version line replaced by the `ticket version <ver>` placeholder, `diff` exit 0) and contains the `ticket stores migrate [--yes]` block; the installed copy `~/.agents/skills/ticket-cli/` is byte-identical to the repo copy (`cmp` 0 for both `SKILL.md` and `reference.md`); `verified_with_cli` → `2.1.0-20-g6849af2` | 1.31 |
| 2026-12-01 | T-0258/T-0259/T-0260: the checked-build line lived in the frontmatter (`verified_with_cli`), so every publication needed a post-merge metadata commit, and the local gate block named neither staticcheck nor a clean-tree/explicit-SHA build rule | The binary version left the metadata: `verified_with_cli` REMOVED, `verified_on` added; the verified build is now recorded in words in this table — the last pass checked the documented behaviour against `ticket version 2.1.0-20-g6849af2` of the installed binary. The `reference.md` fence carries the `ticket version <ver>` placeholder and the single mandatory check is fence == `ticket help` with the version line replaced by that placeholder; the installed copy is a byte-for-byte copy of the repo copy, so the whole publication fits inside the PR and no post-merge commit is needed; the local gates in `AGENTS.md`/`docs/development.md` (+ RU mirror)/`DEPLOY.md` gained `staticcheck` (pinned, no exclusions, as CI job Lint), and the clean-tree/explicit-SHA build gate was mirrored into `docs/development.md` (+ RU) and the install snippets of `docs/installation.md` (+ RU) | 1.32 |
| 2026-12-01 | T-0261: release v2.2.0 verification pass | Verified against the release build v2.2.0 (commit 1dfa7e9): the `reference.md` fence equals `ticket help` of `~/bin/ticket` with the version line replaced by the `ticket version <ver>` placeholder (diff 0); installed copy refreshed byte-for-byte | 1.33 |
| 2026-12-02 | T-0263 (GitHub #57): the `Tool` provenance slot — the `ticket` version that wrote a file last — was undocumented | Added the slot to the file-format badge list: optional, written by `new`, updated by the commands that rewrite the file (`set`/`edit`/`comment`/`section set`/`archive`/`delete`), never by `list`/`show`/`show --json`/`recover`; a file without it stays valid and canonical, `normalize` adds it only in the files it rewrites anyway, and an old binary keeps the line but moves it below the meta block. The 2026-12-02 edit changed the documentation only — `ticket help` and the `reference.md` fence are unchanged (usage templates untouched). The mandatory fence check was run against the build of this branch: the fence body equals `ticket help` with the version line replaced by the `ticket version <ver>` placeholder (`diff` exit 0, 26285 bytes). The slot behaviour was checked against that build (code + sandbox smoke); the release build v2.2.0 (`1dfa7e9`) does NOT contain the slot yet, so this row claims NO verification against v2.2.0; the frontmatter `verified_on` was refreshed to 2026-12-02 | 1.34 |
| 2026-12-08 | Inline `-d "..."` payloads built by string interpolation were expanded by the shell: backticked fragments ran as commands, vanished from the stored Details, and one `new` in a batch failed after earlier tickets existed | Added pitfalls 11-12 and rewrote quick-reference step 2 — payload text goes through `-d @<file>` / `-d -` / `--file <path>` (byte-exact, no expansion), mangled bodies are repaired with `ticket section set <N> details --file`, and a batch is read back from the store before quoting numbers; the input channels (`-d` literal/`@file`/`@@name`/`-`, `comment`/`section set` `--file`) were re-read in `ticket new --help` and `ticket --help` of the installed binary `ticket version 2.2.0-4-g4d3ba91`, so `verified_on` moves to 2026-12-08 | 1.35 |
| 2026-12-09 | A batch of ticket mutations chained with `2>&1 \| tail -1 && …` continued past a refused `section set`, and a custom `##` section inside a ticket could not be addressed by name | Added pitfalls 13-14: never chain ticket mutations through a pipe (check the real exit code, re-read after a batch); custom `##` headings after Details live inside the `details` body, `--section` accepts canonical tokens only, and rewriting such a body means flattening those headings because of the heading guard; behaviour observed on the installed binary `ticket version 2.2.0-4-g4d3ba91` | 1.36 |
| 2026-12-09 | `-d @-` was passed to `new` expecting stdin and failed with a read error for the file named `-` | Documented in the `new` section that stdin is the bare `-d -`, while `@-` means the file literally named `-` and creates no ticket; observed on the installed binary `ticket version 2.2.0-4-g4d3ba91` | 1.37 |
| 2026-12-09 | A `comment` payload passed as a positional argument failed while its output was suppressed, and the failure was reported as a closed finding | Added pitfall 15: the payload source is `-`/`--file` only, never suppress a mutation's output, verify by reading the artifact back (`grep -F` on the ticket file or `show --section comments`), and `edit` cannot rewrite Details — supersede with a comment; observed on the installed binary `ticket version 2.2.0-4-g4d3ba91` | 1.38 |
| 2026-12-17 | Flattening `section set` payload headings to lone `**Label**` lines tripped markdownlint MD036 in `fleet-lint`, while `ticket new -d @file` accepted `#` headings | Pitfall 14 names the plain `Label:` form (never lone emphasis) and states the heading guard applies to `section set`/`comment` only; observed on the installed binary `ticket version 2.2.0-4-g4d3ba91` | 1.39 |
| 2026-12-18 | Bulk review of the active ticket list had no workflow: stale comments, accepted limitations and host-bound work need different outcomes | Added "Bulk ticket triage" (read Details/Comments/Journal, verify against current repo/host evidence, done vs closed vs leave open, factual close comment, `comment --file` for stale tickets, re-read `ticket list`) | 1.40 |
| 2026-12-21 | A `comment` payload quoting bash lines that start with `#` was refused by the heading guard, although the same excerpt was valid markdown-intended code | The `comment` bullet now names the workaround: quote such an excerpt as a four-space indented block or prefix each line, since indentation keeps it out of the heading guard while a fenced block does not; checked against the installed binary `ticket version 2.2.0-4-g4d3ba91` | 1.41 |
| 2026-12-23 | The skill promised a silent success (exit 0, empty stdout/stderr) for `edit`, `comment` and `section set`, but T-0012 wave 2b makes a successful mutation print a lock-swap warning to stderr on Unix | Context gained the lock-swap rule (one localized stderr line, exit 0, stdout unchanged, Unix only, never on read-only commands) and all six silence claims now point to it; checked against a build of `cbd0bda` (`ticket version 2.2.0-21-gcbd0bda`) and against `reference.md` (fence diff 0) | 1.42 |
| 2026-12-23 | The v1.40/1.41 text that only existed in the installed copy carried a markdownlint MD038 violation (a code span that ends with a space inside the backticks), which the repository lint gate rejects | Reworded to «`N.` plus a space»; full-repo markdownlint now reports 0 issues | 1.42 |
| 2026-12-23 | Drift after T-0019/T-0021: the `edit` validation sentence described only control characters in the title and CRLF in any value, omitting journal-unsafe characters in project and the distinct empty/dash messages | Corrected the `edit` validation sentence (invalid type/priority, whitespace-only title/project, leading dash in title and journal-unsafe characters — C0 except TAB, DEL, C1, invalid UTF-8 — in title and project are exit 1 without write; whitespace and leading dash have their own messages; `edit --title`/`edit --project` share the journal-unsafe rule); help texts and `reference.md` unchanged; version bumped to 1.43 | 1.43 |
| 2026-12-23 | T-0001: `ticket search` (B1/B2) was undocumented | Added the `search` section (syntax, AND matching over 7 sections, filters, plain/JSON formats, limit/truncation, exit codes); resynced `reference.md` with the RU template (the `ticket search` block) and bumped it to 1.26; verified the `reference.md` fence against `ticket help` of this branch build (`diff` exit 0, version line replaced by the placeholder); version bumped to 1.44 | 1.44 |
| 2026-12-23 | T-0026: `normalize --dry-run` prose claimed it performs no writes at all, ignoring the `.tmp` sweep on store open | Clarified that `--dry-run` rewrites no ticket files (no lock, no write probe), while opening the store still sweeps orphaned `.tmp` files of finished writers; `reference.md` fence re-synced with `internal/cli/templates/usage.ru.txt` (bumped to 1.27); version bumped to 1.45 | 1.45 |
| 2026-12-24 | T-0018: `normalize` exited 0 even when the incomplete-meta guard skipped a ticket | Documented exit 1 after the whole batch (also with `--dry-run`) when a ticket is skipped for incomplete metadata, while bash-era skips and parse warnings alone stay exit 0; `reference.md` fence re-synced with `usage.ru.txt` (bumped to 1.28); verified against local build `./cmd/ticket` | 1.46 |
| 2026-12-24 | T-0020: the skill described plain `show` as printing the file byte for byte, which is no longer true — text output now escapes control characters | Documented the escaping (C0 except LF/TAB and DEL as `\xNN`, C1 and bidi/zero-width format runes as `\uNNNN`, invalid UTF-8 byte by byte) for plain, `--section`, `list`, `search`, help and stderr, and stated that `--json` output is unchanged; `reference.md` fence re-synced with `usage.ru.txt` (bumped to 1.29); verified against local build `./cmd/ticket` | 1.47 |
| 2026-12-28 | T-0044 (MVP-01, 05h): the `search` section still described the old direct-scan substring search over `meta`, and `ticket index` was undocumented | Rewrote the `search` section (index-backed start of a Unicode word, AND over seven sections including `other`, JSON `where` instead of `location`, automatic index reconcile/write and fallback to a direct scan, warnings without an exit-code change), added the `ticket index` section (rebuild/status/dump/watch, read-only store and fail-closed permissions, no-write `status`/`dump`, watch 60 s rescan/overflow/stderr/Ctrl+C, unreadable sources and the 10 000-ticket scale warning) with links to `docs/usage.md` and `reference.md`; added `index`/`watch` to `tags` and the `Keywords:` line; verified the build `ticket version 2.4.0-27-g5267c8f` from the clean tree at `5267c8ff5376396248b66e994836502d25bf676b` — the `reference.md` fence equals `TICKET_LANG=ru ticket help` with the version line replaced by `ticket version <ver>` (`diff` exit 0), and the EN help equals `usage.en.txt`; installed binary rebuilt from the same SHA and installed copies synced byte-for-byte | 1.48 |
| 2026-12-31 | T-0048 (MVP-02 part 1, w05b/w05c): the `ticket db` part 1 commands, mode D and the DSN rules were undocumented | Added the "Database mode (part 1)" section (four `db` subcommands, what switches mode D on, no ticket files in mode D, DSN priority and default, password never in `--db`, owner-role DSN for `migrate`/`init`, the `--env` label flag, `--as` as the label audit field, exit codes 0/1) with links to `reference.md` and `docs/usage.md`; review r1 corrected three statements — in part 1 only `db init` uses `--as`, as the audit field `set_by` of the label (key `as` in `--config` and `TICKETS_AS` do not affect it; the data-command principal comes with part 2+); the owner DSN is the role `ticket_owner` or a member of it, taken from `--db`, key `db` in `--config` or `TICKETS_DB_URL`, while the default `ticket_app` is not an owner; the "there is NO database" claim now scopes to ticket data; `reference.md` fence re-synced with `internal/cli/templates/usage.ru.txt` (bumped to 1.32); verified against a local build of the third commit of this branch (clean tree, `VER` from its explicit SHA; the build version is recorded in T-0048): `TICKET_LANG=ru ticket help` equals the `reference.md` fence with the version line replaced by the `ticket version <ver>` placeholder (`diff` exit 0) and the EN help equals `usage.en.txt`; the installed copy and `~/bin/ticket` are NOT touched by this PR — they are synced after the merge | 1.50 |
| 2026-12-31 | A superseding comment left the stale Details item and the correction standing side by side, so the ticket carried two contradictory statements | Pitfall 15 now says the superseding comment names the stale Details item explicitly | 1.50 |
| 2027-01-01 | The repository copy had lost the closing sentence of pitfall 11 — the `ticket set N done "<evidence>"` safety-filter warning that survived only in the installed copy — so the post-merge sync `cp skills/ticket-cli/SKILL.md ~/.agents/skills/ticket-cli/` would have deleted it | Restored the sentence verbatim in pitfall 11 of the repository copy; the fact is confirmed by `internal/cli/cmd_set.go` (a CR/LF in a `set` comment is refused before the store is touched, and exactly one trailing LF/CRLF is stripped), so the repository copy is byte-identical to the installed one again | 1.51 |
| 2027-01-01 | T-0051 w09a: the skill still listed a `db` migration subcommand that no longer exists, described `db init` as refusing PROD only without an explicit `--env`, and knew nothing about `--reset` or the `ticket-migrate` binary | Rewrote the "Database mode (part 1)" section: `db ping\|status\|init` only; `db init` fails closed on a base labelled PROD by any source (the `ticket.env_meta` row or the `ticket.env_label` parameter) and on a label read error, refuses an existing schema `ticket` without `--reset` (`--reset` drops only that schema with `DROP SCHEMA ticket CASCADE` and initialises from scratch), and allows `--env PROD` on a non-PROD base; migrations on an existing base go through the separate `ticket-migrate` binary (`--db`, `--config`, `--prod`, `--dry-run`, GPG signatures of the built-in migrations verified first); `reference.md` fence re-synced with `internal/cli/templates/usage.ru.txt`, `docs/usage.md` and `docs/ru/usage.md` with their templates | 1.51 |
