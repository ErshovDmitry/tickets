"""Гейты линтеров и тестов по стекам проекта."""

from __future__ import annotations

import json
import shutil
import tempfile
from pathlib import Path

from .core import BASH_EXT, FAIL, MISSING, OK, SKIP, WARN, Row, run, which


def cpp_build(root: Path, coverage: bool, build: bool = True,
              extra_cxx_flags: str = "", compiler: str = "") -> tuple[str, str, Path | None]:
    """Сборка C/C++ в отдельном каталоге: проект не трогаем, артефакты уходят в tmp.

    Статусы: ok, no-cmake-lists, no-cmake, configure-failed, build-failed.
    """
    if not (root / "CMakeLists.txt").exists():
        return "no-cmake-lists", "нет CMakeLists.txt", None
    if not which("cmake"):
        return "no-cmake", "нет cmake", None
    path = Path(tempfile.mkdtemp(prefix="code-gates-build-"))
    cmd = ["cmake", "-S", str(root), "-B", str(path), "-DCMAKE_BUILD_TYPE=Debug",
           "-DCMAKE_EXPORT_COMPILE_COMMANDS=ON"]
    if compiler:
        cmd += [f"-DCMAKE_CXX_COMPILER={compiler}", f"-DCMAKE_C_COMPILER={compiler.rstrip('+')}"]
    if extra_cxx_flags:
        cmd.append(f"-DCMAKE_CXX_FLAGS={extra_cxx_flags}")
    if coverage:
        cmd += [
            "-DCMAKE_C_FLAGS=--coverage -O0 -g",
            "-DCMAKE_CXX_FLAGS=--coverage -O0 -g",
            "-DCMAKE_EXE_LINKER_FLAGS=--coverage",
            "-DCMAKE_SHARED_LINKER_FLAGS=--coverage",
        ]
    rc, out = run(cmd, root, 600)
    if rc != 0:
        shutil.rmtree(path, ignore_errors=True)
        return "configure-failed", out, None
    if build:
        rc, out = run(["cmake", "--build", str(path), "-j", "4"], root, 1800)
        if rc != 0:
            shutil.rmtree(path, ignore_errors=True)
            return "build-failed", out, None
    return "ok", "", path


def cpp_status(status: str) -> str:
    return {
        "no-cmake-lists": SKIP,
        "no-cmake": MISSING,
        "configure-failed": FAIL,
        "build-failed": FAIL,
    }.get(status, FAIL)


def lint_rust(root: Path) -> list[Row]:
    rc, out = run(["cargo", "clippy", "--version"], root, 120)
    if rc != 0:
        return [Row("линтер[rust]", MISSING, "нет clippy", "rustup component add clippy")]
    rc, out = run(["cargo", "clippy", "--all-targets", "--", "-D", "warnings"], root, 1800)
    return [Row("линтер[rust]", OK if rc == 0 else FAIL, "clippy: чисто" if rc == 0 else out[-400:])]


def lint_go(root: Path) -> list[Row]:
    if not which("go"):
        return [Row("линтер[go]", MISSING, "нет go", "dnf install golang")]
    rc, out = run(["go", "vet", "./..."], root, 900)
    rows = [Row("линтер[go]", OK if rc == 0 else FAIL, "go vet: чисто" if rc == 0 else out[-400:])]
    rc, out = run(["gofmt", "-l", "."], root, 300)
    dirty = [line.strip() for line in out.splitlines() if line.strip()]
    if dirty:
        rows.append(Row("формат[go]", WARN, "gofmt: " + "; ".join(dirty[:10])))
    else:
        rows.append(Row("формат[go]", OK, "gofmt: чисто"))
    return rows


def lint_python(root: Path) -> list[Row]:
    if not which("ruff"):
        return [Row("линтер[python]", MISSING, "нет ruff", "pipx install ruff")]
    rc, out = run(["ruff", "check", ".", "--exclude", "mutants", "--exclude", ".venv",
                   "--exclude", "build", "--exclude", "dist", "--exclude", "target",
                   "--exclude", "node_modules"], root, 600)
    return [Row("линтер[python]", OK if rc == 0 else FAIL, "ruff: чисто" if rc == 0 else out[-400:])]


def clang_tidy_command(root: Path, build: Path) -> list[str]:
    cmd = ["clang-tidy", "-p", str(build), "--warnings-as-errors=*"]
    if not (root / ".clang-tidy").exists():
        cmd.append("--checks=-*,bugprone-*,clang-analyzer-*,performance-*,portability-*,"
                   "-portability-avoid-pragma-once,-bugprone-easily-swappable-parameters")
    return cmd


