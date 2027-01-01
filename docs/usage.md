# Usage

Day-to-day commands of the `ticket` CLI and the on-disk format of the ticket files it produces.

## Commands

Quick start:

```bash
# create a ticket (status open), prints the file path
ticket new "Export breaks" -t BUG -p high -d "Fails on large files" -w ivan

# long details: from a file (@path) or from stdin (-); the content is copied byte for byte
ticket new "Export breaks" -d @details.md
ticket new "Export breaks" -d -

# -P overrides the project (default = basename of tickets/ parent);
# a warning is printed to stderr when a project name is seen for the first time
ticket new "Cross-project entry" -P otherproj

# list tickets: default is active (= open + wip)
ticket list
ticket list all        # including done/closed (main directory only — deleted ones are hidden)
ticket list archive    # archive only
ticket list deleted    # soft-deleted tickets only
ticket list all -P otherproj   # filter by project (exact match, case-sensitive)
ticket list --type BUG          # filter by type (exact match, case-sensitive)
ticket list --priority high     # filter by priority (exact match, case-sensitive)

# full-text search in the main directory, archive and deleted/ (case-insensitive word prefix, every term must match)
ticket search export
ticket search export --type BUG --status open --where main
ticket search export --limit 0 --json   # no limit, JSON array

# derived index cache: rebuild, diagnostics and file watching
ticket index rebuild
ticket index status
ticket index watch

# show a ticket (searches the archive and deleted/ too)
ticket show 7

# change status: open → wip → done / closed
ticket set 7 wip "took the ticket"
ticket set 7 done "fixed, tests green"

# edit metadata in place: only --title/--type/--priority/--project (long flags, split form);
# each changed field gets its own journal line; success is silent (exit 0)
ticket edit 7 --title "Export fails on huge files" --priority normal

# move closed tickets (done/closed) into tickets/archive/
ticket archive         # all closed
ticket archive 7       # one specific

# soft-delete a ticket into tickets/deleted/ (terminal, read-only); without --yes it asks yes/no
ticket delete 7 --yes

# resolve the pair left by an interrupted status change
# (the number reports exit 2: T-0007-open.md + T-0007-done.md)
ticket recover 7 T-0007-done.md

# rewrite legacy ticket files into the canonical markdown layout (one shot,
# no journal entry, name and status unchanged)
ticket normalize --dry-run      # print the paths that would be rewritten
ticket normalize                # rewrite them in place

# binary version (dev if built without -ldflags)
ticket version
```

Parse warnings from `list` and `normalize` are printed to stderr; both commands return exit code 0 and report the tickets they worked on successfully.

Command shapes at a glance:

- `ticket new "<brief>" [-t BUG|OPS|TD|ENH] [-p low|normal|high] [-d "<details>"] [-w who] [-P <project>]`
- `ticket list [active|open|wip|done|closed|archive|deleted|all] [-P <project>] [--type BUG|OPS|TD|ENH] [--priority low|normal|high] [--json] [--all-projects | --stores <name,name>]`
- `ticket show <number|filename> [--section <name>] [--json] [--project <name>]`
- `ticket set <number> <status> ["comment"]`
- `ticket edit <number> [--title <title>] [--type BUG|OPS|TD|ENH] [--priority low|normal|high] [--project <project>]`
- `ticket archive [<number>]`
- `ticket recover <number> <new-file> [--yes]`
- `ticket delete <number|filename> [--yes] [--force]`
- `ticket normalize [-P <project>] [--dry-run]`
- `ticket projects`
- `ticket stores`
- `ticket version`

Environment variables (`TICKETS_DIR`, `TICKET_WHO`, `TICKET_LANG`, `TICKET_LOCK_TIMEOUT`, `TICKET_LOG`) and the global `-C` / `--tickets-dir` flag: [configuration.md](configuration.md).

### Title input

- A whitespace-only title, a leading `-` or a control character — C0 (0x00–0x1F except TAB), DEL (0x7F), C1 (0x80–0x9F) or invalid UTF-8 — is refused (exit 1) with no ticket file created, each with its own localized message: "ticket: title must not be empty", "ticket: title must not start with '-'" or "ticket: title contains control characters (0x00–0x1F except TAB, DEL 0x7F, or C1 0x80–0x9F) or invalid UTF-8" respectively. TAB and multi-byte UTF-8 (emoji, Cyrillic) are allowed. `edit --title` applies the same rule with the same messages.
- The `-P` project name (and the project line in the ticket header) must not contain C0 control characters other than TAB, DEL, C1 or invalid UTF-8: otherwise `new` refuses (exit 1) with no ticket file created, using the same message as `edit --project` ("ticket: edit value must not contain a line break or control characters").

### Details input (`-d`)

- Plain text — used literally.
- `@<file>` — the content of that file; the content is copied byte for byte (no trimming, no newline conversion, no size limit — more than 64 KiB is accepted).
- `@@name` — the file named `@name`: exactly one `@` marker is stripped, `@@` is not an escape.
- `@` alone — an error: the path after `@` is required.
- `-` — the content of stdin.
- An empty file or empty stdin — an empty `Details` value; the command succeeds and the created ticket shows the Details format block (the same as with `-d ""`).
- A missing file or a failed stdin read — an error: the message is localized (the file error names the path) and no ticket is created.
- Spacing in the created file — with a non-empty `Details`, `ticket new` also inserts the missing blank lines around supported ATX headings (1–6 `#`, up to three leading spaces) and supported list blocks: a `-`, `+`, `*`, `1.` or `1)` marker in column 0 followed by a space or a tab. Only those shapes are handled — other indentation and list shapes (nested items, indented markers, thematic breaks, non-column-0 blocks) are deliberately left alone and carry no promise. For the supported shapes that part passes MD022/MD032; this is not a claim about other markdownlint rules. The byte-for-byte promise above is about input resolution: no non-whitespace byte of the resolved payload is changed (no trimming, no reflow, no text edit). This is a `new`-only pass: `ticket normalize` and `ticket normalize --dry-run` never reformat body prose, existing hand-written files are not migrated and there is no `--prose` flag.

### Comment input (`set`)

`ticket set <number> <status> ["comment"]` takes the comment from the arguments after the status:

- ONE comment argument — it is a source, not a literal: `-` is stdin, `@<file>` is the content of that file, `@@name` is the file named `@name` (exactly one `@` is stripped, `@@` is not an escape). Any other single argument is used literally.
- `@` alone as the ONE comment argument — an error (exit 1): the path after `@` is required. The diagnostics reuse the `-d` wording (they say "file details"), the same messages as for `new -d`.
- The content is copied byte for byte, and exactly one trailing LF or CRLF is stripped — so a file written by `echo` (one final newline) is accepted. Any other CR or LF — a second trailing LF (`x\n\n`), a lone trailing CR (`x\r`), an embedded or multi-line break — is refused (exit 1): the ticket name, its bytes and the journal stay unchanged.
- A control character in the journal comment or in `TICKET_WHO` — C0 (0x00–0x1F except TAB), DEL (0x7F), a C1 control (0x80–0x9F) or a malformed UTF-8 byte — is refused (exit 1) with the same guarantee: the journal line is stored verbatim, so an ESC/OSC sequence would stay in the ticket file (`show` escapes it on output). TAB and multi-byte UTF-8 (emoji, Cyrillic) stay allowed.
- An empty file or empty stdin — an empty comment: a status change still works, but a same-status `set` fails as it does without a comment (exit 1).
- ZERO comment arguments — the comment is empty (a same-status `set` without a comment is an error, as before).
- TWO or more comment arguments — they are joined with a single space and used literally: no file is read and stdin is not touched, so a flag-like word (`-x`) stays literal.
- Trade-off: a lone `-` or `@...` argument is never a literal comment, and two arguments are not a byte-exact escape (the join inserts a space). `-` on a terminal reads stdin until EOF (Ctrl-D).

