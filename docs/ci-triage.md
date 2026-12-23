# CI triage

This procedure separates two very different cases behind a red GitHub Actions run: a capacity cancel (the platform took the job away before it ever started) and a genuine test failure. The distinction is made from attempt-level job data, not from the run status, because a run whose jobs were capacity-cancelled reports `conclusion: failure` itself. The procedure then says what to do next: rerun the failed jobs, or fix the code.

## Capacity-cancel signs

A job was cancelled by the platform, not by the test suite, when all three job-level signs are present:

- `conclusion` is `cancelled`;
- `runner_name` is empty — no runner was ever assigned;
- `len(steps)` is `0` — the job never started a single step.

The queue time (about 902 s in the field measurement of T-0196) is a reference value only, not a required sign: in the fixture data of T-0196 an infrastructure cancel has `queue = 0`.

Because the run itself ends with `conclusion: failure`, filtering by `runs?status=cancelled` is useless — the run never reports `cancelled` in the first place.

## Test-failure contrast

A real test failure looks different on every axis:

- `conclusion` is `failure`;
- `runner_name` is not empty — a runner was assigned and the job started;
- the steps are present, and the log of the failed step shows the failed assertion or the failed build.

The action here is to fix the code. Do not rerun the job: the same failure repeats.

## Historical fail-fast cascades

