# Security accepted risks

Registry of accepted security risks for the CLI config-path trust boundary
and the CI/CD surface, mirrored in
[docs/ru/security-accepted-risks.md](ru/security-accepted-risks.md). Each
entry records the risk, the attack scenario, the control that keeps it
acceptable, and the exact suppression in
[.github/zizmor.yml](../.github/zizmor.yml) (narrow `file:line:column`
ignores; no rule or severity class is ever disabled). The audit job itself is
described in `.github/workflows/ci.yml` (job `security`); the update and
baseline review procedure is in [docs/ci-triage.md](ci-triage.md).

## (a) ci-retry.yml: workflow_run + actions:write (T-0202)

- **Risk:** `.github/workflows/ci-retry.yml` holds `actions: write` and runs
  on `workflow_run` — a privileged, PR-adjacent workflow.
- **Scenario:** a malicious PR cannot execute code in this workflow (it has no
  checkout and no PR-controlled steps; it only calls `gh api` against
  trusted API data). The realistic drift scenario is a future edit that adds
  PR-controlled execution or artifact handling to the privileged context, or
  a `workflow_run` metadata change that reruns more than intended.
- **Control:** the change is a one-step, fail-closed design documented at
  T-0202; the zizmor auditor persona surfaces any drift of this privileged
  workflow (excessive-permissions High/High is not visible under the
  default regular persona); this registry entry makes the acceptance
  explicit. The file
  itself is out of scope for the T-0207 PR and must not be edited to silence
  findings.
- **Suppression (this finding only):**
  `dangerous-triggers ci-retry.yml:14:3`,
  `excessive-permissions ci-retry.yml:31:3`,
  `undocumented-permissions ci-retry.yml:31:3,50:7` (explicit permissions;
  duplication is deliberate),
  `concurrency-limits ci-retry.yml:13:1` (ci-retry starts for every CI
  run; a concurrency cap would break the retry function).
- **Links:** T-0202, T-0207, advisory `b431407f-7242-4963-9ea3-ee00ded6d0bb`.

## (b) Supply chain of CI tools

- **Risk:** the lint job downloads tools by mutable tags —
  `go install honnef.co/go/tools/cmd/staticcheck@v0.8.1`,
  `go install github.com/securego/gosec/v2/cmd/gosec@v2.30.0`,
  `npx --yes markdownlint-cli2@0.23.3`. A retagged or compromised release
  would run in CI without a local integrity check.
- **Scenario:** upstream account compromise or a malicious release under an
  existing tag; the poisoned binary executes on the runner with the job's
  (read-only) token.
- **Control:** accepted as an incremental, not a new class of risk (advisory
  §2): these tools already ran in CI before the audit existed. Only zizmor
  gets a verifiable pin today: release asset v1.32.0 + SHA-256
  `bb110cc765eca9cd7efb2e284a956be5974c60027b0970f16397d86208a9957b`
  (equal to the GitHub API digest at pin time) + offline Sigstore
  attestation verification (SLSA provenance/v1) against vendored
  `.github/zizmor/bundle.json` /
  `.github/zizmor/trusted_root.jsonl`. The ghcr.io image was rejected: it
  carries no attestation. Triggers for tightening: any new secret,
  self-hosted runner, `pull_request_target`, or new privileged workflow in
  CI — then option A of the advisory is not cancelled, the audit job's
  isolation is tightened instead (advisory §5).

## (c) Baseline findings accepted in ci.yml

- **Risk:** `cache-poisoning` (setup-go/setup-node caches) and a missing
  workflow-level `concurrency` group.
- **Scenario:** cache poisoning needs a fork PR to write the base branch
  cache — it cannot (read-only token in PRs); artifacts uploaded are this
  repo's own sources. A concurrency group would cancel pending jobs with an
  empty `runner_name` and break capacity-cancel triage (T-0196/T-0203).
- **Control:** `cache:false` would rebuild the toolchain on every run and is
  rejected (finding confidence Low); `fail-fast: false` is kept deliberately.
- **Design limitation:** on `pull_request` the audit job checks out PR
  content, so a PR can edit the audited workflows/config to pass its own
  audit; the fail-closed guarantee holds on push to main (trusted base).
  Job isolation (no secrets/caches/artifacts) compensates.