### List filters (`--type`, `--priority`)

`--type` and `--priority` narrow the selection and combine with the status and `-P` filters by AND:

```bash
ticket list --type BUG                              # only BUG tickets
ticket list --priority high                         # only high priority
ticket list open --type BUG --priority high -P proj # status AND type AND priority AND project
```

- Values are exact and case-sensitive: `--type` takes `BUG`, `OPS`, `TD`, `ENH`; `--priority` takes `low`, `normal`, `high`.
- Each flag takes the NEXT token as its value, even when that token looks like a status or a flag: `--type open` is an invalid type, not a status filter.
- An invalid value is an error (exit 1): `ticket list --type BUGX` prints `ticket: type must be one of: BUG OPS TD ENH` to stderr.
- No matches is not an error: the plain output prints `No tickets (active --type BUG).` and `--json` prints `[]`, both with exit code 0.
- `archive` selects the archive as the source; the status filter does not apply there, but `--type`, `--priority` and `-P` do.
- `deleted` selects `tickets/deleted/` as the source under the same AND rules: `--type`, `--priority` and `-P` apply, the status filter does not. Every other status mode — `active`, `open`, `wip`, `done`, `closed`, `archive` and `all` — HIDES deleted tickets: `all` keeps its main-directory meaning and is not widened.

## List output

Example `ticket list all` output — the project column appears only when projects differ in the output:

```text
T-0001  tmp         open     BUG: Export fails on large files
T-0002  tmp         open     ENH: Add JSON output to list
T-0003  otherproj   open     BUG: Cross-project entry
```

With a `-P` filter the project column is dropped (single project):

```text
T-0003  open     BUG: Cross-project entry
```

`ticket list deleted` prints the deleted tickets the same way, with `deleted` in the status column. Duplicate numbers inside `tickets/deleted/` take part in the same duplicate warning (stderr, exit code 0) as everywhere else; `show` answers exit 2 for such a number.

## Search (`search`)

```text
ticket search <term…> [--type BUG|OPS|TD|ENH] [--priority low|normal|high] [-P <project>] [--status open|wip|done|closed] [--where main|archive|deleted] [--limit N] [--json]
```

`ticket search` is read-only (it never takes the store lock) and updates the `.ticket-index.gob` cache itself; when the index is missing, unavailable or corrupt it falls back to a direct scan. It looks for a case-insensitive start of a Unicode word in three places at once: the main directory (`main`), `archive/` (`archive`) and `deleted/` (`deleted`). By default all three are searched; `--where` (repeatable) restricts the search to the named places.

- **Matching:** a ticket matches when every term occurs at least once (AND) — terms may match in different sections. Matching runs over seven sections: `title`, `summary`, `details`, `user-comments`, `comments`, `journal` and `other` (sections with an unknown heading). Different terms in the same ticket combine by AND, never by OR. Unreadable sources are not searched.
- **Filters:** `--type` (`BUG`/`OPS`/`TD`/`ENH`), `--priority` (`low`/`normal`/`high`), `-P` (exact project name, case-sensitive; metadata filter, not a store selector) and `--status` (`open`, `wip`, `done` or `closed`) all combine with the terms and with each other by AND. `--where` may be repeated to name several places (other value flags keep the last value; repeating `--json` is an error).
- **Order and duplicates:** hits are ordered `main` → `archive` → `deleted`, and by ticket number inside each place. The same number in two different places (for example main and archive) produces two separate hits.

Plain output prints two lines per hit: a header `T-%04d  %-7s  %-7s  %s` (number, status, where, then `TYPE: title`) and a detail line with the matched sections in canonical order and the snippet (the first matched line, searched in section order):

```text
T-0007  open     main     BUG: Export fails on large files
    [title, details] Export fails on large files
```

With `--json` the command always prints a JSON array of 7-field objects (`number`, `status`, `where`, `type`, `title`, `sections`, `snippet`), where `sections` is an array of matched section names and `snippet` is the matched line; an empty result prints `[]`.

- **`--limit` and truncation:** `--limit N` caps how many hits are printed (default 50; `0` means no limit, and a negative or non-integer value is a usage error). When the result is truncated, stderr prints `ticket: showing N of M matches (--limit 0 shows all)` while exit code stays 0.
- **Exit codes:** no matches is NOT an error — plain mode prints `No matches.` to stdout and `--json` prints `[]`, both with exit code 0. Usage errors exit 1 with an empty stdout: no terms or a whitespace-only term (`ticket: search requires at least one term`), invalid `--type`/`--priority`/`--status`/`--where`/`--limit` values, missing flag values, unknown flags or a repeated `--json`.
- **Warnings:** parse warnings, duplicate-number warnings and index write warnings are printed to stderr just like in `list`, and never change the exit code (0). Duplicate numbers are not deduplicated.

## Index (`index`)

The index `<store>/.ticket-index.gob` is a derived gob cache of ticket metadata and inverted words, not a second database and not a source of truth: ticket files are authoritative and the index can be deleted at any time without data loss. Every command working with one store reconciles the cache by name, size and modification time and writes it when changes are pending, with explicit exceptions: `index status` and `index dump` never write the index, `normalize --dry-run` writes nothing, and multi-store commands reconcile but never write indexes; a missing, unavailable or corrupt index falls back to a direct scan. An index write failure prints a warning to stderr and never changes the command exit code, except `index rebuild`, which exits 1 and leaves the old index in place. Unreadable sources are excluded with a `not-readable` warning; the only access boundary is file system permissions, re-evaluated on every index write (a permission change or backup restore needs `ticket index rebuild`). A read-only store is detected before any write attempt: the index is not written and commands work by scan.

- `ticket index rebuild` rewrites the index from all tickets and prints `index rebuilt: N tickets`; a write failure exits 1 and keeps the old index.
- `ticket index status` writes nothing; it prints the state `ok`/`unavailable`/`corrupt`, ticket count, build time, format version, read-only flag, pending changes and unreadable sources, and always exits 0.
- `ticket index dump [--json]` writes nothing; with `--json` it prints an array of records with `number`, `status`, `where`, `type`, `title`, `sections`, `snippet`. An unavailable or corrupt index prints `[]` with a stderr warning; plain output is human-oriented.
- `ticket index watch` updates the index on file events, rescans every 60 seconds (an event queue overflow also triggers a full rescan) and prints event lines to stderr. A failed subscription exits 1, Ctrl+C exits 0, and the store lock is not held.

## Projects and stores (`projects`, `stores`, `--all-projects`, `--stores`, `show --project`)

The project registry and the built-in general store are documented in [configuration.md](configuration.md) and [installation.md](installation.md); this section covers the commands that expose them.

### `ticket projects`