def lint_cpp(root: Path, files: list[Path]) -> list[Row]:
    if not which("clang-tidy"):
        return [Row("линтер[c/cpp]", MISSING, "нет clang-tidy", "dnf install clang-tools-extra")]
    status, out, path = cpp_build(root, coverage=False, build=False)
    if status != "ok":
        return [Row("линтер[c/cpp]", cpp_status(status), out[-300:],
                    "dnf install cmake" if status == "no-cmake" else "")]
    sources = [str(p) for p in files if p.suffix in {".c", ".cpp", ".cc"}]
    cmd = clang_tidy_command(root, path)
    try:
        rc, out = run([*cmd, *sources], root, 1800)
    finally:
        shutil.rmtree(path, ignore_errors=True)
    return [Row("линтер[c/cpp]", OK if rc == 0 else FAIL, "clang-tidy: чисто" if rc == 0 else out[-400:])]


def lint_bash(root: Path, files: list[Path]) -> list[Row]:
    bash_files = [str(p) for p in files if p.suffix in BASH_EXT]
    if not bash_files:
        return [Row("линтер[bash]", SKIP, "нет .sh/.bash файлов")]
    if not which("shellcheck"):
        return [Row("линтер[bash]", MISSING, "нет shellcheck", "dnf install ShellCheck")]
    rc, out = run(["shellcheck", "-x", "-P", "SCRIPTDIR", *bash_files], root, 900)
    return [Row("линтер[bash]", OK if rc == 0 else FAIL,
                "shellcheck: чисто" if rc == 0 else out[-400:])]


def lint_js(root: Path) -> list[Row]:
    configs = ("eslint.config.js", "eslint.config.mjs", ".eslintrc", ".eslintrc.js", ".eslintrc.json")
    if not which("eslint"):
        return [Row("линтер[js]", MISSING, "нет eslint", "npm i -g eslint")]
    if not any((root / name).exists() for name in configs):
        return [Row("линтер[js]", SKIP, "нет конфига eslint")]
    rc, out = run(["eslint", "."], root, 900)
    return [Row("линтер[js]", OK if rc == 0 else FAIL, "eslint: чисто" if rc == 0 else out[-400:])]


def gate_lint(root: Path, eco: list[str], files: list[Path]) -> list[Row]:
    rows: list[Row] = []
    for kind in eco:
        if kind == "rust":
            rows.extend(lint_rust(root))
        elif kind == "go":
            rows.extend(lint_go(root))
        elif kind == "python":
            rows.extend(lint_python(root))
        elif kind == "c/cpp":
            rows.extend(lint_cpp(root, files))
        elif kind == "bash":
            rows.extend(lint_bash(root, files))
        elif kind == "js":
            rows.extend(lint_js(root))
    return rows


def tests_rust(root: Path) -> list[Row]:
    rc, out = run(["cargo", "test", "--quiet"], root)
    return [Row("тесты[rust]", OK if rc == 0 else FAIL, "cargo test" if rc == 0 else out[-400:])]


def tests_go(root: Path) -> list[Row]:
    rc, out = run(["go", "test", "./..."], root)
    return [Row("тесты[go]", OK if rc == 0 else FAIL, "go test ./..." if rc == 0 else out[-400:])]


def tests_python(root: Path) -> list[Row]:
    if not which("pytest"):
        return [Row("тесты[python]", MISSING, "нет pytest", "pipx install pytest")]
    rc, out = run(["pytest", "-q"], root)
    return [Row("тесты[python]", OK if rc == 0 else FAIL, "pytest" if rc == 0 else out[-400:])]


def tests_cpp(root: Path) -> list[Row]:
    status, out, path = cpp_build(root, coverage=False)
    if status != "ok":
        return [Row("тесты[c/cpp]", cpp_status(status), out[-300:],
                    "dnf install cmake" if status == "no-cmake" else "")]
    try:
        rc, out = run(["ctest", "--test-dir", str(path), "--output-on-failure"], root, 1800)
    finally:
        shutil.rmtree(path, ignore_errors=True)
    return [Row("тесты[c/cpp]", OK if rc == 0 else FAIL, "ctest" if rc == 0 else out[-400:])]


def tests_js(root: Path) -> list[Row]:
    pkg = json.loads((root / "package.json").read_text(encoding="utf-8"))
    if "test" not in pkg.get("scripts", {}):
        return [Row("тесты[js]", SKIP, "в package.json нет scripts.test")]
    rc, out = run(["npm", "test", "--silent"], root)
    return [Row("тесты[js]", OK if rc == 0 else FAIL, "npm test" if rc == 0 else out[-400:])]


def gate_tests(root: Path, eco: list[str]) -> list[Row]:
    rows: list[Row] = []
    for kind in eco:
        if kind == "rust":
            rows.extend(tests_rust(root))
        elif kind == "go":
            rows.extend(tests_go(root))
        elif kind == "python":
            rows.extend(tests_python(root))
        elif kind == "c/cpp":
            rows.extend(tests_cpp(root))
        elif kind == "js":
            rows.extend(tests_js(root))
    return rows
