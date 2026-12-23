# ticket

**English** | [Русский](README.ru.md)

Cross-platform (Windows / Linux / macOS) CLI ticket system in Go.

## What is it

- Tickets are plain Markdown files `T-NNNN-<status>.md` in the project's `tickets/` directory — the single source of truth: readable by a human without any tools (`cat`, editor, `git diff`), no database.
- One static binary `ticket` (`ticket.exe` on Windows), built with `CGO_ENABLED=0`, zero runtime dependencies.
- Cross-platform counterpart of the bash version [init-tickets.md](https://gitlab.com/ai-dmitry/promts/-/blob/main/init-tickets.md).
- New and rewritten ticket files record the `ticket` version that wrote them last (`- Tool: ticket v2.2.0`), so the provenance of a file survives upgrades; a file written by an older build may carry no such line, and that is valid.

## 🎬 Video

[![Watch on YouTube](https://img.youtube.com/vi/UW6O2zhEPwc/hqdefault.jpg)](https://youtu.be/UW6O2zhEPwc)

- [YouTube](https://youtu.be/UW6O2zhEPwc)
- [Dzen](https://dzen.ru/video/watch/6a9a61d4b6339503daf3830e)
- [Rutube](https://rutube.ru/video/29ab80e52b2d3c7afaef1eae0d0a0565/)

## Quick start

From the project root:

```bash
ticket init                                             # create tickets/ (idempotent)
ticket new "Broken export" -t BUG -p high -d "Fails on large files"
ticket list [--type BUG|OPS|TD|ENH] [--priority low|normal|high]   # active tickets (open + wip)
ticket search export                                    # full-text search in the main directory, archive and deleted/ (--limit 50 default, --json array)
ticket show 7 [--section <name>] [--json]               # print a ticket (searches the archive and deleted/); --section = section body only, --json = JSON document (mutually exclusive)
ticket set 7 done "fixed, tests green"                  # change status, renames the file
ticket edit 7 --title "Export fails on huge files"      # edit metadata in place; silent success, one journal line per changed field
ticket comment 7 -                                      # append to the Comments section (payload: - = stdin or --file <path>)
ticket section set 7 details -                          # replace an editable section body (payload: - = stdin or --file <path>)
ticket delete 7 --yes                                   # soft-delete into tickets/deleted/ (terminal, read-only; prompt without --yes)
ticket recover 7 T-0007-done.md                        # resolve a crash pair (ambiguous number, exit 2)
ticket normalize --dry-run                              # list legacy ticket files that would be re-rendered
ticket normalize                                        # re-render them in place (name untouched; body status reconciled to it, no journal line)
```

`ticket new` writes the part of the file it owns so that it passes MD022/MD032 for the shapes it supports — ATX headings (1–6 `#`, up to three leading spaces) and column-0 list blocks (a `-`, `+`, `*`, `N.` or `N)` marker followed by a space or tab): with a non-empty `Details` it inserts only the missing blank lines around them inside the payload. Only those shapes pass; other shapes and adjacency cases (nested items, indented markers, thematic breaks, non-column-0 blocks, a heading immediately followed by an indented block or a comment) are deliberately left unchanged and carry no promise — this is not a universal lint-clean guarantee. The insertion is whitespace-only — every non-whitespace byte of the resolved payload is written unchanged. Existing files are not migrated: `ticket normalize` (and `--dry-run`) still copies the body verbatim and has no `--prose` pass.

`deleted` is a terminal, read-only status: `ticket delete` moves the file into `tickets/deleted/` (body, metadata and journal preserved), `list deleted` is the only mode that shows such tickets — `active`/`open`/`wip`/`done`/`closed`/`archive`/`all` hide them, and there is no undelete. Numbers are never reused.

## Project registry and the general store

Beyond per-project `tickets/` directories, `ticket` can keep a per-user **project registry** (`ticket.json` in the user config directory: `~/.config/ticket/` on Linux, `~/Library/Application Support/ticket/` on macOS, `%APPDATA%\ticket\` on Windows) that maps project names to their tickets directories — it becomes the fourth tickets-directory resolution tier after `-C`, `$TICKETS_DIR` and the upward scan. The same directory hosts the built-in **general store** (`tickets/` next to the registry, project name `general`) for cross-project tickets; it is never selected implicitly and has no auto-init. The CLI both reads and writes the registry: `ticket projects add|edit|remove` maintain it, while `ticket projects` without arguments and the resolver only read it. Entries carry `created_at`/`updated_at` and every change appends an audit record (`at`, `action`, `project`, `reason`, `actor`, `changes`) to `history` — schema version 2. A version 1 file still loads, is upgraded on the first write, and after that cannot be read by a binary that only knows version 1 (there is no forced migration; upgrade the binary before writing). Registry-aware commands: `ticket projects`, `ticket stores`, `ticket list --all-projects` / `--stores a,b`, `ticket show N --project <name>`. Details: [configuration.md](docs/configuration.md) (file format, validation) and [usage.md](docs/usage.md) (command reference).

## Exit codes

- `0` — success.
- `1` — error: bad arguments, ticket not found, collision, input or store error.
- `2` — ambiguous ticket number: the number belongs to several ticket files; the number and the conflicting files are printed to stderr.
- `3` — update available: the explicit `ticket update-check` found a newer release on GitHub (the command never runs automatically; `0` covers up to date / no releases / dev build, a failed check is `1` and never blocks other commands).

`ticket list`, `ticket search` and `ticket normalize` report parse warnings and duplicate numbers on stderr but still exit 0: they are inventory, search and migration commands, never a gate.

`ticket recover` uses the same codes: `0` also covers a conservative no-op — a repeat after a successful recovery, or a single file already named `<new-file>` — so `0` means the wanted file name is on disk and never proves that a recovery happened; `1` covers a usage error, a refused confirmation, a missing ticket, an I/O error (archive scan included), the keep-old choice and a name that is not the crash pair; `2` means the number cannot be recovered automatically — more than two files, diverging content or equal statuses. The ambiguity report prints both conflicting absolute paths, while `<new-file>` for `recover` is always a bare basename.

## Documentation

- [Installation](docs/installation.md) — putting `ticket` on your `PATH`, tickets-directory resolution (`-C`, `$TICKETS_DIR`, upward scan, registry), one binary for many projects, migration note.
- [Usage](docs/usage.md) — full command reference, ticket file format.
- [Configuration](docs/configuration.md) — environment variables `TICKETS_DIR`, `TICKET_WHO`, `TICKET_LANG`, `TICKET_LOCK_TIMEOUT`, `TICKET_LOG`; the project registry: schema version 2, the write commands, atomicity and the v1 compatibility note; the debug-log section covers `--verbose`, the record format and the event list.
- [Scenarios](docs/scenarios.md) — typical workflows: agent integration (`AGENTS.md` block), agent skill, archiving, cross-project tickets.
- [Development](docs/development.md) — building from source, cross-compilation, testing, Windows smoke.
- [Changelog](CHANGELOG.md) — release history, Keep a Changelog format.

## Links

- bash original: [init-tickets.md](https://gitlab.com/ai-dmitry/promts/-/blob/main/init-tickets.md)

## OpenPGP key

The project's OpenPGP (GPG) key is published on the keyserver `hkps://keys.openpgp.org`.

- Fingerprint: `0CAF1003F44DD0E4990F4EFF6AB4D0E6AA282FC9`
- Keyserver: `hkps://keys.openpgp.org`
- User ID: `dmitry.linux <dmitry.linux@mail.ru>`

```bash
gpg --keyserver hkps://keys.openpgp.org --recv-keys 0CAF1003F44DD0E4990F4EFF6AB4D0E6AA282FC9
gpg --fingerprint 0CAF1003F44DD0E4990F4EFF6AB4D0E6AA282FC9
```

The hex digits printed by the second command must be identical to the fingerprint above — `gpg` prints them in space-separated groups, so compare the digits themselves. This OpenPGP key signs the release tag and the detached signature of the release checksum file (release runbook: `docs/releasing.md`), while COMMITS are signed with a different key — an SSH key (`gpg.format = ssh`, `~/.ssh/id_ed25519-ai-base`) — so the OpenPGP key is never used for commit signatures.

## Status

**v1 done.**

## What's next

There are ideas for further development of ticket, but they will be published later in a complete form. When there is something to show, a link will appear here.