Prints the registry inventory as one table with the header `PROJECT PATH EXISTS TICKETS STALE DESCRIPTION`: the built-in `general` store first, then every registry entry in JSON order; stale entries are never hidden. `EXISTS` is `yes`/`no` (a missing or non-directory path is `no`), `TICKETS` is the count of parsed tickets across main, archive and deleted (`-` when the store does not exist), `STALE` is `yes` only for registry entries whose path is missing — the built-in general store legitimately does not exist before `init` and is never stale. Exit 0 even with missing/stale entries; exit 1 on a usage, configuration or registry read error.

### `ticket stores`

Prints the selected-store diagnostics: the line `selected=<project|-> tier=<--tickets-dir|TICKETS_DIR|scan|registry|none> path=<...|->`, then the same inventory table as `projects`. An ordinary store that could not be resolved is diagnostics (`tier=none`), not an error: exit 0. Exit 1 on a usage/config error, a broken registry or an explicit `-C`/`TICKETS_DIR` path failure.

### Multi-store list: `--all-projects` and `--stores`

`--all-projects` lists the built-in general store first, then every registry project in JSON order. `--stores a,b` lists only the named stores (general and/or registry entries) in the given order; empty, repeated and unknown names are an error (exit 1) before any output. The two flags are mutually exclusive and never repeat, and they REPLACE `-C`/`$TICKETS_DIR`/the upward scan — the current store is not added. Both commands work from any current directory, including one where no store resolves. A single name (`--stores a`) is still multi-store mode.

In multi-store mode every row carries the STORE column — always, even when only one store is listed:

```text
T-0001  general     open     BUG: Export fails on large files
T-0001  alpha       wip      TD: Cross-project entry
```

STORE is the resolved store name (`general`, the registry name, or the legacy basename for an unregistered store) — NOT the ticket's own `Project` field, which can differ when the ticket was created with `-P`. Numbers are never sorted globally and never deduplicated: the same `T-0001` in two stores is two rows, not a conflict. The status/type/priority/`-P` filters apply inside each store with their usual semantics. `--json` cannot be combined with `--all-projects`/`--stores` (exit 1 — the six-field DTO is not extended silently); an unavailable store is a stderr warning and a skip, with the remaining stores printed and exit 0. Duplicate/parse warnings are prefixed with the store name (`[alpha] ...`) in multi-store mode only. An empty result prints the usual `No tickets (...)` line with the active filters.

### `show N --project <name>`

`--project <name>` selects the store — the built-in `general` or a registry entry — and then runs the ordinary `show` against it, so it works from a foreign current directory and composes with `--section`/`--json`. Only the split `--project name` form is accepted; the glued `--project=name` form is refused (exit 1), as are a repeated flag and a missing value. An unknown name, or a project whose path is stale (moved/deleted), is exit 1; a duplicate number inside the selected store keeps the ordinary exit 2. `--project` is a store selector and nothing else: `-P` stays the filter/metadata flag and never selects a store. The mutation commands (`set`, `edit`, `comment`, `section set`, `archive`, `delete`) take no store selector — use an explicit `-C` for a single-store mutation.

## Reading one ticket (`show --section`, `show --json`)

`ticket show <number|filename> [--section <name>] [--json]` has three mutually exclusive output modes. The plain form prints the ticket file on stdout with control characters escaped — C0 (except LF and TAB) and DEL as `\xNN`, C1 and bidi/zero-width format runes as `\uNNNN`, invalid UTF-8 byte by byte — and extra arguments stay a warning on stderr (exit 0). The `--json` document is not escaped: `encoding/json` keeps its own contract. A bare `--section` or `--json` token selects one of the two new modes, and those modes validate their flags strictly BEFORE the ticket is read: an unknown flag, a repeated flag, a glued `--section=<name>`, extra positional arguments or the `--section`+`--json` combination are errors on stderr with exit 1 and an empty stdout.

`--section <name>` prints only the section BODY — no `##` header line — followed by exactly one LF:

- canonical names: `summary`, `details`, `user-comments`, `comments`, `journal`;
- aliases: `brief` (= `summary`) and `user_comments` (= `user-comments`); the name is case-insensitive and surrounding whitespace is ignored, inner spaces are not normalised (`user comments` is rejected);
- a known but empty section, or a section an older ticket does not carry at all, is a success: exit 0 and an empty stdout (0 bytes);
- an unknown name is an error on stderr with exit 1, and the message lists the canonical names.

The payload is the parsed body, so it is language independent: `## Summary (Кратко)`, `## Summary` and `## Summary (<free suffix>)` select the same text. Summary is stored separately from Details, so `summary` is the Summary body (not the title). `journal` prints the journal entry lines with the separating blank lines dropped.

`--json` prints ONE JSON document on stdout — every diagnostic goes to stderr, and the document ends with exactly one LF:

| Key | Value |
|-----|-------|
| `number`, `status`, `type`, `priority`, `project`, `title`, `who` | strings (number is a JSON number) |
| `summary`, `details`, `user_comments`, `comments` | the section bodies; always present, `""` when empty |
| `created` | RFC3339; `""` when the source timestamp cannot be parsed |
| `journal` | array of `{at, from, to, who, comment, archived}`, `at` in RFC3339 (`""` for an unparsable timestamp); `[]` when there is no journal |
| `unknown` / `unknown_encoding` | the manual tail after the journal: valid UTF-8 is emitted as text with `"utf-8"`, anything else as base64 with `"base64"` (never lossy) |
| `warnings` | array of parse-warning strings (`"<file name>: <error>"`); `[]` when the file is clean |

Every key is always present (no `omitempty`), and the status always comes from the FILE NAME, never from the body's `- Status:` line. Default `encoding/json` HTML escaping applies (`<`, `>`, `&` are escaped). Unknown `## ...` sections in the head zone are not exposed in JSON: only the tail in `unknown` is preserved.

## Writing text (`comment`, `section set`)

```text
ticket comment <number> [-] [--file <path>] [--json] [--schema]
ticket section set <number> <section> [-] [--file <path>] [--json]
```

Both commands write ticket text without touching the status or the metadata bullets, and both share one payload contract: the source is exactly one of `-` (stdin) or `--file <path>` — no source or both sources is a usage error (exit 1), and the terminal is never read. The input is read and decoded BEFORE the ticket lookup, so a refused input leaves the file and the journal byte-identical. Only separate `--flag value` pairs are accepted after the positionals; a glued `--flag=value` is refused.

- stdin is the primary channel: a heredoc on Unix (`ticket comment 42 - <<'EOF' … EOF`), a pipe on Windows (`type note.txt | ticket comment 42 -` in cmd, `Get-Content note.txt -Raw | ticket comment 42 -` in PowerShell).
- `--file <path>` reads the file byte for byte; trailing CR/LF characters are trimmed, every other byte stays verbatim. An empty file is read as an empty payload.
- A payload line that is a markdown heading (1–6 `#` then whitespace or end of line) is refused (exit 1) with its line number.
- `--json` treats the payload as the strict single-field object `{"text":"<payload>"}`: unknown fields are exit 1 with the field list/format/example, invalid JSON or trailing garbage are exit 1 with position/format/example — never a plain-text fallback. `comment --schema` prints that JSON Schema to stdout (exit 0, no lookup, no write) and cannot be combined with a source (exit 1).

`ticket comment` APPENDS a block to the `Comments` section — never a replacement: exactly one blank line separates the new block from the old body, and the journal records the append (`comment: +N lines`, who, timestamp). An empty payload is refused (exit 1).