The 15 cancelled jobs of the historical window decompose into two groups: 6 capacity cancels (no runner assigned) and 9 fail-fast neighbours (jobs cancelled because a sibling job of the same matrix failed while `fail-fast: true` was still active, before PR #30).

After `fail-fast: false` (ci.yml, PR #30) the neighbour cancels disappeared. Since then a cancelled job is a capacity suspect only when the job-level signs are present (empty `runner_name` and zero steps).

## What to do

Rerun only the failed jobs of the affected run:

```bash
gh run rerun <run-id> --failed
```

The standard path is ci-retry.yml stage 2, and stage 2 is already enabled: PR #47, merge commit 7d99c84 from 2026-11-21, `DRY_RUN_DEFAULT="false"` (`.github/workflows/ci-retry.yml:38`). Stage 1 (dry run, report only, `DRY_RUN_DEFAULT="true"`) was completed and accepted (T-0205). On the automatic `workflow_run` event fired when CI finishes, `DRY_RUN` equals `DRY_RUN_DEFAULT`, i.e. `"false"`, so capacity-cancelled jobs are really rerun (`gh run rerun --job`, guarded by the strict `[ "$DRY_RUN" = "false" ]` check, ci-retry.yml:235). A manual `workflow_dispatch` run is a dry-run report by default (input `dry_run`, `default: true`, ci-retry.yml:25-28) and mutates nothing; a live rerun happens only when `dry_run=false` is passed explicitly (ci-retry.yml:87). Real failures are never retried: if any job of the attempt has conclusion `failure` or `timed_out`, the whole attempt is skipped (ci-retry.yml:148-158), and a job counts as a capacity cancellation only when it has `conclusion=cancelled`, an empty `runner_name`, zero steps and a queue wait of at least 870 s (ci-retry.yml:165-172). Only the `CI` workflow (`.github/workflows/ci.yml`) is processed — any other workflow is skipped (ci-retry.yml:111-113) — and at `attempt >= 3` (`MAX_RUN_ATTEMPTS`) the workflow escalates with an error and exit 1, in dry-run mode too, but only while capacity candidates are pending (`candidates > 0`) (ci-retry.yml:199-219); an attempt with zero candidates reports `nothing to retry` and exits 0 whatever its attempt number, cap included (ci-retry.yml:191-198, T-0037).

## Weekly procedure

Run the metrics script once a week:

```bash
bash scripts/ci-metrics.sh --days 30 --cache ~/.cache/ticket-ci-metrics
```

The output consists of the following blocks:

- queue percentiles `p50`/`p95`/`max` per operating system over the last 30 days;
- a separate macOS block over the last 14 days (`p95` and job count) — the macOS queue is the slowest one and the alarm threshold is tied to it;
- the cancelled jobs summary: infrastructure cancels (`runner_name` empty, zero steps) versus the other cancels;
- the rerun share: PR runs with a rerun as a percentage of all PR runs in the window;
- the verdict: `OK`, `ALARM`, `INCOMPLETE`, `NO_DATA` or `ERROR`, each with its own marker.

`INCOMPLETE` means the data is incomplete (pagination, see T-0204), `NO_DATA` means there were zero jobs in the window.

Exit codes: `0` — only `OK`; `1` — `ALARM`, `INCOMPLETE`, `NO_DATA` or `ERROR`; `2` — bad arguments.

On `ALARM`: open a ticket, and consider the rerun policy and a self-hosted runner.

Data mechanics: job data is taken per attempt only, via `/actions/runs/<id>/attempts/<n>/jobs`; queue time is `started_at − created_at`, jobs with `started_at < created_at` (reused jobs) are excluded; the raw cache lives outside the repository.

## Alarm thresholds

The thresholds are the advisor decision of ticket T-0203:

> ≥3 infrastructure-cancels OR >10% of PR runs with rerun over 30 days OR p95 macOS > 15 min with ≥30 jobs over 14 days

The script keeps them as named constants: CANCEL_MIN=3, RERUN_PCT=10, MACOS_P95_MAX_SEC=900, MACOS_MIN_JOBS=30, MACOS_DAYS=14. Every constant can be overridden by a flag.

## Scheduling and cron honesty

CI metrics run on a schedule: `.github/workflows/ci-metrics.yml` fires every Monday at 03:00 UTC (cron `0 3 * * 1`) and calls the same script with `--days 30`; the report lands in the job summary of the run. The notification channel is GitHub's own default for a failed run — the red-run email (delivery of that email depends on the repository owner's GitHub notification settings, Settings → Notifications); there is no Telegram/Gotify/webhook integration, no `issues: write`, and no webhook secret exists. An ALARM is not wrapped into a green run: the script exits 1 and the run is red on purpose (T-0209; accepted risk — registry entry (d)). Repository default workflow permissions are read-only (T-0211), so the workflow declares `contents: read` and `actions: read` explicitly. A schedule event fires only from the default branch, may be delayed at the top of the hour, and scheduled workflows are disabled after 60 days without repository activity. The first scheduled run is expected to be red: infrastructure-cancels are above the alarm threshold (T-0203 constants are unchanged). The manual run stays available and follows this procedure:

```bash
bash scripts/ci-metrics.sh --days 30 --cache ~/.cache/ticket-ci-metrics
```

## Stage-2 caveat

Ci-retry stage 2 is already enabled (PR #47), so the `rerun%` metric already counts the automatic reruns, not only the manual ones. The script prints this caveat in its output.

## Security audit: updating zizmor and reviewing the baseline

The `security` job in `.github/workflows/ci.yml` audits all three workflows with
a pinned zizmor. A red Security audit run means a NEW finding (anything in
the documented baseline is ignored and stays green). Triage procedure:

1. **Version decision.** Read the upstream changelog/release notes for the
   new zizmor version. The bump is a separate, deliberate commit — never
   bundled with other changes.
2. **Fetch the asset.** Download the release asset by its exact URL and
   compare `sha256sum` output with the `digest` field from
   `gh api repos/zizmorcore/zizmor/releases/latest` (or the release page).
3. **Attestation.** Confirm the release carries a Sigstore attestation from
   the `release-binaries.yml` workflow:
   `gh attestation verify <asset> --repo zizmorcore/zizmor`.
4. **Vendor (offline path, LOCK).** Update the vendored files
   `.github/zizmor/bundle.json` and `.github/zizmor/trusted_root.jsonl`
   under a wiki lock. Pick the attestation bundle BY PREDICATE — the entry
   with `SLSA provenance/v1` (e.g. `gh api
   repos/zizmorcore/zizmor/attestations/<digest>`), not by array index;
   fetch the trusted root with `gh attestation trusted-root`. Then verify
   OFFLINE with credentials isolated (empty config dir, tokens unset):
   `env -u GH_TOKEN -u GITHUB_TOKEN GH_CONFIG_DIR=<empty>
   gh attestation verify <asset> --bundle .github/zizmor/bundle.json
   --custom-trusted-root .github/zizmor/trusted_root.jsonl
   --repo zizmorcore/zizmor
   --signer-workflow zizmorcore/zizmor/.github/workflows/release-binaries.yml
   --source-ref refs/tags/vX.Y.Z`.
   Expect exit 0 for the genuine asset, 1 for a tampered one, 1 for a
   bundle from a different signer — probe all three.
5. **Baseline BEFORE.** Run the audit on all three workflows with the CURRENT
   config and record the numbers (`ZIZMOR_CONFIG=.github/zizmor.yml
   ./zizmor --persona auditor --offline .github/workflows/ci.yml
   .github/workflows/ci-retry.yml
   .github/workflows/ci-metrics.yml`, plus a no-config run).
6. **Pin in one commit.** Update the asset URL + SHA-256 in `ci.yml`, the
   vendored file hashes in `ci.yml`, the ignores (re-measured positions —
   never copied) in `.github/zizmor.yml`, and the audit-log row in
   `docs/security-accepted-risks.md` (+ RU mirror) — as ONE commit.
7. **AFTER.** Re-run the audit: expect "No findings to report" with the
   ignored count equal to the baseline size, exit 0, and a green Security
   audit job in CI. Put the before/after numbers in the report.

The accepted-risks registry (`docs/security-accepted-risks.md`) defines
which findings may stay in the baseline and when the next review is due
(any version/digest bump, any workflow change, any new privileged CI
contour, or 90 days — whichever comes first).

## Local home note

The tracked canonical home of this procedure is this document pair: `docs/ci-triage.md` (EN) and `docs/ru/ci-triage.md` (RU). The wave adds a pointer section into the local, gitignored `AGENTS_ARCHITECTURE.md` (live tree) that references `docs/ci-triage.md` — the full text is not duplicated there.
