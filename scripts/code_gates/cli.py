"""Точка входа: разбор аргументов, запуск гейтов и печать отчёта."""

from __future__ import annotations

import argparse
from pathlib import Path

from .core import FAIL, MISSING, SKIP, WARN, Row, changed_files, detect, iter_code
from .crap import gate_crap
from .gates import gate_arch, gate_comments, gate_functions, gate_secrets, gate_size
from .mutation import gate_mutation
from .tools import gate_lint, gate_tests


def parse_args(argv: list[str] | None = None) -> argparse.Namespace:
    parser = argparse.ArgumentParser(description="гейты правил кода")
    parser.add_argument("--dir", default=".", help="корень проекта")
    parser.add_argument("--diff", action="store_true", help="статические гейты только по изменённым файлам")
    parser.add_argument("--base", help="сравнивать изменённые файлы с базовой ревизией (для --diff)")
    parser.add_argument("--no-tests", action="store_true", help="не запускать тесты")
    parser.add_argument("--mutation", action="store_true", help="запустить мутационные тесты")
    args = parser.parse_args(argv)
    if args.base and not args.diff:
        parser.error("--base требует --diff")
    return args


def diff_files(root: Path, base: str | None) -> tuple[list[Path], Row | None]:
    git_rc, files, git_out = changed_files(root, base=base)
    if git_rc == 0:
        return files, None
    git_err = next((ln for ln in git_out.splitlines() if "fatal:" in ln or "error:" in ln), "не git-репозиторий")
    row = Row("git diff", MISSING, f"git не отработал (rc={git_rc}): {git_err.strip()}",
              "запустить в git-репозитории или без --diff")
    return [], row


def collect_rows(args: argparse.Namespace, root: Path) -> tuple[list[Row], list[Path], list[str]]:
    eco = detect(root)
    rows: list[Row] = []
    failure: Row | None = None
    if args.diff:
        files, failure = diff_files(root, args.base)
        if failure is not None:
            rows.append(failure)
    else:
        files = iter_code(root)
    if args.diff and failure is None and not files:
        print("изменённых файлов нет — статические гейты пропущены")
    if files:
        rows.append(gate_size(root, files))
        rows.append(gate_functions(root, files))
        rows.append(gate_comments(root, files))
    rows.append(gate_secrets(root))
    rows.append(gate_arch(root, eco))
    rows.extend(gate_lint(root, eco, files))
    if not args.no_tests:
        rows.extend(gate_tests(root, eco))
        rows.extend(gate_crap(root, eco, files))
    if args.mutation:
        rows.extend(gate_mutation(root, eco))
    else:
        rows.append(Row("мутации", SKIP, "не запущено: добавь --mutation"))
    return rows, files, eco


def print_rows(rows: list[Row]) -> None:
    width = max(len(row.gate) for row in rows)
    for row in rows:
        print(f"{row.gate.ljust(width)}  {row.status:12}  {row.detail}")
        if row.install and row.status == MISSING:
            print(f"{' ' * width}  {'установить':12}  {row.install}")


def print_summary(rows: list[Row], files: list[Path], eco: list[str]) -> int:
    failed = [row for row in rows if row.status == FAIL]
    warned = [row for row in rows if row.status == WARN]
    missing = [row for row in rows if row.status == MISSING]
    ext_note = ", ".join(sorted({path.suffix for path in files})) or "—"
    print(f"\nстек: {', '.join(eco) or 'не определён'}; файлов проверено: {len(files)} ({ext_note}); "
          f"нарушений: {len(failed)}; "
          f"предупреждений: {len(warned)}; не проверено: {len(missing)}")
    if failed:
        return 1
    if missing:
        return 2
    return 0


def main(argv: list[str] | None = None) -> int:
    args = parse_args(argv)
    root = Path(args.dir).resolve()
    if not root.is_dir():
        print(f"нет каталога: {root}")
        return 1
    rows, files, eco = collect_rows(args, root)
    print_rows(rows)
    return print_summary(rows, files, eco)