`ticket section set` REPLACES the whole body of an editable section. `<section>` is a canonical CLI token: `summary`, `details`, `user-comments`, `comments`, `journal`, plus the aliases `brief` (= `summary`) and `user_comments` (= `user-comments`); the name is case-insensitive, surrounding whitespace is trimmed, inner spaces are not normalised. Editable are `summary`, `details` and `comments`; protected are `user-comments` («Комментарии от пользователя») and `journal` («Журнал») — a protected or unknown name is refused (exit 1) with the editable list. An empty payload clears the section (an empty summary renders as the title).

Exit codes for both commands: `0` — silent success, parse warnings go to stderr; `1` — usage, I/O, a protected section, an empty comment, a heading-guard refusal, a `tickets/deleted/` ticket or a missing ticket; `2` — ambiguous number, with every conflicting path on stderr. Exception to silent success: if `.lock` was replaced while held during a successful mutating command, one warning line is printed to stderr (exit code stays `0`, stdout is unchanged); on Windows this scenario is unreachable (`LockRaced()` is always `false`) and no warning is printed.

## Full command reference

Help text (`TICKET_LANG=en`), byte-identical to the embedded template `internal/cli/templates/usage.en.txt`. The binary prepends a version line (`ticket version <ver>`, `dev` when built without `-ldflags`) that is not part of the template:

```text
ticket — project tickets (T-NNNN-<status>.md files in <project>/tickets/).

  ticket init
      create the tickets structure: tickets/, tickets/archive/ and tickets/deleted/ (idempotent); honors -C/--tickets-dir and $TICKETS_DIR (default: <current directory>/tickets)
  ticket new "<brief>" [-t BUG|OPS|TD|ENH] [-p low|normal|high] [-d "<details>"] [-w who] [-P <project>]
      create a ticket (status open), prints the file path;
      -P overrides the project (default = basename of tickets/ parent);
      warning to stderr if the project is seen for the first time
      -d takes the details: plain text — literally, @<file> — file content, @@name — file named "@name", - — stdin;
      @ without a path is an error: no ticket is created, the message is localized;
      the content is copied byte for byte, an empty file or stdin gives an empty Details value — the ticket then shows the Details format block (the same as -d ""); there is no size limit;
      Details format — a numbered list, one item per line: N. <what> — <file:line>; <fix>
  ticket list [active|open|wip|done|closed|archive|deleted|all] [-P <project>] [--type BUG|OPS|TD|ENH] [--priority low|normal|high] [--json] [--all-projects | --stores <name,name>]
      list tickets; default active (= open + wip);
      archive — closed tickets moved into the archive;
      deleted — soft-deleted tickets in tickets/deleted/; every other mode (active/open/wip/done/closed/archive/all) hides them and all still covers the main directory only;
      -P filters by project (exact match, case-sensitive);
      --type/--priority filter by type and priority (exact match, case-sensitive), combined with the status and -P filters by AND;
      an invalid --type/--priority value is an error (exit 1)
      project column shown when output tickets have differing projects;
      --json outputs a JSON array (6 fields: number, status, type, priority, title, created); empty = [];
      --all-projects — the combined listing: the built-in general store, then every registry project (JSON order);
      --stores a,b — only the named stores in the given order; empty, repeated and unknown names are an error (exit 1) before any output;
      the flags are mutually exclusive and never repeat; they REPLACE -C/$TICKETS_DIR/the upward scan, they do not add the current store;
      in multi-store mode every row carries the STORE column (the resolved store name, not the ticket's Project field); numbers are never sorted globally or deduplicated;
      --json cannot be combined with --all-projects/--stores (exit 1); an unavailable store is a stderr warning and a skip (exit 0)
  ticket search <term…> [--type BUG|OPS|TD|ENH] [--priority low|normal|high] [-P <project>] [--status open|wip|done|closed] [--where main|archive|deleted] [--limit N] [--json]
      full-text search in the main directory, archive and deleted/;
      matching is a case-insensitive start of a Unicode word over the title, summary, details, user-comments, comments, journal and other sections; every term must match (AND);
      search updates the .ticket-index.gob cache itself; when the index is missing, unavailable or corrupt it falls back to a direct scan;
      an index write failure prints a warning to stderr and never changes the exit code; unreadable sources are not searched;
      a hit prints the number, status, where, type, title, matched sections and the first matched line; hits are ordered main → archive → deleted, then by number;
      --where restricts the places (repeatable; default: all three); --type/--priority/-P/--status filter hits by AND;
      --limit N caps the output (default 50, 0 = no limit); a truncated list prints "showing N of M matches" on stderr;
      no matches is exit 0 (JSON prints []); usage errors are exit 1; parse warnings and duplicate numbers go to stderr;
      --json outputs a JSON array (7 fields: number, status, where, type, title, sections, snippet); empty = []
  ticket index rebuild|status|dump|watch
      rebuild rewrites .ticket-index.gob from all tickets, prints "index rebuilt: N tickets"; a write failure is exit 1 and the old index stays;
      status does not write: prints state ok|unavailable|corrupt, ticket count, build time, format, read-only, pending changes and unreadable sources; always exit 0;
      dump [--json] does not write; with --json prints an array with number, status, where, type, title, sections, snippet; unavailable or corrupt index prints [] and a stderr warning;
      watch updates the index on file events, rescans every 60 seconds (events queue overflow also triggers a full rescan), prints event lines to stderr;
      a failed subscription is exit 1, Ctrl+C is exit 0; the store lock is not held
  ticket show <number|filename> [--section <name>] [--json] [--project <name>]
      show a ticket (the archive and deleted/ are searched too); a duplicate number is exit 2 with every conflicting path
      --section prints only the section body without the header (empty or missing section: exit 0, empty stdout; unknown name: exit 1)
      --json prints one JSON document: number, status, type, priority, project, title, summary, created, who, details, user_comments, comments, journal[], unknown, unknown_encoding, warnings[]; status comes from the file name
      the modes are mutually exclusive; diagnostics go to stderr only; extra positional args: warning (exit 0) in plain, error (exit 1) in --section/--json;
      --project <name> selects the store (general or a registry entry) and works from any current directory; only the split "--project name" form, the "--project=name" form is refused;
      an unknown or moved/deleted project, a missing value or a repeated flag is exit 1; -P stays the filter/metadata flag and never selects a store
      text output escapes control characters: C0 (except LF and TAB) and DEL as \xNN, C1 and bidi/zero-width format runes as \uNNNN, invalid UTF-8 byte by byte; --json output is unchanged
  ticket set <number> <status> ["comment"]
      change the status (renames the file itself and appends a line to the ticket journal);
      re-setting the same status with a comment appends a journal entry
      (status and file name unchanged), without a comment it is an error;
      the comment may be given as ONE argument: - — stdin, @<file> — file content, @@name — file named "@name";
      a bare @ as the ONE comment argument (no path) is an error (exit 1), a missing file and a failed stdin read are errors too — the ticket name, its bytes and the journal stay unchanged;
      the content is copied byte for byte, and exactly one trailing LF or CRLF is stripped; any other CR or LF — a second trailing LF, a lone trailing CR, an embedded line break — is refused (exit 1), nothing is written;
      two or more comment arguments are joined with a space and used literally — no file and no stdin is read;
      trade-off: a lone "-" or "@..." argument is never a literal comment, and two arguments are not a byte-exact escape (the join inserts a space);
      "-" reads stdin to the end of the input; on a terminal it waits for EOF (Ctrl-D)
      moving an archived ticket back to open/wip restores it from the archive into work;
      set never assigns deleted: naming it, or a ticket whose file lives in deleted/, is refused — exit 1, the file is unchanged
  ticket edit <number> [--title "<brief>"] [--type BUG|OPS|TD|ENH] [--priority low|normal|high] [--project <project>]
      edit the title/type/priority/project of a ticket in place (status and file name never change);
      an archived ticket is edited inside the archive/ without a reopen, --project only changes the metadata;
      only separate "--flag value" pairs: "--flag=value" and short flags are refused; a repeat keeps the last value;
      an explicitly unchanged value refuses the whole edit (exit 1, nothing is written); success is silent (exit 0);
      a ticket whose file lives in deleted/ is refused (exit 1, nothing is written)
  ticket comment <number> [-] [--file <path>] [--json] [--schema]
      append a text block to the Comments section (never a replacement); the payload source is exactly one of - (stdin) or --file <path>;
      no source or both sources is a usage error (exit 1) and the terminal is never read; --file is read byte for byte, an empty file is read as an empty payload;
      --json treats the payload as strict JSON {"text":"<payload>"} (single field): unknown fields are exit 1 with the field list/format/example, invalid JSON or trailing garbage are exit 1 with position/format/example, never a plain-text fallback;
      --schema prints the JSON Schema to stdout (exit 0, no lookup, no write) and cannot be combined with a source;
      only separate "--flag value" pairs after the positional number; a payload line that is a markdown heading (1-6 '#' then whitespace or end of line) is refused (exit 1) with its line number;
      an empty payload is refused (exit 1); success is silent (exit 0), parse warnings go to stderr; a deleted/ ticket is refused, an ambiguous number is exit 2 with every conflicting path
  ticket section set <number> <section> [-] [--file <path>] [--json]
      replace the body of an editable section; <section> is a canonical CLI token (a protected or unknown name is refused, exit 1, listing the editable names);
      the payload source is exactly one of - (stdin) or --file <path>; no source or both is a usage error (exit 1), the terminal is never read;
      --file is read byte for byte (an empty file clears the section); --json treats the payload as strict JSON {"text":"<payload>"} (single field), unknown fields or invalid JSON are exit 1, never a plain-text fallback;
      an empty payload clears the section (an empty summary renders as the title); a payload markdown-heading line is refused (exit 1) with its line number;
      only separate "--flag value" pairs after the positionals; success is silent (exit 0), parse warnings go to stderr;
      a deleted/ ticket is refused (exit 1), an ambiguous number is exit 2 with every conflicting path
  ticket archive [<number>]
      move closed tickets (done/closed) into archive/;
      without a number — all closed ones, with a number — only the given one;
      deleted tickets are ignored: never moved into the archive and never restored from it
  ticket recover <number> <new-file> [--yes]
      recover a ticket after an interrupted status change that left two files for one number;
      <new-file> is the basename to keep (for example T-0001-done.md), never a path;
      without --yes it prints the kept and the deleted file and asks yes/no;
      without --yes and without a terminal it refuses and changes nothing;
      only the stale old file is removed, the kept file is never rewritten;
      a repeat after a successful recovery, and a single file already named <new-file>, are a conservative no-op success;
      recover only checks that the wanted file is present: it cannot prove that it is the previously saved file and not a lone stale one,
      so exit 0 means "the wanted name is already on disk", not "a recovery happened"
      exit 2 when the number is not cleanly recoverable (three or more files, diverging contents, equal statuses in the file names);
      keeping the stale file, naming a file outside the pair or a single file with another name is exit 1 and changes nothing;
      a crash pair that includes deleted/ is recovered the same way — keeping the deleted file is allowed, keeping the stale source stays exit 1
  ticket delete <number|filename> [--yes] [--force]
      soft-delete a ticket into deleted/ (body, metadata and journal are preserved; one transition-to-deleted journal line is appended);
      <number|filename> is one ref: a number or an exact base name (for example T-0001-open.md), never a path;
      without --force only an open ticket in the main directory is deletable; --force also covers the other main statuses and archive;
      without --yes it prints the candidate path and asks yes/no; without --yes and without a terminal it refuses and changes nothing;
      --yes skips the prompt but never the guard; a duplicate number or an identical base name in several directories is exit 2 with every conflicting path;
      an exact base name picks one file out of a duplicate number; already deleted, a target collision or a not-found ref is exit 1 and changes nothing;
      a repeat after a successful delete is exit 1 (already deleted), never a no-op success; success prints the deleted file's path
  ticket normalize [-P <project>] [--dry-run]
      one-shot: bring legacy ticket files to the canonical markdown layout;
      only files whose bytes differ from the canonical form are rewritten: the name and status stay the same,
      the journal gains no line (there is no migration journal entry);
      -P limits the run to one project (exact match, case-sensitive);
      --dry-run prints the paths that would be rewritten and rewrites no ticket files (opening the store still sweeps orphaned .tmp files of finished writers);
      files the command will not fix are skipped with a warning (old "- Status:" labels, incomplete metadata);
      if any file is skipped for incomplete metadata the run exits 1 (the other files are still normalized);
      deleted tickets are rewritten in place too (walk order: main, then archive, then deleted)
  ticket update-check
      newer release on GitHub? (explicit; never automatic); per-user cache (24 h), 1 h backoff; offline-safe: failure never blocks other commands
  ticket projects
      the project registry: the PROJECT PATH EXISTS TICKETS STALE DESCRIPTION table (general first, then JSON order; stale entries are never hidden);
      a missing/moved project is diagnostics, not an error (exit 0); a broken registry is a localized error (exit 1)
  ticket projects add <name> <path> [--description "<text>"] [--reason "<text>"]
      append an entry and its audit record; the path is stored verbatim (no ~ or $VAR expansion, no automatic clean) and must be absolute; the name is trimmed, must be unique, must not be "general", and its directory must differ from every other entry (directory identity, not string prefix) and from the built-in general store (exit 1); --description is optional and taken literally; --reason is optional here (localized default); a broken registry or a failed write is exit 1
  ticket projects edit <name> [--path "<path>"] [--description "<text>"] --reason "<text>"
      rewrite only the fields the flags name: --reason is required (absent or blank after trimming: exit 1) and at least one of --path/--description is required (exit 1); an unknown name (exit 1) or an edit that changes no field (exit 1) leaves the file untouched; created_at is preserved (empty for a v1 entry), updated_at is the new stamp; flags are separated values only — the glued --flag=<value> form is an unknown flag (exit 1), a repeated flag keeps the last value
  ticket projects remove <name> --reason "<text>"
      drop the entry and append the audit record of its removed fields; --reason is required (exit 1 when absent or blank), an unknown name is exit 1; every write stores version 2 and replaces the file via a temp file renamed under a ticket.json.lock; a v1 registry is upgraded on the first write and older binaries refuse version 2, so upgrade the binary before writing
  ticket stores
      the selected-store diagnostics: the line selected=<project|-> tier=<--tickets-dir|TICKETS_DIR|scan|registry|none> path=<...|->,
      then general and the registry entries with exists/stale; an unresolved ordinary store is diagnostics (exit 0), not an error
  ticket stores migrate [--yes]
      move the pre-T-0249 store (os.UserConfigDir()/tickets) into the general store, keeping every file name, number, status and byte;
      a dry run by default: it prints one '  <name> <new|present>' line per transferable ticket plus a summary and writes nothing — no directory, no lock, no temp file, no backup;
      --yes is a bare switch (a glued --yes=true is a usage error) and applies the move: the target store is created when missing, files are published with a no-replace link,
      and the legacy directory becomes <config>/ticket/backups/legacy-tickets-<ts> in one rename (a verified copy plus delete only when the rename reports a cross-device move);
      a same-named file with different bytes in the target store aborts the whole run before anything is written (exit 1, the legacy store untouched); identical bytes count as already migrated;
      -C/--tickets-dir and $TICKETS_DIR are ignored: the source and the target are the global locations; nothing to migrate is exit 0 and a repeated run is a no-op
  ticket db ping
      mode D: check the database connection; prints the connection result to stdout and the environment banner to stderr (exit 0)
  ticket db status
      mode D: print the environment label state and the schema version (exit 0 in every label state, including "label not set"; the banner goes to stderr)
  ticket db init [--env PROD|TEST] [--reset]
      mode D: apply database schema changes and write the environment label (default TEST); needs an owner-role DSN (the role ticket_owner or a member of it) from --db, key "db" in --config <path> or $TICKETS_DB_URL — the default ticket_app is not an owner;
      a base labelled PROD by any source (the ticket.env_meta row or the ticket.env_label parameter) is refused before any change (exit 1), and so is a label read error; --env PROD on a non-PROD base is allowed;
      an existing schema ticket without --reset is refused (exit 1); --reset drops only that schema (DROP SCHEMA ticket CASCADE) and initialises from scratch;
      the GPG signatures of the built-in migrations are verified before any change to the base (the read-only label and schema probes run first)
      --db/--config/--as are accepted before the command and after the subcommand; --env belongs to init only
  ticket-migrate [--db <dsn>] [--config <path>] [--prod] [--dry-run]
      separate binary: applies the built-in database migrations (GPG signatures verified first) and prints "ticket-migrate: applied N migration(s); schema version N";
      --prod is required on a base labelled PROD — without it the run refuses with "base is labelled PROD; pass --prod to apply migrations" (exit 1);
      --dry-run changes nothing: it prints the label line, "schema version N" or "no schema", then "pending N <name>", "signer <fingerprint>" and the full SQL of every pending migration, or "no pending migrations"

Global flag (before the command, every command):
  -C <path>, --tickets-dir <path>
      path to the tickets directory itself (not the project root); works from any current directory
  --verbose
      debug log to stderr; TICKET_LOG=<path> also enables logging and sends the records to that file (the file wins over the flag);
      accepted only BEFORE the command name; after help/version it is ignored; the glued form --verbose=x is not recognised;
      stdout is never used for log records; init ignores --verbose (no logger is built for init)

Database mode (mode D, part 1): `ticket db …`, or a store command with a DSN (--db <dsn>, key "db" in --config <path>, $TICKETS_DB_URL), switches to PostgreSQL; commands outside the store surface (version, help, update-check, projects, stores, init, comment --schema) never switch.
In mode D no ticket files are opened, written or locked; a store command answers "mode D: command not yet implemented (part 2)" and exits 1.
DSN (first match wins): --db <dsn> → key "db" in --config <path> → $TICKETS_DB_URL → default postgres://ticket_app@127.0.0.1:55432/tickets?sslmode=disable; a password inside --db is refused — use $TICKETS_DB_PASSWORD, $PGPASSWORD or key "db_password" in a 0600 --config file; loopback accepts sslmode=disable, any network host requires sslmode=verify-full.
--as <login>: in part 1 only db init uses it — as the audit field set_by of the environment label (the flag value, or "db init" without the flag); key "as" in --config <path> and $TICKETS_AS do not affect db init; the principal of the data commands comes with part 2+.
db command exit codes: 0 — success (db status is 0 in every label state); 1 — configuration, connection, owner-DSN or label error, unknown subcommand, and every store command in mode D.

Tickets dir discovery (first match wins): -C/--tickets-dir → $TICKETS_DIR → upward scan for tickets/ from the current directory → the project registry (os.UserConfigDir()/ticket/ticket.json). Exception: init uses <cwd>/tickets without an upward scan.

Lock timeout: TICKET_LOCK_TIMEOUT sets how long the .lock may remain without holder progress before ticket returns an error (while the holder keeps working, the wait is extended up to 12× the configured value); the value is a Go duration with a mandatory unit (30s, 2m, 500ms); an empty or invalid value silently falls back to the default; 0 or less means a single attempt with no wait; it applies to new, set, edit and archive.

Exit codes: 0 — success; 1 — error (bad arguments, ticket not found, collision, input or store error, failed update check); 2 — ambiguous ticket number (commands show, set, edit, archive, new, recover, delete, comment, section): one number belongs to several files — the number and the conflicting files are printed to stderr. The list command prints the same warning for duplicates but exits with code 0; 3 — update available (command update-check). Duplicate numbers inside `tickets/deleted/` follow the same rules: `list` (any mode) warns and exits 0, `show` exits 2 with every conflicting path, and `set`/`edit`/`comment`/`section` refuse a deleted ticket with exit 1.

Statuses: open — new; wip — in progress; done — fixed; closed — rejected/duplicate; deleted — soft-deleted (terminal, read-only).
Types: BUG — breakage; OPS — incident/maintenance; TD — tech debt; ENH — enhancement.
Secrets (passwords, tokens, keys) must NOT be written into tickets.
```

