"""Гейты CRAP: сложность функций против покрытия тестами."""

from __future__ import annotations

import json
import re
import shutil
import tempfile
from pathlib import Path

from .core import (
    CRAP_LIMIT,
    FAIL,
    MISSING,
    OK,
    SKIP,
    WARN,
    Row,
    crap,
    pick,
    run,
    venv_python,
    which,
)
from .gates import LizardRow, lizard_functions
from .tools import cpp_build, cpp_status


def coverage_command(root: Path) -> list[str] | None:
    if which("coverage"):
        return ["coverage"]
    python = venv_python("pytest")
    if python and run([python, "-c", "import coverage"], root, 120)[0] == 0:
        return [python, "-m", "coverage"]
    return None


def python_coverage_report(root: Path, coverage_cmd: list[str]) -> tuple[dict | None, str]:
    with tempfile.TemporaryDirectory() as tmp:
        data = Path(tmp) / "cov.json"
        rc, out = run([*coverage_cmd, "run", "-m", "pytest", "-q"], root, limit=None)
        if rc != 0:
            return None, f"тесты не прошли: {out[-300:]}"
        rc, out = run([*coverage_cmd, "json", "-o", str(data)], root, 300)
        if rc != 0 or not data.exists():
            return None, f"coverage json rc={rc}: {out[-300:]}"
        return json.loads(data.read_text(encoding="utf-8")), ""


def python_crap_bad(report: dict, complexities: dict, root: Path) -> tuple[list[str], int]:
    bad = []
    checked = 0
    for path, blocks in complexities.items():
        key = pick(report.get("files", {}), path, root)
        cover = report.get("files", {}).get(key, {}) if key else {}
        executed = set(cover.get("executed_lines", []))
        missing = set(cover.get("missing_lines", []))
        for block in blocks:
            start, end = block.get("lineno", 0), block.get("endline", 0)
            total = {n for n in executed | missing if start <= n <= end}
            if not total:
                continue
            checked += 1
            value = crap(block.get("complexity", 1), len(executed & total) / len(total))
            if value > CRAP_LIMIT:
                bad.append(f"{path}:{start} {block.get('name')} CRAP={value:.0f}")
    return bad, checked


def gate_crap_python(root: Path, files: list[Path]) -> Row:
    if not which("radon"):
        return Row("CRAP[python]", MISSING, "нет radon", "pipx install radon")
    coverage_cmd = coverage_command(root)
    if coverage_cmd is None:
        return Row("CRAP[python]", MISSING, "нет coverage.py", "pipx inject pytest coverage")
    report, error = python_coverage_report(root, coverage_cmd)
    if report is None:
        return Row("CRAP[python]", FAIL, error)
    rc, out = run(["radon", "cc", "--json", *[str(p) for p in files]], root, 300, limit=None)
    if rc != 0:
        return Row("CRAP[python]", FAIL, f"radon rc={rc}: {out[-300:]}")
    bad, checked = python_crap_bad(report, json.loads(out), root)
    if bad:
        return Row("CRAP[python]", FAIL, f"выше {CRAP_LIMIT:.0f}: " + "; ".join(bad[:10]))
    return Row("CRAP[python]", OK, f"функций проверено: {checked}")


def go_cover_blocks(root: Path) -> tuple[dict[str, list[tuple[int, int, int, int]]] | None, str]:
    with tempfile.TemporaryDirectory() as tmp:
        profile = Path(tmp) / "cover.out"
        rc, out = run(["go", "test", "-coverprofile", str(profile), "./..."], root)
        if rc != 0:
            return None, f"go test rc={rc}: {out[-300:]}"
        blocks: dict[str, list[tuple[int, int, int, int]]] = {}
        for line in profile.read_text(encoding="utf-8").splitlines()[1:]:
            match = re.match(r"^(.+):(\d+)\.\d+,(\d+)\.\d+ (\d+) (\d+)$", line)
            if not match:
                continue
            name, start, end, stmts, count = match.groups()
            blocks.setdefault(name, []).append((int(start), int(end), int(stmts), int(count)))
    return blocks, ""


def go_crap_bad(blocks: dict, lrows: list[LizardRow], root: Path) -> tuple[list[str], int]:
    bad = []
    checked = 0
    for path, start, end, ccn, _, _ in lrows:
        key = pick(blocks, path, root)
        inside = [b for b in blocks.get(key, []) if start <= b[0] and b[1] <= end] if key else []
        if not inside:
            continue
        total = sum(b[2] for b in inside)
        if total == 0:
            # WHY: функция без покрываемых операторов (все блоки numStmts==0) несравнима: деление на 0 (T-0007).
            continue
        covered = sum(b[2] for b in inside if b[3] > 0)
        checked += 1
        value = crap(ccn, covered / total)
        if value > CRAP_LIMIT:
            bad.append(f"{key}:{start} CRAP={value:.0f} CCN={ccn}")
    return bad, checked


def crap_row(gate: str, bad: list[str], checked: int, lrows: list[LizardRow], files: list[Path]) -> Row:
    if bad:
        return Row(gate, FAIL, f"выше {CRAP_LIMIT:.0f}: " + "; ".join(bad[:10]))
    if checked == 0 and files:
        return Row(gate, WARN, f"CRAP не посчитан: 0 функций с покрытием (функций lizard: {len(lrows)}, файлов: {len(files)})")
    return Row(gate, OK, f"функций проверено: {checked}")


