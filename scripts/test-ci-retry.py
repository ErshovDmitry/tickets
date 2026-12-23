import json
import os
import re
import subprocess
import sys
import tempfile
from datetime import datetime, timedelta, timezone
from pathlib import Path

WORKFLOW = Path(__file__).resolve().parents[1] / ".github" / "workflows" / "ci-retry.yml"
STEP_NAME = "Guard, inspect, escalate or rerun"
RUN_INDENT = 10
RUNTIME_ENV = {"GITHUB_REPOSITORY": "o/r", "GITHUB_WORKFLOW": "CI auto-retry"}
EXPRESSIONS = {
    "github.event_name": "workflow_run",
    "github.event.workflow_run.id": "1",
    "github.event.workflow_run.name": "CI",
    "github.event.workflow_run.path": ".github/workflows/ci.yml",
    "github.event.inputs.run_id": "",
    "github.event.inputs.dry_run": "",
    "secrets.GITHUB_TOKEN": "x",
}
STUB_GH = """#!/usr/bin/env bash
printf '%s\\n' "$*" >> "$GH_CALL_LOG"
if [ "$1" = "api" ]; then
  case "$2" in
    *"/attempts/"*) cat "$GH_JOBS_JSON" ;;
    *) printf '%s\\n' "$GH_RUN_META" ;;
  esac
  exit 0
fi
[ "$1" = "run" ] && [ "$2" = "rerun" ]
"""
ENV_LINE = re.compile(r"^ +([A-Z][A-Z0-9_]*):\s*(.+?)\s*$")


def find(lines, text, start=0, stop=None):
    for index in range(start, len(lines) if stop is None else stop):
        if lines[index].strip() == text:
            return index
    raise SystemExit(f"not found in workflow: {text!r}")


def resolve(raw):
    raw = raw.strip()
    if raw.startswith("${{") and raw.endswith("}}"):
        key = raw[3:-2].strip()
        if key not in EXPRESSIONS:
            raise SystemExit(f"unmapped workflow expression: {key}")
        return EXPRESSIONS[key]
    return raw.strip('"')


def parse_env(lines, start, stop):
    env = {}
    for line in lines[start + 1:stop]:
        if not line.strip() or line.lstrip().startswith("#"):
            continue
        match = ENV_LINE.match(line)
        if not match:
            break
        env[match.group(1)] = resolve(match.group(2))
    return env


def read_step(lines):
    step = find(lines, f"- name: {STEP_NAME}")
    run = find(lines, "run: |", step)
    body = []
    for line in lines[run + 1:]:
        if line.strip() and not line.startswith(" " * RUN_INDENT):
            break
        body.append(line[RUN_INDENT:] if line.strip() else "")
    return step, run, "\n".join(body) + "\n"


def job(job_id, conclusion, wait, runner="ubuntu-latest", steps=1):
    created = datetime(2026, 1, 1, tzinfo=timezone.utc)
    completed = created + timedelta(seconds=wait)
    stamp = "%Y-%m-%dT%H:%M:%SZ"
    return {
        "id": job_id,
        "name": f"job-{job_id}",
        "html_url": f"https://github.com/o/r/actions/runs/1/job/{job_id}",
        "created_at": created.strftime(stamp),
        "completed_at": completed.strftime(stamp),
        "runner_name": runner,
        "steps": [{"name": "step"}] * steps,
        "conclusion": conclusion,
    }


def case(name, attempt, jobs, rc, contains, absent=(), **extra):
    return {
        "name": name, "attempt": attempt, "jobs": jobs, "rc": rc,
        "contains": contains, "absent": list(absent), "rerun": False, **extra,
    }


def build_cases():
    green = [job(1, "success", 60)]
    candidate = [job(42, "cancelled", 1200, runner="", steps=0)]
    failing = [job(7, "failure", 60)]
    skip = "SKIP: attempt 1 has failure/timed_out"
    return [
        case("A at-cap green run", 5, green, 0,
             ["nothing to retry"], ["::error::"]),
        case("B green run below cap", 1, green, 0,
             ["nothing to retry"], ["::error::"]),
        case("C at-cap with candidate", 5, candidate, 1,
             ["::error::attempt cap reached"]),
        case("C2 at-cap boundary with candidate", 3, candidate, 1,
             ["::error::attempt cap reached"]),
        case("G at-cap dry-run", 5, candidate, 1,
             ["::error::attempt cap reached"], ["would rerun"],
             dry_run="true"),
        case("D candidate dry-run", 1, candidate, 0,
             ["would rerun"], dry_run="true"),
        case("E candidate live rerun", 1, candidate, 0,
             ["rerun requested"], dry_run="false", rerun=True,
             rerun_call="run rerun 1 --job 42"),
        case("F real failure", 1, failing, 0, [skip]),
    ]


def run_case(root, script, base_env, case):
    case_dir = root / case["name"].split()[0]
    case_dir.mkdir()
    jobs_path = case_dir / "jobs.json"
    jobs_path.write_text(json.dumps({"total_count": len(case["jobs"]), "jobs": case["jobs"]}))
    stub = case_dir / "gh"
    stub.write_text(STUB_GH)
    stub.chmod(0o755)
    log_path = case_dir / "gh.log"
    log_path.write_text("")
    env = dict(base_env)
    env.update({
        "PATH": f"{case_dir}{os.pathsep}{os.environ['PATH']}",
        "GITHUB_STEP_SUMMARY": str(case_dir / "summary.md"),
        "GH_RUN_META": f"{case['attempt']}\thttps://github.com/o/r/actions/runs/1",
        "GH_JOBS_JSON": str(jobs_path),
        "GH_CALL_LOG": str(log_path),
    })
    if "dry_run" in case:
        env["DRY_RUN_DEFAULT"] = case["dry_run"]
    proc = subprocess.run(["bash", str(script)], env=env, capture_output=True, text=True)
    output = proc.stdout + proc.stderr
    log = log_path.read_text()
    problems = []
    if proc.returncode != case["rc"]:
        problems.append(f"exit {proc.returncode}, expected {case['rc']}")
    for needle in case["contains"]:
        if needle not in output:
            problems.append(f"missing output {needle!r}")
    for needle in case["absent"]:
        if needle in output:
            problems.append(f"unexpected output {needle!r}")
    if case["rerun"]:
        if case["rerun_call"] not in log:
            problems.append(f"gh log misses {case['rerun_call']!r}: {log!r}")
    elif "run rerun" in log:
        problems.append(f"unexpected gh rerun call: {log!r}")
    return problems


def main():
    lines = WORKFLOW.read_text().splitlines()
    step, run, body = read_step(lines)
    base_env = {**RUNTIME_ENV}
    base_env.update(parse_env(lines, find(lines, "env:"), len(lines)))
    base_env.update(parse_env(lines, find(lines, "env:", step, run), run))
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        script = root / "step.sh"
        script.write_text(body)
        syntax = subprocess.run(["bash", "-n", str(script)], capture_output=True, text=True)
        if syntax.returncode:
            print(f"[FAIL] bash -n: {syntax.stderr.strip()}")
            return 1
        cases = build_cases()
        failed = 0
        for case in cases:
            problems = run_case(root, script, base_env, case)
            if problems:
                failed += 1
                print(f"[FAIL] {case['name']}: " + "; ".join(problems))
            else:
                print(f"[ok] {case['name']}")
    if failed:
        print(f"FAIL: {failed} of {len(cases)} scenarios")
        return 1
    print(f"PASS: {len(cases)} scenarios")
    return 0


if __name__ == "__main__":
    sys.exit(main())