## Database mode (part 1)

`ticket db …` switches the CLI to PostgreSQL (mode D). Part 1 implements three subcommands; the ticket data commands under mode D are NOT implemented yet — they answer `ticket: db: mode D: command not yet implemented (part 2)` and exit 1.

```bash
ticket db ping                                    # connection check, banner to stderr
ticket db status                                  # label state + schema version
ticket-migrate --db postgres://ticket_owner@127.0.0.1:55432/tickets?sslmode=disable   # migrations on an existing base
ticket db init --env PROD                         # schema changes + label (--env TEST by default)
```

- Mode D is switched on by `ticket db …` or by a store command that carries a DSN (`--db <dsn>`, key `db` in `--config <path>`, `TICKETS_DB_URL`); `version`, `help`, `update-check`, `projects`, `stores`, `init` and `comment --schema` never switch.
- In mode D no ticket files are opened, written or locked, and no tickets directory is needed.
- DSN, first match wins: `--db <dsn>` → key `db` in `--config <path>` → `TICKETS_DB_URL` → default `postgres://ticket_app@127.0.0.1:55432/tickets?sslmode=disable`.
- A password inside `--db` is refused: use `TICKETS_DB_PASSWORD`, `PGPASSWORD` or key `db_password` in a `0600` `--config` file. Loopback accepts `sslmode=disable`; any network host requires `sslmode=verify-full`.
- `--db`, `--config` and `--as <login>` are accepted before the command and after the `db` subcommand; `--env PROD|TEST` is rejected outside `db init`, and `--reset` takes effect only in `db init` (elsewhere it is ignored). `db init` needs an owner-role DSN — the role `ticket_owner` or a member of it — from `--db`, key `db` in `--config <path>` or `TICKETS_DB_URL`; the default `ticket_app` is not an owner. `db ping` and `db status` need neither.
- `db init` fails closed before any change: a base labelled PROD by any source (the `ticket.env_meta` row or the `ticket.env_label` parameter) is refused, and so is a label read error (exit 1); `--env PROD` on a non-PROD base is allowed. An existing schema `ticket` is refused without `--reset` (exit 1); `--reset` drops only that schema (`DROP SCHEMA ticket CASCADE`) and initialises from scratch.
- Migrations on an existing base are applied by the separate binary `ticket-migrate [--db <dsn>] [--config <path>] [--prod] [--dry-run]`: the GPG signatures of the built-in migrations are verified before any SQL, `--prod` is required on a base labelled PROD (otherwise it refuses with `base is labelled PROD; pass --prod to apply migrations`, exit 1), a run prints `ticket-migrate: applied N migration(s); schema version N`, and `--dry-run` changes nothing while printing the label line, `schema version N` or `no schema`, every `pending N <name>` with its `signer <fingerprint>` and full SQL, or `no pending migrations`.
- In part 1 only `db init` uses `--as` — as the audit field `set_by` of the environment label (the flag value, or `db init` without the flag); key `as` in `--config <path>` and `TICKETS_AS` do not affect `db init`; the principal of the data commands comes with part 2+.
- Exit codes: `0` — success (`db status` is `0` in every label state, including "label not set"); `1` — configuration, connection, owner-DSN or label error, unknown subcommand, and every store command in mode D.

