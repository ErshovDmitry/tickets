"""Статические гейты: размер файлов, функции, комментарии, секреты, границы модулей."""

from __future__ import annotations

import csv
import hashlib
import io
import json
import re
import tempfile
from pathlib import Path

from .core import (
    ALLOWED_COMMENT,
    BASH_EXT,
    BASH_FILE_FAIL_LINES,
    BASH_FILE_WARN_LINES,
    CCN_FAIL,
    CCN_WARN,
    CODE_EXT,
    COMMENT_SKIP_PREFIX,
    COMMENTS_GATE,
    FAIL,
    FILE_FAIL_LINES,
    FILE_WARN_LINES,
    FUNC_FAIL_LINES,
    FUNC_WARN_LINES,
    HASH_COMMENT,
    MISSING,
    OK,
    SECRET_LINE_ALLOW,
    SKIP,
    SKIP_DIRS,
    SLASH_COMMENT,
    WARN,
    Row,
    run,
    tool_missing,
    which,
)

LizardRow = tuple[str, int, int, int, int, int]


def gate_size(root: Path, files: list[Path]) -> Row:
    warn, bad = [], []
    for path in files:
        lines = len(path.read_text(encoding="utf-8", errors="replace").splitlines())
        if path.suffix in BASH_EXT:
            warn_limit, fail_limit = BASH_FILE_WARN_LINES, BASH_FILE_FAIL_LINES
        else:
            warn_limit, fail_limit = FILE_WARN_LINES, FILE_FAIL_LINES
        if lines > fail_limit:
            bad.append(f"{path.relative_to(root)}: {lines} строк (порог {fail_limit})")
        elif lines > warn_limit:
            warn.append(f"{path.relative_to(root)}: {lines} строк (порог {warn_limit})")
    if bad:
        return Row("размер файлов", FAIL, "длиннее своего порога: " + "; ".join(bad[:10]))
    if warn:
        return Row("размер файлов", WARN, "длиннее порога warn: " + "; ".join(warn[:10]))
    return Row("размер файлов", OK, f"файлов проверено: {len(files)}")


def comment_body_line(line: str, ext: str, in_cblock: bool) -> tuple[str | None, bool]:
    if ext in HASH_COMMENT:
        if not line.startswith("#") or line.startswith("#!"):
            return None, False
        return line.lstrip("#").strip(), False
    if ext not in SLASH_COMMENT:
        return None, False
    if in_cblock or line.startswith("/*") or line.startswith("//"):
        if in_cblock or line.startswith("/*"):
            body = line.lstrip("/*").strip() if line.startswith("/*") else line.lstrip("/*").lstrip("*").strip()
            nxt = "*/" not in line
        else:
            body = line.lstrip("/").strip()
            nxt = False
        if body.startswith("!"):
            body = body[1:].strip()
        return body, nxt
    return None, False


def is_linter_directive(body: str, ext: str) -> bool:
    return body.startswith("go:") or (ext in HASH_COMMENT and re.match(r"^shellcheck(\s|$)", body) is not None)


# WHY: продолжения строк допустимы только внутри абзаца, начатого с WHY:/TODO-ссылки (ревьюер проекта, T-0834).
def comment_violations(path: Path) -> list[tuple[int, str]]:
    ext = path.suffix
    found: list[tuple[int, str]] = []
    in_cblock = False
    why_block = False
    for num, raw in enumerate(path.read_text(encoding="utf-8", errors="replace").splitlines(), 1):
        body, in_cblock = comment_body_line(raw.strip(), ext, in_cblock)
        if body is None:
            why_block = False
            continue
        if is_linter_directive(body, ext) or not body:
            continue
        if ALLOWED_COMMENT.match(body):
            why_block = True
            continue
        if why_block:
            continue
        found.append((num, raw.strip()[:120]))
    return found


def gate_comments(root: Path, files: list[Path]) -> Row:
    if not COMMENTS_GATE:
        return Row("комментарии", SKIP, "гейт отключён (T-0006): Why-правило не стандарт Go-репозитория")
    comment_files = [
        path for path in files
        if tuple(path.relative_to(root).parts[:2]) != COMMENT_SKIP_PREFIX
    ]
    skipped = len(files) - len(comment_files)
    tail = f" (исключено docs/evidence: {skipped})" if skipped else ""
    bad = []
    for path in comment_files:
        for num, text in comment_violations(path):
            bad.append(f"{path.relative_to(root)}:{num}: {text}")
    if bad:
        detail = f"без WHY:/TODO-ссылки ({len(bad)}): " + "; ".join(bad[:10])
        return Row("комментарии", FAIL, detail + tail)
    return Row("комментарии", OK, f"файлов проверено: {len(comment_files)}" + tail)


def lizard_functions(root: Path, files: list[Path]) -> tuple[int, list[LizardRow], str]:
    rc, out = run(["lizard", "--csv", *[str(p) for p in files]], root, 600, limit=None)
    if rc != 0:
        return rc, [], out
    rows = []
    for row in csv.reader(io.StringIO(out)):
        if len(row) < 11:
            continue
        try:
            rows.append((row[6], int(row[9]), int(row[10]), int(row[1]), int(row[4]), int(row[0])))
        except ValueError:
            continue
    return 0, rows, out