- **Suppression (this finding only):**
  `cache-poisoning ci.yml:46:9,121:9,171:9`,
  `concurrency-limits ci.yml:5:1`.

## (d) ci-metrics.yml: schedule + actions:read (T-0209)

- **Risk:** `.github/workflows/ci-metrics.yml` runs repository code (`scripts/ci-metrics.sh`, default branch) on a timer and holds `actions: read` to read run/job data.
- **Scenario:** a future edit adds a third-party action or PR-controlled execution to this scheduled job, or the read scope is silently widened to `actions: write` in a workflow nobody reviews PR-wise. The data itself is aggregate-only: no secrets in the report, the token is never printed.
- **Control:** explicit workflow-level permissions (`contents: read`, `actions: read`, nothing else); the only action is a SHA-pinned `actions/checkout` with `persist-credentials: false`; no cache, no artifacts, no `GITHUB_ENV`/`GITHUB_OUTPUT` writes, no `${{ }}` interpolation inside `run:`; the script is fail-closed (any non-OK verdict = exit 1 = red run). Drift is caught by the pinned zizmor auditor persona in CI: the CI `security` job audits all three workflows (`ci.yml`, `ci-retry.yml`, `ci-metrics.yml`) in one `Audit workflows` step (ci.yml:295-303).
- **Design limitation:** `GITHUB_TOKEN` cannot read the organization audit log (admin/org scope) — that check stays manual and owner-run; the workflow does not automate it.
- **Suppression:** none. No baseline entry is added for this file; findings are prevented by design. Weakening `.github/zizmor.yml` is out of scope for the 5-file change.
- **Links:** T-0209, T-0212, T-0207, T-0211.

## (e) Registry read follows a symlinked config directory (T-0023)

- **Risk:** `LoadRegistry` (`internal/paths/registry.go`) and the registry
  tier of the resolver (`internal/paths/resolve_store.go`) open
  `<config>/ticket/ticket.json` without an `Lstat` check, so a symlink at
  `<config>/ticket` redirects registry reads into another directory.
- **Scenario:** planting the symlink requires write access to the parent of
  the config directory (`~/.config`). Whoever has that access could just as
  well place a real directory with their own `ticket.json` there, so the
  symlink crosses no privilege boundary. The effect is substitution of the
  visible registry (and which store tickets resolve to, or a decoy
  registry), not code execution and not modification of the target files.
- **Control:** reading performs no mutations (`MkdirAll`, `Chmod` and file
  creation are write-path actions refused since T-0011); refusing symlinked
  reads would also break legitimate dotfiles layouts. Write is still refused
  by the `IsRealDir` gate (`ErrNotRealDir`, T-0011). The accepted read
  behaviour is pinned by `TestLoadRegistryFollowsSymlinkedConfigDir`: if read
  is ever closed, update this entry and that test together.
- **Suppression:** none (not a zizmor finding)
- **Links:** T-0011, T-0022, T-0023, review plan/plan_review/t-0011/t11-review.md

## (f) Host-tag collision in `.tmp/<host-tag>/` (T-0025)

- **Risk:** the host directory of a temporary file is named after the
  normalised `os.Hostname()` (`internal/store/tmpfile.go`, `hostTmpTag`).
  Two hosts that share a normalised hostname share one
  `<dir>/.tmp/<tag>/` directory, so each applies its own pid rules to the
  other's live temporary files: a pid that is dead on host A (and its
  file) is removed while host B is still writing it, and B's next open
  fails with ENOENT.
- **Scenario:** clones or images built from one template carry the same
  hostname (containers, VMs, golden images), hostnames that differ only in
  characters the tag normalises to `_` collide (`HOST A` and `host_a`), and
  two hosts whose hostname is unavailable both fall back to `unknown`. The
  sweep is best-effort and runs on store open without the store flock, so
  nothing serialises the two hosts against each other: the loser gets an
  error and retries, but a losing write can be lost.
- **Control:** accepted as an incremental, not a new class of risk: before
  T-0025 every host shared the flat `<dir>/` temporary namespace and applied
  the same pid rules to each other's files, so the collision surface is
  narrower now, not wider. Making the tag unique would need a cross-platform
  machine identity (machine-id is absent on Windows and macOS), and a
  deliberately unstable tag would break the deterministic layout the sweep
  and its tests depend on. Triggers for tightening: a report of a lost write
  from a shared store, or a portable machine-identity source becoming
  available.
