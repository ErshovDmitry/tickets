"""Гейты мутационного тестирования и разбор вывода мутационных раннеров."""

from __future__ import annotations

import json
import re
import shutil
from pathlib import Path

from .core import FAIL, MISSING, OK, SKIP, Row, run, which
from .tools import cpp_build, cpp_status


def parse_cargo_mutants(out: str) -> list[str]:
    return [line.strip() for line in out.splitlines()
            if line.startswith("MISSED") or line.startswith("TIMED OUT")]


def parse_gremlins(out: str) -> list[str]:
    survived = [line.strip() for line in out.splitlines()
                if " LIVED " in line or " NOT COVERED " in line]
    for pattern in (r"Lived:\s*(\d+)", r"Not covered:\s*(\d+)"):
        match = re.search(pattern, out)
        if match and int(match.group(1)) > 0 and not survived:
            survived.append(f"{pattern.split(':')[0]}: {match.group(1)}")
    return survived


def parse_mutmut(root: Path) -> list[str]:
    rc, out = run(["mutmut", "results"], root, 300, limit=None)
    return [line.strip() for line in out.splitlines()
            if re.search(r":\s*(survived|timeout|suspicious)\s*$", line)]


def mutation_rust(root: Path) -> list[Row]:
    if not which("cargo-mutants"):
        return [Row("мутации[rust]", MISSING, "нет cargo-mutants", "cargo install cargo-mutants --locked")]
    rc, out = run(["cargo", "mutants", "--no-config", "--timeout", "120"], root, 3600, limit=None)
    survivors = parse_cargo_mutants(out)
    if rc != 0 and not survivors:
        return [Row("мутации[rust]", FAIL, f"cargo mutants rc={rc}: {out[-400:]}")]
    if survivors:
        return [Row("мутации[rust]", FAIL, f"выживших мутантов: {len(survivors)} — " + "; ".join(survivors[:5]))]
    return [Row("мутации[rust]", OK, "выживших мутантов нет")]


def mutation_go(root: Path) -> list[Row]:
    if not which("gremlins"):
        return [Row("мутации[go]", MISSING, "нет gremlins",
                    "GOTOOLCHAIN=auto GOBIN=$HOME/.local/bin go install github.com/go-gremlins/gremlins/cmd/gremlins@latest")]
    rc, out = run(["gremlins", "unleash"], root, 3600, limit=None)
    survivors = parse_gremlins(out)
    if rc != 0 and not survivors:
        return [Row("мутации[go]", FAIL, f"gremlins rc={rc}: {out[-400:]}")]
    if survivors:
        return [Row("мутации[go]", FAIL, f"не поймано тестами: {len(survivors)} — " + "; ".join(survivors[:5]))]
    return [Row("мутации[go]", OK, "выживших и непокрытых мутантов нет")]


def mutation_python(root: Path) -> list[Row]:
    if not which("mutmut"):
        return [Row("мутации[python]", MISSING, "нет mutmut", "pipx install mutmut")]
    rc, out = run(["mutmut", "run"], root, 3600)
    if rc != 0 or "source_paths" in out or "Traceback" in out:
        hint = "не заданы пути: добавь source_paths в секцию [mutmut] (pyproject.toml или setup.cfg); " if "source_paths" in out else ""
        return [Row("мутации[python]", FAIL, f"mutmut не отработал: {hint}{out[-300:]}")]
    survivors = parse_mutmut(root)
    if survivors:
        return [Row("мутации[python]", FAIL, f"выживших мутантов: {len(survivors)} — " + "; ".join(survivors[:5]))]
    return [Row("мутации[python]", OK, "выживших мутантов нет")]


def mull_tools() -> tuple[str | None, str | None]:
    rc, out = run(["clang", "--version"], Path.cwd(), 60)
    match = re.search(r"clang version (\d+)", out)
    major = match.group(1) if match else ""
    candidates = [f"mull-runner-{major}"] if major else []
    candidates.append("mull-runner")
    runner = next((name for name in candidates if which(name)), None)
    plugin = f"/usr/lib/mull-ir-frontend-{major}" if major and Path(
        f"/usr/lib/mull-ir-frontend-{major}").exists() else None
    return runner, plugin


def ctest_binaries(build: Path, root: Path) -> list[str]:
    rc, out = run(["ctest", "--test-dir", str(build), "--show-only=json-v1"], root, 300, limit=None)
    if rc != 0 or "{" not in out:
        return []
    try:
        data = json.loads(out[out.index("{"):])
    except json.JSONDecodeError:
        return []
    found: list[str] = []
    for test in data.get("tests", []):
        command = test.get("command") or []
        if command and Path(command[0]).exists() and command[0] not in found:
            found.append(command[0])
    return found


def parse_mull(out: str) -> tuple[int, int]:
    killed = len(re.findall(r"warning: Killed:", out))
    survived = len(re.findall(r"warning: Survived:", out))
    summary = re.search(r"Surviving mutants:\s*(\d+)", out)
    if summary:
        survived = max(survived, int(summary.group(1)))
    return survived, killed + survived


def run_mull_binaries(runner: str, binaries: list[str], build: Path) -> tuple[int, int, Row | None]:
    survived = total = 0
    for binary in binaries:
        rc, out = run([runner, "--reporters", "IDE", "--ide-reporter-show-killed", "--no-output",
                       "--workers", "4", "--timeout", "1000", binary], build, 3600, limit=None)
        found_survived, found_total = parse_mull(out)
        survived += found_survived
        total += found_total
        if rc != 0 and found_total == 0:
            return survived, total, Row("мутации[c/cpp]", FAIL, f"mull rc={rc}: {out[-300:]}")
    return survived, total, None


def gate_mutation_cpp(root: Path) -> Row:
    runner, plugin = mull_tools()
    if not runner:
        return Row("мутации[c/cpp]", MISSING, "нет mull-runner",
                   "rpm с github.com/mull-project/mull/releases: Mull-<ver>-rhel-amd64-*.rpm + Mull-<llvm>-<ver>-LLVM-*-rhel-amd64-*.rpm")
    flags = "-g -O0" + (f" -fpass-plugin={plugin}" if plugin else "")
    status, out, build = cpp_build(root, coverage=False, extra_cxx_flags=flags, compiler="clang++")
    if status != "ok" or build is None:
        return Row("мутации[c/cpp]", cpp_status(status), out[-300:],
                   "dnf install cmake" if status == "no-cmake" else "")
    try:
        binaries = ctest_binaries(build, root)
        if not binaries:
            return Row("мутации[c/cpp]", SKIP, "ctest не нашёл тестовых программ")
        survived, total, failure = run_mull_binaries(runner, binaries, build)
    finally:
        shutil.rmtree(build, ignore_errors=True)
    if failure is not None:
        return failure
    if survived:
        return Row("мутации[c/cpp]", FAIL, f"выживших мутантов: {survived} из {total}")
    return Row("мутации[c/cpp]", OK, f"выживших мутантов нет (проверено {total})")


def gate_mutation(root: Path, eco: list[str]) -> list[Row]:
    rows: list[Row] = []
    for kind in eco:
        if kind == "rust":
            rows.extend(mutation_rust(root))
        elif kind == "go":
            rows.extend(mutation_go(root))
        elif kind == "python":
            rows.extend(mutation_python(root))
        elif kind == "c/cpp":
            rows.append(gate_mutation_cpp(root))
    return rows