## Global flags

Two global flags are recognised, and both are accepted only BEFORE the command name: `-C <dir>` / `--tickets-dir <dir>` (also `--tickets-dir=<dir>` and the glued `-C<dir>`) picks the tickets directory for one invocation, and `--verbose` turns on the debug log.

`--verbose` writes the log to stderr; if `TICKET_LOG` is set to a path, records go to that file instead (the file wins over the flag). stdout is never used for log records. A token that looks like a global flag but appears AFTER the command name is a subcommand argument, not a global flag — `ticket list --verbose` and `ticket new "T" -d x --verbose` are errors, not silent no-ops. `--verbose` after `help`/`version` is ignored, and the glued form `--verbose=x` is not recognised.

```bash
ticket --verbose list                 # debug log to stderr
ticket --verbose show 7 2>/dev/null   # log still goes to stderr, ticket text stays on stdout
```

The record format, the destination rules, the failure behaviour and the complete event list live in [configuration.md](configuration.md) — they are not duplicated here.

## Editing metadata (`edit`)

Edits the metadata of an existing ticket in place — only title, type, priority and project; the status and the file name never change, the default Summary and the Journal are updated, the unrelated body sections are preserved:

```bash
ticket edit 7 --title "New title" --type ENH --priority high --project otherproj
```

- Four fields only, long flags only, split form only: `--title <title>`, `--type BUG|OPS|TD|ENH`, `--priority low|normal|high`, `--project <project>`. The glued `--title=value` form is NOT recognised and there are no short flags. The number must come first; an unknown flag, a missing value or an extra positional argument is exit 1, and so is a call without any field.
- Values are validated before anything is written: an invalid type or priority, a whitespace-only title or project, or a leading dash in the title is exit 1 with no write. `--title` rejects C0 control characters (except TAB), DEL, C1 controls (0x80–0x9F) and invalid UTF-8 with the same "title contains control characters" message as `new`; `--project` rejects the same set with the "edit value" message (journal injection). TAB and multi-byte UTF-8 (emoji, Cyrillic) are allowed.
- Every explicitly passed value that equals the current one rejects the WHOLE operation with exit 1 and writes nothing — even when the other fields would change. Success is silent: exit 0, nothing on stdout or stderr — unless `.lock` was replaced while held during the mutation, in which case one warning line goes to stderr with exit code still `0` and stdout unchanged (on Windows the scenario is unreachable, `LockRaced()` is always `false`, and no warning is printed).
- Each changed field appends its own journal line `<field>: old → new` in the fixed order title, type, priority, project, under one timestamp and one author; the status transition of the line is the current status (From = To), so values containing parentheses round-trip.
- Changing the title rewrites the H1; the Summary section is updated only when it was empty or still equal to the old title (the default) — a custom Summary is preserved.
- Status and file name never change; an archived ticket is edited in place (no reopen, no move). `--project` rewrites only the metadata field — per-project directories do not exist, nothing is moved.
- The write reuses the same-status in-place path of `set` (temp file in the same directory, then rename); a read-only tickets directory is refused. An ambiguous number behaves like `show`/`set`: both conflicting absolute paths go to stderr, exit 2.
- A ticket whose file lives in `tickets/deleted/` is refused before any write (exit 1, file unchanged): `deleted` is terminal and read-only, so `edit` cannot resurrect it. There is no undelete.

## Recovering after an interrupted status change (`recover`)

A status change is a multi-step commit: the new file is created by link, then the tmp and the old file are removed. If the process is killed or hits a timeout between the steps, both files survive — for example `T-0007-open.md` and `T-0007-done.md`. The number becomes ambiguous: `show`, `set` and `archive` print both conflicting ABSOLUTE paths to stderr and exit with code 2. For exactly that pair there is a command:

```bash
ticket recover <number> <new-file> [--yes]
```

- `<new-file>` — the BASENAME from the ambiguity diagnostic (for example `T-0007-done.md`); a directory must not be given: the basename is matched against entries in `tickets/`, `tickets/archive/` and `tickets/deleted/` (a pair left by a `reopen` or by an interrupted `delete` is recovered too). An identical basename in both directories is a refusal: the path is never guessed.
- Without `--yes` the command prints what is kept and what will be discarded, and asks yes/no. Without a terminal (non-TTY) and without `--yes` — exit 1 and no action at all: a pipeline cannot delete a file by accident, automation MUST pass `--yes`.
- The signature is matched strictly: the new file must equal the old file plus EXACTLY one trailing journal entry `From=old status → To=new status`, and the old file must LACK that trailing entry. The comparison runs after parse/render (every field, unknown/RawTemplates included): any other difference, an extra or a foreign journal entry is a refusal.
- The selected name must be the new file. Naming the old one (keep old) is a refusal with a hint: `recover` the new file first, then `ticket set` back to the previous status if needed.
- ONLY the old file is deleted; the new file is never opened for writing, its content and journal stay byte-identical, no `tmp/` and no recovery journal entry are created.
- A repeat is a conservative no-op: when only the new file remains, the command exits 0 and changes nothing (the file is not reopened for writing). The same exit 0 covers a single file that is already named `<new-file>` — the postcondition is "the wanted name is on disk", never proof that this was the previously saved file.
- Rolling the status back is an ordinary follow-up `ticket set <number> <old-status> "reason"`: it appends the journal and renames the file. `recover` has no rollback flag.
- A crash pair that includes `tickets/deleted/` is recovered by the same signature rule: keeping the deleted file (`T-NNNN-deleted.md`) succeeds, and keeping the stale source is the ordinary keep-old refusal (exit 1). Recovering such a pair does not undelete anything: the ticket stays terminal.
- Any error leaves the pair in place. Path reporting depends on the diagnostic: the ambiguity report (more than two files, and the same report from `show`/`set`/`archive`) lists every conflicting ABSOLUTE path, while a `RecoveryState` refusal names only the conflicting BASENAMES — the same-status refusal names none. Do not count on paths appearing in every error: retry with the basename after fixing the cause.