def lizard_rows_or_row(gate: str, root: Path, files: list[Path]) -> tuple[list[LizardRow], Row | None]:
    lrc, lrows, lout = lizard_functions(root, files)
    if lrc != 0:
        return [], Row(gate, MISSING, f"lizard rc={lrc}: {lout.strip()[-200:]}", "pipx install lizard")
    return lrows, None


def gate_crap_go(root: Path, files: list[Path]) -> Row:
    if not which("go"):
        return Row("CRAP[go]", MISSING, "нет go", "dnf install golang")
    blocks, error = go_cover_blocks(root)
    if blocks is None:
        return Row("CRAP[go]", FAIL, error)
    lrows, failure = lizard_rows_or_row("CRAP[go]", root, files)
    if failure is not None:
        return failure
    bad, checked = go_crap_bad(blocks, lrows, root)
    return crap_row("CRAP[go]", bad, checked, lrows, files)


def parse_lcov(path: Path) -> dict[str, dict[int, int]]:
    data: dict[str, dict[int, int]] = {}
    current = None
    for line in path.read_text(encoding="utf-8", errors="replace").splitlines():
        if line.startswith("SF:"):
            current = line[3:].strip()
            data.setdefault(current, {})
        elif line.startswith("DA:") and current:
            parts = line[3:].split(",")
            if len(parts) >= 2 and parts[0].isdigit() and parts[1].isdigit():
                data[current][int(parts[0])] = int(parts[1])
    return data


def lcov_crap_bad(data: dict, lrows: list[LizardRow], root: Path) -> tuple[list[str], int]:
    bad = []
    checked = 0
    for path, start, end, ccn, _, _ in lrows:
        key = pick(data, path, root)
        lines = data.get(key, {}) if key else {}
        inside = {n: count for n, count in lines.items() if start <= n <= end}
        if not inside:
            continue
        checked += 1
        covered = sum(1 for count in inside.values() if count > 0)
        value = crap(ccn, covered / len(inside))
        if value > CRAP_LIMIT:
            bad.append(f"{key}:{start} CRAP={value:.0f} CCN={ccn}")
    return bad, checked


def gate_crap_rust(root: Path, files: list[Path]) -> Row:
    if not which("cargo-llvm-cov"):
        return Row("CRAP[rust]", MISSING, "нет cargo-llvm-cov", "cargo install cargo-llvm-cov --locked")
    with tempfile.TemporaryDirectory() as tmp:
        lcov = Path(tmp) / "cov.lcov"
        rc, out = run(["cargo", "llvm-cov", "--lcov", "--output-path", str(lcov)], root, 1800)
        if rc != 0 or not lcov.exists():
            return Row("CRAP[rust]", FAIL, f"cargo llvm-cov rc={rc}: {out[-300:]}")
        data = parse_lcov(lcov)
    lrows, failure = lizard_rows_or_row("CRAP[rust]", root, files)
    if failure is not None:
        return failure
    bad, checked = lcov_crap_bad(data, lrows, root)
    return crap_row("CRAP[rust]", bad, checked, lrows, files)


def cpp_lcov_data(root: Path) -> tuple[dict | None, Row | None]:
    status, out, path = cpp_build(root, coverage=True)
    if status != "ok":
        return None, Row("CRAP[c/cpp]", cpp_status(status), out[-300:],
                         "dnf install cmake" if status == "no-cmake" else "")
    try:
        rc, out = run(["ctest", "--test-dir", str(path), "--output-on-failure"], root, 1800)
        if rc != 0:
            return None, Row("CRAP[c/cpp]", FAIL, f"тесты не прошли: {out[-300:]}")
        lcov = path / "cov.lcov"
        rc, out = run(["lcov", "--capture", "--directory", str(path), "--output-file", str(lcov)], root, 600)
        if rc != 0 or not lcov.exists():
            return None, Row("CRAP[c/cpp]", FAIL, f"lcov rc={rc}: {out[-300:]}")
        return parse_lcov(lcov), None
    finally:
        shutil.rmtree(path, ignore_errors=True)


def gate_crap_cpp(root: Path, files: list[Path]) -> Row:
    if not which("lcov"):
        return Row("CRAP[c/cpp]", MISSING, "нет lcov", "dnf install lcov")
    data, failure = cpp_lcov_data(root)
    if failure is not None:
        return failure
    lrows, failure = lizard_rows_or_row("CRAP[c/cpp]", root, files)
    if failure is not None:
        return failure
    bad, checked = lcov_crap_bad(data, lrows, root)
    return crap_row("CRAP[c/cpp]", bad, checked, lrows, files)


def gate_crap(root: Path, eco: list[str], files: list[Path]) -> list[Row]:
    rows = []
    for kind in eco:
        if kind == "python":
            rows.append(gate_crap_python(root, files))
        elif kind == "go":
            rows.append(gate_crap_go(root, files))
        elif kind == "rust":
            rows.append(gate_crap_rust(root, files))
        elif kind == "c/cpp":
            rows.append(gate_crap_cpp(root, files))
        elif kind == "bash":
            # WHY: у shell нет инструмента покрытия — CRAP для .sh/.bash не применим.
            rows.append(Row("CRAP[bash]", SKIP, "shell: покрытие и CRAP не применимы"))
    return rows
