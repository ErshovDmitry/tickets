"""Константы и общие утилиты гейтов правил кода."""

from __future__ import annotations

import re
import shutil
import subprocess
from dataclasses import dataclass
from pathlib import Path

BASH_EXT = {".sh", ".bash"}
CODE_EXT = {".py", ".rs", ".go", ".c", ".h", ".cpp", ".hpp", ".cc", ".js", ".ts", *BASH_EXT}
SKIP_DIRS = {
    ".git", "target", "node_modules", "vendor", "build", "dist", ".venv", "venv",
    "__pycache__", ".mypy_cache", ".pytest_cache", ".tox", "third_party", "mutants",
}
HASH_COMMENT = {".py", *BASH_EXT}
SLASH_COMMENT = {".rs", ".go", ".c", ".h", ".cpp", ".hpp", ".cc", ".js", ".ts"}
FILE_WARN_LINES = 300
FILE_FAIL_LINES = 400
# WHY: для shell-скриптов проекта владелец 2026-12-13 поднял порог до 1000 строк.
BASH_FILE_WARN_LINES = 200
BASH_FILE_FAIL_LINES = 1000
FUNC_WARN_LINES = 50
FUNC_FAIL_LINES = 80
CCN_WARN = 15
CCN_FAIL = 25
CRAP_LIMIT = 30.0
ALLOWED_COMMENT = re.compile(r"^(WHY:|TODO\b.*(T-\d+|волн|wave))", re.IGNORECASE)
# WHY: владелец 2026-12-23 разрешил не проверять WHY: у исторических evidence-скриптов.
COMMENT_SKIP_PREFIX = ("docs", "evidence")
# WHY: правило «комментарий — только WHY:/TODO» действует для нового кода профиля dev, а не для этого репозитория:
# он на Go, где экспортные сущности документируются док-комментариями (более 10 тысяч срабатываний гейта на
# 2026-12-24, T-0006); гейт отключён решением владельца (T-0006, волна C). Возврат: COMMENTS_GATE = True.
COMMENTS_GATE = False
# WHY: хэш всей строки источника — любая правка строки снова включает проверку.
SECRET_LINE_ALLOW: dict[str, str] = {}

OK, WARN, FAIL, SKIP, MISSING = "ok", "warn", "fail", "skip", "не проверено"


@dataclass
class Row:
    gate: str
    status: str
    detail: str
    install: str = ""


def which(name: str) -> bool:
    return shutil.which(name) is not None


def tool_missing(name: str) -> str | None:
    path = shutil.which(name)
    if not path:
        return f"нет {name}"
    rc, out = run([path, "--version"], Path.cwd(), 30)
    if rc != 0:
        return f"{name} не запускается (rc={rc}): {out.strip()[-160:] or 'пустой вывод'}"
    return None


def run(cmd: list[str], cwd: Path, timeout: int = 900, limit: int | None = 4000) -> tuple[int, str]:
    # WHY: обрезка нужна для детали Row; разбор вывода (git, lizard, coverage, radon, ctest JSON, cargo mutants, gremlins, mull, mutmut results) просит limit=None.
    try:
        proc = subprocess.run(cmd, cwd=cwd, capture_output=True, text=True, timeout=timeout)
    except subprocess.TimeoutExpired:
        return 124, f"таймаут {timeout}s: {' '.join(cmd)}"
    except FileNotFoundError:
        return 127, f"нет команды: {cmd[0]}"
    output = proc.stdout + proc.stderr
    return proc.returncode, output if limit is None else output[-limit:]


def iter_code(root: Path) -> list[Path]:
    files = []
    for path in root.rglob("*"):
        if path.suffix not in CODE_EXT or not path.is_file():
            continue
        if any(part in SKIP_DIRS for part in path.relative_to(root).parts):
            continue
        files.append(path)
    return sorted(files)


def changed_files(root: Path, base: str | None = None) -> tuple[int, list[Path], str]:
    commands = []
    if base:
        commands.append(["git", "diff", "--name-only", f"{base}...HEAD"])
    commands.append(["git", "diff", "--name-only", "HEAD"])
    commands.append(["git", "ls-files", "--others", "--exclude-standard"])
    outputs = []
    for cmd in commands:
        rc, out = run(cmd, root, 120, limit=None)
        if rc != 0:
            return rc, [], out[-300:]
        outputs.append(out)
    names = {line.strip() for line in "\n".join(outputs).splitlines() if line.strip()}
    files = sorted(p for p in (root / n for n in names) if p.is_file() and p.suffix in CODE_EXT)
    return 0, files, ""


def detect(root: Path) -> list[str]:
    eco = []
    if (root / "Cargo.toml").exists():
        eco.append("rust")
    if (root / "go.mod").exists():
        eco.append("go")
    if any((root / n).exists() for n in ("pyproject.toml", "setup.py", "requirements.txt", "tox.ini")):
        eco.append("python")
    if (root / "CMakeLists.txt").exists() or (root / "Makefile").exists():
        if any(p.suffix in {".c", ".cpp", ".cc", ".h", ".hpp"} for p in iter_code(root)):
            eco.append("c/cpp")
    if (root / "package.json").exists():
        eco.append("js")
    if any(p.suffix in BASH_EXT for p in iter_code(root)):
        eco.append("bash")
    return eco


def pick(mapping: dict, path: str, root: Path) -> str | None:
    """Ключ отчёта для файла: пути в отчётах разные (абсолютные, относительные, с префиксом модуля)."""
    candidate = Path(path)
    rel = str(candidate.relative_to(root)) if candidate.is_absolute() and root in candidate.parents else str(candidate)
    for key in mapping:
        if key in {path, str(candidate.resolve()), rel}:
            return key
    for key in mapping:
        if key.endswith("/" + rel) or path.endswith("/" + key):
            return key
    return None


def crap(ccn: int, coverage: float) -> float:
    return ccn * ccn * (1 - coverage) ** 3 + ccn


def venv_python(binary: str) -> str | None:
    """Интерпретатор venv, из которого запущен бинарь (pipx ставит инструменты в изолированные venv)."""
    path = shutil.which(binary)
    if not path:
        return None
    try:
        first = Path(path).read_text(encoding="utf-8", errors="replace").splitlines()[0]
    except OSError:
        return None
    first = first[2:].strip().split()
    return first[0] if first else None