def function_items(root: Path, functions: list[LizardRow]) -> tuple[list[str], list[str]]:
    warn, bad = [], []
    for path, start, end, ccn, length, _ in functions:
        candidate = Path(path)
        rel = candidate.relative_to(root) if candidate.is_absolute() and root in candidate.parents else candidate
        item = f"{rel}:{start}-{end} CCN={ccn} длина={length}"
        if length > FUNC_FAIL_LINES or ccn > CCN_FAIL:
            bad.append(item)
        elif length > FUNC_WARN_LINES or ccn > CCN_WARN:
            warn.append(item)
    return warn, bad


def gate_functions(root: Path, files: list[Path]) -> Row:
    # WHY: lizard не разбирает shell — .sh/.bash исключаем, чтобы не получать мусор и не падать.
    files = [p for p in files if p.suffix not in BASH_EXT]
    if not files:
        return Row("функции", SKIP, "только .sh/.bash: lizard не анализирует shell")
    reason = tool_missing("lizard")
    if reason:
        return Row("функции", MISSING, reason, "pipx install lizard")
    rc, functions, out = lizard_functions(root, files)
    if rc != 0:
        return Row("функции", MISSING, f"lizard rc={rc}: {out.strip()[-200:]}", "pipx install lizard")
    warn, bad = function_items(root, functions)
    if bad:
        return Row("функции", FAIL, f"функций проверено: {len(functions)}; длина>{FUNC_FAIL_LINES} или CCN>{CCN_FAIL}: " + "; ".join(bad[:10]))
    if warn:
        return Row("функции", WARN, f"функций проверено: {len(functions)}; длина>{FUNC_WARN_LINES} или CCN>{CCN_WARN}: " + "; ".join(warn[:10]))
    if not functions:
        return Row("функции", WARN, f"lizard вернул 0 функций на непустых файлах ({len(files)}); проверить разбор lizard")
    return Row("функции", OK, f"функций проверено: {len(functions)}")


def allowed_secret_digest(root: Path, item: dict) -> bool:
    file_name = str(item.get("File", ""))
    start_line = item.get("StartLine")
    if not file_name or not isinstance(start_line, int) or start_line < 1:
        return False
    path = Path(file_name)
    if not path.is_absolute():
        path = root / path
    try:
        line = path.read_text(encoding="utf-8").splitlines()[start_line - 1]
    except (OSError, UnicodeError, IndexError):
        return False
    return hashlib.sha256(line.encode("utf-8")).hexdigest() in SECRET_LINE_ALLOW


def read_gitleaks_report(root: Path) -> tuple[list | None, Row | None]:
    with tempfile.TemporaryDirectory() as tmp:
        report = Path(tmp) / "leaks.json"
        rc, out = run(["gitleaks", "detect", "--no-git", "--no-banner", "--redact", "--report-format", "json",
                       "--report-path", str(report), "--exit-code", "0"], root, 600)
        if not report.exists():
            return None, Row("секреты", FAIL, f"gitleaks rc={rc}: {out[-300:]}")
        try:
            raw = json.loads(report.read_text(encoding="utf-8") or "[]")
        except json.JSONDecodeError as exc:
            return None, Row("секреты", FAIL, f"отчёт gitleaks не читается: {exc}")
    return raw, None


def code_leaks(raw: list) -> list:
    return [
        item for item in raw
        if Path(item.get("File", "")).suffix in CODE_EXT
        and not any(part in SKIP_DIRS for part in Path(item.get("File", "")).parts)
    ]


def split_allowed_leaks(root: Path, leaks: list) -> tuple[list, int]:
    kept = []
    allowed = 0
    for item in leaks:
        if allowed_secret_digest(root, item):
            allowed += 1
        else:
            kept.append(item)
    return kept, allowed


def gate_secrets(root: Path) -> Row:
    if not which("gitleaks"):
        return Row("секреты", MISSING, "нет gitleaks",
                   "скачать релиз gitleaks в ~/.local/bin (github.com/gitleaks/gitleaks/releases)")
    raw, failure = read_gitleaks_report(root)
    if failure is not None:
        return failure
    leaks = code_leaks(raw)
    skipped = len(raw) - len(leaks)
    leaks, allowed = split_allowed_leaks(root, leaks)
    allow_tail = f" (по sha256 строки исключено false-positive: {allowed})" if allowed else ""
    if leaks:
        head = "; ".join(f"{item.get('File')}:{item.get('StartLine')} {item.get('RuleID')}" for item in leaks[:8])
        return Row("секреты", FAIL, f"находок: {len(leaks)} — {head}" + allow_tail)
    return Row("секреты", OK, "утечек не найдено"
               + (f" (вне кода пропущено: {skipped})" if skipped else "") + allow_tail)


def gate_arch(root: Path, eco: list[str]) -> Row:
    if "python" not in eco:
        return Row("границы", SKIP, "для этого стека нет конфига границ")
    pyproject = root / "pyproject.toml"
    configured = (root / ".importlinter").exists() or (
        pyproject.exists() and "importlinter" in pyproject.read_text(encoding="utf-8", errors="replace")
    )
    if not configured:
        return Row("границы", SKIP, "границы модулей не заданы (нет конфига import-linter)")
    if not which("lint-imports"):
        return Row("границы", MISSING, "нет import-linter", "pipx install import-linter")
    rc, out = run(["lint-imports"], root, 600)
    if rc == 0:
        return Row("границы", OK, "import-linter: нарушений нет")
    return Row("границы", FAIL, out[-400:])
