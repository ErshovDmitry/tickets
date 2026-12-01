# Installation

How to install the `ticket` binary, how it finds your tickets directory, and how to set up a project.

## Install the binary

Put the binary on your `PATH`:

- Linux / macOS: `~/bin/ticket`
- Windows: `%USERPROFILE%\bin\ticket.exe`

The binary is self-locating: it finds the tickets directory itself from any current directory, so you never need a per-project copy. It is a single static binary built with `CGO_ENABLED=0` and has zero runtime dependencies.

To build it from source, see [development.md](development.md).

## Tickets directory resolution

Resolution order, first match wins:

1. `-C <path>` / `--tickets-dir <path>` — per-invocation override; the path points at the tickets directory itself;
2. `$TICKETS_DIR`;
3. upward scan from the current directory for a child directory named `tickets` (git-style);
4. the project registry (see below) — only when the scan found nothing.

Environment variables are documented in [configuration.md](configuration.md).

## Configuration file and the general store

The CLI keeps its configuration in the per-user config directory (`os.UserConfigDir()`):

| Platform | Config directory | Registry file | General store |
|----------|------------------|---------------|---------------|
| Linux | `~/.config/ticket/` (or `$XDG_CONFIG_HOME/ticket/`) | `~/.config/ticket/ticket.json` | `~/.config/ticket/tickets/` |
| macOS | `~/Library/Application Support/ticket/` | `~/Library/Application Support/ticket/ticket.json` | `~/Library/Application Support/ticket/tickets/` |
| Windows | `%APPDATA%\ticket\` | `%APPDATA%\ticket\ticket.json` | `%APPDATA%\ticket\tickets\` |

Two things live there:

- **The project registry** — `ticket.json`, a JSON file that maps project names to the absolute paths of their tickets directories. It is the fourth resolution tier: when no explicit flag/env override and no upward scan match, the CLI walks the current directory's ancestors and picks the registry entry whose path (or project root) contains the current directory. The CLI both reads and writes it: `ticket projects add|edit|remove` maintain the file, while `ticket projects` without arguments and the resolver only read it. The file format — schema version 2 with per-entry timestamps and an append-only `history` audit trail — is specified in [configuration.md](configuration.md). An absent registry file is an empty registry, not an error.
- **The built-in general store** — `tickets/` next to the registry file, attributed to the reserved project name `general`. It is NOT a fallback: the resolver never selects it implicitly. Access it explicitly with `-C <path>`, `TICKETS_DIR`, `ticket show N --project general` or `ticket list --stores general`. `ticket init` creates it only when pointed at it explicitly (`ticket -C <path> init`); there is no auto-initialization.

Both paths follow `os.UserConfigDir()`, so on Windows the config and the general store live under `%APPDATA%` (roaming), while the update-check cache stays under `%LOCALAPPDATA%` and does not move. If the user config directory cannot be determined at all (no `%APPDATA%`/`$HOME`), the registry is treated as unavailable: resolution degrades exactly as with a broken registry, and the general store reports `exists=no`.

## Maintaining the registry

Register a project once, then run `ticket` from anywhere inside it:

```bash
# absolute path to the tickets directory itself, not the project root
ticket projects add alpha /home/alice/work/alpha/tickets --description "Alpha tracker"
ticket projects edit alpha --path /mnt/data/alpha/tickets --reason "moved to the new disk"
ticket projects remove alpha --reason "project archived"
```

`--reason` is required for `edit` and `remove` (an absent or blank reason is exit 1) and optional for `add`. Every write upgrades the file to schema version 2 and appends one audit record to `history`, is serialized against concurrent writers by `ticket.json.lock` in the config directory, and replaces the file atomically — a broken registry is refused with exit 1 and never overwritten. The owner-only file mode `0600`/`0700` applies on Unix only. A registry once written in version 2 cannot be read by an older binary that knows only version 1, so upgrade the binary before writing. Validation rules and the full schema: [configuration.md](configuration.md).

## Migration note

Projects created by older versions keep a binary or symlink at `tickets/bin/`. Those keep working when invoked from inside the project tree, because the upward scan still finds `tickets/`.

What no longer works: calling that binary by absolute path from an unrelated directory and relying on its location to locate the tickets. Use `-C <tickets-dir>` or `TICKETS_DIR` instead. The stale `tickets/bin/` copy can be deleted at your convenience.

## Quick start

From the project root:

```bash
ticket init
```

This creates `tickets/`, `tickets/archive/` and `tickets/deleted/`. The command is idempotent and honors the global target selection: `ticket -C <path> init` or `TICKETS_DIR=<path> ticket init` creates the structure at `<path>` instead of `<current directory>/tickets`. It does **not** install the binary — keep one `ticket` on your `PATH`.

## One binary, many projects

One binary on your `PATH` serves all projects: build it once into `~/bin/ticket`, then run `ticket init` in each project to create its tickets structure.

```bash
# Build gate: clean tree + VER from an explicit SHA (see development.md, "Build from source")
SHA=$(git rev-parse HEAD)
VER=$(git describe --tags --always "$SHA" 2>/dev/null | sed 's/^v//'); VER=${VER:-dev}
CGO_ENABLED=0 go build -ldflags "-X ticket/internal/cli.version=$VER" -o ~/bin/ticket ./cmd/ticket
cd <project>
ticket init
```

Build details and cross-compilation targets: [development.md](development.md).

## Git: commit or ignore

If the project is under git, decide whether to commit `tickets/` together with the project or add it to `.gitignore`. Both are valid: committing makes tickets part of project history and reviewable in `git diff`; ignoring keeps them local to the machine.