- **Suppression:** none (not a zizmor finding)
- **Links:** T-0025, review plan/plan_review/t-0025/r1-code-review.md

## (g) `.tmp` sweep: symlink swapped in after the check (T-0025)

- **Risk:** the sweep has two windows of the same class, and a symlink
  planted in either one is followed. (1) `sweepHostTmp`
  (`internal/store/tmpclean.go`) validates `<dir>/.tmp` with `os.Lstat`
  (`requireRealDir`) and then reads it with `os.ReadDir`, which follows a
  symlink. (2) The entry types of the host directories come from that root
  listing, while `sweepHostDir` reads each host directory in a separate call
  with no second `Lstat`. The sweep then removes in the target tree the
  `.T-NNNN-<status>.<pid>-<nanos>.md.tmp` names its rules select (pid rules
  for the own-host directory, the 7-day age rule for a foreign one); through
  window (1) it also removes a foreign host directory of the target tree that
  ended up empty and the legacy flat `.T-*.md.tmp` names lying directly in
  the target root. Ticket files (`T-*.md`) are never candidates: only names
  carrying both the `.T-` prefix and the `.md.tmp` suffix are, so a foreign
  `.tmp` of another shape is left alone.
- **Scenario:** the sweep runs on store open (`sweepOrphanTmp` in
  `newStoreWithOptions`), without the store flock, so nothing serialises the
  check against the read. Planting the symlink needs write access to the
  tickets directory — the same primitive the accepted T-0078 window in
  `validArchiveDir` assumes, and whoever holds it can already corrupt
  tickets.
- **Control:** accepted as the same class as the write-side window recorded
  at `ensureTmpDir` (`internal/store/tmpfile.go`): containment, not a
  boundary against the directory's owner. Triggers for tightening: a store
  shared with writers that are not trusted with the tickets directory, or a
  sweep rewritten on `os.Root` (the precedent is
  `internal/cli/cmd_stores_migrate_backup.go`), which would close the window
  at the cost of replacing the swappable `readDir` seam the failure-path
  tests depend on.
- **Suppression:** none (not a zizmor finding)
- **Links:** T-0025, T-0078, review plan/plan_review/t-0025/r2-code-review.md

## (h) DB config file path and env-label dynamic SQL (T-0048)

- **Risk:** gosec G304 on `internal/db/config.go` and G201/G202 on `internal/db/envlabel.go` (file added in 04-label).
- **Scenario:** `--config` path is chosen by the user and opened by explicit path; `envlabel.go` builds dynamic `ALTER DATABASE ... SET` and `COMMENT ON DATABASE` SQL.
- **Control:** `LoadFile` calls `CheckConfigPerm` before reading on Unix (0600 required, errors carry no file contents or secrets); `envlabel.go` quotes the identifier via `pgx.Identifier` and restricts the label value to `PROD`/`TEST`.
- **Suppression:** gosec `-exclude-rules` entries `internal/db/config\.go$:G304` and `internal/db/envlabel\.go$:G201,G202` in `ci.yml` (not a zizmor finding).

## Audit log

| Date | zizmor | Repo commit | Vendored bundle SHA-256 | Vendored root SHA-256 | Audit result | Next review |
|------|--------|-------------|-------------------------|-----------------------|--------------|-------------|
| 2026-11-19 | v1.32.0 | 6ad2f0b (PR #36; base b56993f) | `5cf002bf…b97b25ef` | `65ca537f…2eb2b9c` | auditor: 0 visible findings, 9 ignored (baseline above); without config: 9 findings | 2027-02-17 |
| 2026-11-20 | v1.32.0 | 9289645 (base; tip at audit) + t-0209 worktree changes | `5cf002bf…b97b25ef` | `65ca537f…2eb2b9c` | auditor: 0 visible findings, 9 ignored (baseline ci.yml+ci-retry.yml; 3 workflows audited); --no-ignores: 9 findings (4 low, 5 high), none in ci-metrics.yml | 2027-02-18 |

Policy: re-audit on every zizmor version/digest bump, every workflow change,
every new privileged CI contour, or after 90 days — whichever comes first.
Procedure: [docs/ci-triage.md](ci-triage.md) §"Security audit: updating
zizmor and reviewing the baseline".