Exit codes: `0` — success, including a conservative no-op (a repeat after a successful recovery, or a single file already named `<new-file>`) — `0` means the wanted file name is on disk and does NOT prove that a recovery happened; `1` — a usage error, a refused confirmation, a missing file, an I/O error (archive scan included), the keep-old choice and a selection that is not the crash pair; `2` — the number cannot be recovered automatically: more than two files, diverging content or equal statuses. For automation, exit code `2` means "do not touch it": the pair needs a manual review.

```bash
ticket set 7 done "fixed"                 # interrupted midway: exit 2, both files on stderr
ticket recover 7 T-0007-done.md           # interactive: keep/discard + yes/no
ticket recover 7 T-0007-done.md --yes     # the same without the question, for automation
```

🔴 `recover` deletes a file, so test it only in a sandbox: `-C /tmp/…` or `TICKETS_DIR`, never in the live `tickets/`.

## One-shot layout migration (`normalize`)

Files in the pre-MD022 layout (the current format without the blank line before and after every header) are readable, but a plain `ticket set` used to rewrite them lazily and append a "status: X → X" journal line. `normalize` performs that rewrite once, without touching the journal:

```bash
ticket normalize --dry-run      # print the paths that would be rewritten, rewrite no ticket file
ticket normalize                # rewrite them in place
```

- Only files whose bytes differ from the canonical render are rewritten; the file name never changes and no journal line is appended.
- The file name is authoritative (V19): a status line in the body that disagrees with the name is rendered to the name's status, silently and without a journal entry.
- Two guards skip a file with a warning on stderr and leave it byte-identical: bash-era label lines the parser cannot reproduce (`- Статус:`, also indented or with a `*`/`+` bullet, and with a space before the colon), and incomplete metadata (empty type/priority/project, blank title, zero created date). Any incomplete-metadata skip makes the run exit 1 after the remaining files are normalized (also with `--dry-run`); bash-era label skips alone still exit 0.
- `-P <project>` limits the run to one project (exact, case-sensitive). Duplicate numbers are reported like `list` does, both files are migrated and the exit code stays 0 — `normalize` never returns 2.
- Deleted tickets are normalised in place as well: the walk order is main → archive → deleted, an unreadable or invalid deleted file is skipped with the same warning an archived one gets, and the file name stays authoritative. `--dry-run` rewrites no ticket file, deleted files included.
- `--dry-run` takes no lock and no write probe, so it also works on a read-only `tickets/` directory.
- A store open is not entirely write-free: opening the store — read-only `list`, `show` and `normalize --dry-run` included — removes the orphaned `.tmp` files of writers that already finished. That is the only write a read-only mode makes, and ticket data is never touched. The `.tmp` files live in `<dir>/.tmp/<host-tag>/`: this host's leftovers follow the pid rules, while another host's directory and the legacy flat `.tmp` files are removed only when they are older than 7 days — see the temporary-files section in [configuration.md](configuration.md).

The body payload is still copied verbatim: `normalize` adds no markdown spacing inside `Details` (there is no `--prose` pass), so a hand-written list or `##` sub-heading keeps its MD032/MD022 findings; in a file whose layout is already canonical, `--dry-run` reports nothing to do. Block spacing inside the payload is written by `ticket new` only, at creation time.

🔴 `normalize` rewrites files in place: run it on a copy first — `rm -rf /tmp/corpus && cp -r tickets /tmp/corpus && ticket -C /tmp/corpus normalize --dry-run`.

## Ticket file format

- File name: `T-NNNN-<status>.md`; numbers are issued atomically via OS locks and are never reused.
- Status lives in the file name. Never rename files manually: `ticket set` performs the status change (it renames the file itself and appends the ticket journal).
- Lifecycle: `open` (new) → `wip` (in progress) → `done` (fixed) / `closed` (rejected/duplicate). `deleted` is terminal and read-only: only `ticket delete` assigns it, `set` (a reopen included) and `edit` refuse a ticket whose file lives in `tickets/deleted/`, and there is no undelete.
- Types in the header: `BUG` — breakage; `OPS` — incident/maintenance; `TD` — tech debt; `ENH` — enhancement.
- i18n: the file format follows `TICKET_LANG` at creation time. An English locale produces plain labels (`## Summary`, `- Status: open`); a Russian locale produces bilingual labels (`## Summary (Кратко)`, `- Status (Статус): open`). Tickets with Russian-only headers (`## Кратко`, `- Статус:`) are not recognised by the parser: those fields stay empty and the next `set` rewrites the file in the current format without them — fix such files by hand. Files in the pre-MD022 format (current format, but without the blank line after the heading) are read and normalised on the next `set`.
- Provenance slot `- Tool: ticket v2.2.0` (Russian locale: `- Tool (Инструмент): ticket v2.2.0`), placed after `- Project:`: the version of the `ticket` binary that wrote the file LAST — the writer, not the author. A dev build writes `ticket dev`.
- The slot is optional: a file without it is valid and canonical, and `ticket normalize --dry-run` reports nothing for such a store. `ticket new` always writes the slot; `set`, `edit`, `comment`, `section set`, `archive` and `delete` update it whenever they rewrite the file; `list`, `show` and `show --json` never touch the file, and `recover` does not render it. `normalize` adds or updates the slot only in the files it rewrites anyway.
- An older binary does not lose the line — the unknown meta line is preserved as raw text — but on the next rewrite it moves below the meta block, with an extra blank line; `ticket normalize` from a new build restores the layout.
- `ticket new` without `-d` (or with an empty `Details` value, e.g. from an empty file or stdin) inserts a format block into `Details` — the numbered-list rule: one item per line, `N. <what> — <file:line>; <fix>`.
- Archive: `ticket archive` moves closed tickets into `tickets/archive/`; `list archive` shows the archive; `show` and `set` work with archived tickets — moving one back to `open`/`wip` returns it into work; `edit` edits an archived ticket in place, without moving it.
- Deleted: `ticket delete` moves a ticket into `tickets/deleted/T-NNNN-deleted.md` (body, metadata and journal preserved, one journal line appended). The status is terminal and read-only; `list deleted` is the only mode that shows these tickets, `archive` ignores them, and ticket numbers are never reused.
- Secrets (passwords, tokens, keys) must NOT be written into tickets.

Example ticket (`TICKET_LANG=en ticket new "Broken export" -t ENH -p low`):

```markdown
# T-0002 · ENH: Broken export

- Status: open
- Priority: low
- Created: 2026-09-04 05:54 · by: erdmitry
- Project: tmp
- Tool: ticket v2.2.0

## Summary
Broken export

## Details
<!-- Details = numbered list:
1. <what> — <file:line>; <fix>
-->

## User comments

## Comments

## Journal
- 2026-09-04 05:54 — ticket created (erdmitry).
```

## Sections

- `Summary` — brief description.
- `Details` — specifics as a numbered list, one item per line: `N. <what> — <file:line>; <fix>` (file:line, logs, reproduction).
- `User comments` — written by the user, read by the agent before working on the ticket; the agent never writes there.
- `Comments` — the agent's working notes; `ticket comment` appends a block here.
- `Journal` — append-only log written automatically by `new` / `set` / `edit` / `comment` / `section set`.

Agent integration, cross-project work, the archive and the delete lifecycle in context: [scenarios.md](scenarios.md).
