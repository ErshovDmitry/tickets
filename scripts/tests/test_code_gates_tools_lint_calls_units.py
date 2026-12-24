"""Unit-тесты code_gates.tools: гейты линтеров по стекам — команды и тексты строк."""

import tempfile
import unittest
import unittest.mock
from pathlib import Path

try:
    from .gate_loader import load
except ImportError:
    from gate_loader import load

core, tools = load("core"), load("tools")

CHECKS = ("--checks=-*,bugprone-*,clang-analyzer-*,performance-*,portability-*,"
          "-portability-avoid-pragma-once,-bugprone-easily-swappable-parameters")


class LintRustTest(unittest.TestCase):
    def test_missing_clippy(self):
        with unittest.mock.patch.object(tools, "run", return_value=(1, "")) as run_mock:
            rows = tools.lint_rust(Path("/root"))
        self.assertEqual(run_mock.call_args, unittest.mock.call(
            ["cargo", "clippy", "--version"], Path("/root"), 120))
        self.assertEqual(rows, [core.Row("линтер[rust]", core.MISSING, "нет clippy",
                                         "rustup component add clippy")])

    def lint(self, results):
        with unittest.mock.patch.object(tools, "run", side_effect=results) as run_mock:
            rows = tools.lint_rust(Path("/root"))
        self.assertEqual(run_mock.call_args_list, [
            unittest.mock.call(["cargo", "clippy", "--version"], Path("/root"), 120),
            unittest.mock.call(["cargo", "clippy", "--all-targets", "--", "-D", "warnings"],
                               Path("/root"), 1800)])
        return rows

    def test_ok_row(self):
        self.assertEqual(self.lint([(0, ""), (0, "")]),
                         [core.Row("линтер[rust]", core.OK, "clippy: чисто")])

    def test_fail_row(self):
        self.assertEqual(self.lint([(0, ""), (1, "e" * 600)]),
                         [core.Row("линтер[rust]", core.FAIL, "e" * 400)])


class LintGoTest(unittest.TestCase):
    def test_missing_go(self):
        with unittest.mock.patch.object(tools, "which", return_value=False) as which_mock:
            rows = tools.lint_go(Path("/root"))
        self.assertEqual(which_mock.call_args, unittest.mock.call("go"))
        self.assertEqual(rows, [core.Row("линтер[go]", core.MISSING, "нет go", "dnf install golang")])

    def lint(self, vet, gofmt):
        with unittest.mock.patch.object(tools, "which", return_value=True), \
                unittest.mock.patch.object(tools, "run", side_effect=[vet, gofmt]) as run_mock:
            rows = tools.lint_go(Path("/root"))
        self.assertEqual(run_mock.call_args_list, [
            unittest.mock.call(["go", "vet", "./..."], Path("/root"), 900),
            unittest.mock.call(["gofmt", "-l", "."], Path("/root"), 300)])
        return rows

    def test_ok_rows(self):
        self.assertEqual(self.lint((0, ""), (0, "\n  \n")),
                         [core.Row("линтер[go]", core.OK, "go vet: чисто"),
                          core.Row("формат[go]", core.OK, "gofmt: чисто")])

    def test_vet_failure_and_dirty_files(self):
        dirty = "".join(f"  f{index}.go\n" for index in range(12))
        items = "; ".join(f"f{index}.go" for index in range(10))
        self.assertEqual(self.lint((1, "v" * 600), (0, dirty)),
                         [core.Row("линтер[go]", core.FAIL, "v" * 400),
                          core.Row("формат[go]", core.WARN, f"gofmt: {items}")])


class LintPythonTest(unittest.TestCase):
    def test_missing_ruff(self):
        with unittest.mock.patch.object(tools, "which", return_value=False) as which_mock:
            rows = tools.lint_python(Path("/root"))
        self.assertEqual(which_mock.call_args, unittest.mock.call("ruff"))
        self.assertEqual(rows, [core.Row("линтер[python]", core.MISSING, "нет ruff",
                                         "pipx install ruff")])

    def lint(self, result):
        with unittest.mock.patch.object(tools, "which", return_value=True), \
                unittest.mock.patch.object(tools, "run", return_value=result) as run_mock:
            rows = tools.lint_python(Path("/root"))
        self.assertEqual(run_mock.call_args, unittest.mock.call(
            ["ruff", "check", ".", "--exclude", "mutants", "--exclude", ".venv",
             "--exclude", "build", "--exclude", "dist", "--exclude", "target",
             "--exclude", "node_modules"], Path("/root"), 600))
        return rows

    def test_ok_row(self):
        self.assertEqual(self.lint((0, "")), [core.Row("линтер[python]", core.OK, "ruff: чисто")])

    def test_fail_row(self):
        self.assertEqual(self.lint((1, "r" * 600)),
                         [core.Row("линтер[python]", core.FAIL, "r" * 400)])


class LintCppTest(unittest.TestCase):
    FILES = [Path("/root/a.cpp"), Path("/root/b.h"), Path("/root/c.py"),
             Path("/root/d.c"), Path("/root/e.cc")]

    def test_missing_clang_tidy(self):
        with unittest.mock.patch.object(tools, "which", return_value=False) as which_mock:
            rows = tools.lint_cpp(Path("/root"), self.FILES)
        self.assertEqual(which_mock.call_args, unittest.mock.call("clang-tidy"))
        self.assertEqual(rows, [core.Row("линтер[c/cpp]", core.MISSING, "нет clang-tidy",
                                         "dnf install clang-tools-extra")])

    def test_build_failure_row(self):
        with unittest.mock.patch.object(tools, "which", return_value=True), \
                unittest.mock.patch.object(tools, "cpp_build",
                                           return_value=("no-cmake", "b" * 500, None)) as build_mock:
            rows = tools.lint_cpp(Path("/root"), self.FILES)
        self.assertEqual(build_mock.call_args, unittest.mock.call(Path("/root"), coverage=False, build=False))
        self.assertEqual(rows, [core.Row("линтер[c/cpp]", core.MISSING, "b" * 300,
                                         "dnf install cmake")])

    def test_configure_failed_row(self):
        with unittest.mock.patch.object(tools, "which", return_value=True), \
                unittest.mock.patch.object(tools, "cpp_build",
                                           return_value=("configure-failed", "c" * 500, None)):
            rows = tools.lint_cpp(Path("/root"), self.FILES)
        self.assertEqual(rows, [core.Row("линтер[c/cpp]", core.FAIL, "c" * 300)])

    def lint(self, result):
        with tempfile.TemporaryDirectory() as tmp:
            build = Path(tmp)
            with unittest.mock.patch.object(tools, "which", return_value=True), \
                    unittest.mock.patch.object(tools, "cpp_build", return_value=("ok", "", build)), \
                    unittest.mock.patch.object(tools, "run", return_value=result) as run_mock, \
                    unittest.mock.patch.object(tools.shutil, "rmtree") as rmtree_mock:
                rows = tools.lint_cpp(Path("/root"), self.FILES)
            self.assertEqual(rmtree_mock.call_args, unittest.mock.call(build, ignore_errors=True))
        self.assertEqual(run_mock.call_args, unittest.mock.call(
            ["clang-tidy", "-p", str(build), "--warnings-as-errors=*", CHECKS,
             "/root/a.cpp", "/root/d.c", "/root/e.cc"], Path("/root"), 1800))
        return rows

    def test_ok_row(self):
        self.assertEqual(self.lint((0, "")), [core.Row("линтер[c/cpp]", core.OK, "clang-tidy: чисто")])

    def test_fail_row(self):
        self.assertEqual(self.lint((1, "t" * 600)),
                         [core.Row("линтер[c/cpp]", core.FAIL, "t" * 400)])


class LintBashTest(unittest.TestCase):
    def test_no_bash_files(self):
        self.assertEqual(tools.lint_bash(Path("/root"), [Path("/root/a.py")]),
                         [core.Row("линтер[bash]", core.SKIP, "нет .sh/.bash файлов")])

    def test_missing_shellcheck(self):
        with unittest.mock.patch.object(tools, "which", return_value=False) as which_mock:
            rows = tools.lint_bash(Path("/root"), [Path("/root/a.sh")])
        self.assertEqual(which_mock.call_args, unittest.mock.call("shellcheck"))
        self.assertEqual(rows, [core.Row("линтер[bash]", core.MISSING, "нет shellcheck",
                                         "dnf install ShellCheck")])

    def lint(self, result):
        files = [Path("/root/a.sh"), Path("/root/b.bash"), Path("/root/c.py")]
        with unittest.mock.patch.object(tools, "which", return_value=True), \
                unittest.mock.patch.object(tools, "run", return_value=result) as run_mock:
            rows = tools.lint_bash(Path("/root"), files)
        self.assertEqual(run_mock.call_args, unittest.mock.call(
            ["shellcheck", "-x", "-P", "SCRIPTDIR", "/root/a.sh", "/root/b.bash"],
            Path("/root"), 900))
        return rows

    def test_ok_row(self):
        self.assertEqual(self.lint((0, "")), [core.Row("линтер[bash]", core.OK, "shellcheck: чисто")])

    def test_fail_row(self):
        self.assertEqual(self.lint((1, "s" * 600)),
                         [core.Row("линтер[bash]", core.FAIL, "s" * 400)])


class LintJsTest(unittest.TestCase):
    CONFIGS = ("eslint.config.js", "eslint.config.mjs", ".eslintrc", ".eslintrc.js", ".eslintrc.json")

    def test_missing_eslint(self):
        with unittest.mock.patch.object(tools, "which", return_value=False) as which_mock:
            rows = tools.lint_js(Path("/root"))
        self.assertEqual(which_mock.call_args, unittest.mock.call("eslint"))
        self.assertEqual(rows, [core.Row("линтер[js]", core.MISSING, "нет eslint", "npm i -g eslint")])

    def test_every_config_name_is_accepted(self):
        for name in self.CONFIGS:
            with self.subTest(name=name):
                with tempfile.TemporaryDirectory() as tmp:
                    root = Path(tmp)
                    (root / name).write_text("module.exports = {};\n", encoding="utf-8")
                    with unittest.mock.patch.object(tools, "which", return_value=True), \
                            unittest.mock.patch.object(tools, "run", return_value=(0, "")) as run_mock:
                        rows = tools.lint_js(root)
                self.assertEqual(run_mock.call_args, unittest.mock.call(["eslint", "."], root, 900))
                self.assertEqual(rows, [core.Row("линтер[js]", core.OK, "eslint: чисто")])

    def test_without_config(self):
        with tempfile.TemporaryDirectory() as tmp:
            with unittest.mock.patch.object(tools, "which", return_value=True):
                rows = tools.lint_js(Path(tmp))
        self.assertEqual(rows, [core.Row("линтер[js]", core.SKIP, "нет конфига eslint")])

    def test_fail_row(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / ".eslintrc").write_text("{}\n", encoding="utf-8")
            with unittest.mock.patch.object(tools, "which", return_value=True), \
                    unittest.mock.patch.object(tools, "run", return_value=(1, "j" * 600)):
                rows = tools.lint_js(root)
        self.assertEqual(rows, [core.Row("линтер[js]", core.FAIL, "j" * 400)])


class GateLintDispatchTest(unittest.TestCase):
    def test_each_kind_calls_its_lint(self):
        root, files = Path("/root"), [Path("/root/a.py")]
        kinds = (("rust", "lint_rust", False), ("go", "lint_go", False), ("python", "lint_python", False),
                 ("c/cpp", "lint_cpp", True), ("bash", "lint_bash", True), ("js", "lint_js", False))
        for kind, name, with_files in kinds:
            with self.subTest(kind=kind):
                row = core.Row(f"линтер[{kind}]", core.OK, "x")
                expected_call = unittest.mock.call(root, files) if with_files else unittest.mock.call(root)
                with unittest.mock.patch.object(tools, name, return_value=[row]) as lint_mock:
                    rows = tools.gate_lint(root, [kind], files)
                self.assertEqual(lint_mock.call_args, expected_call)
                self.assertEqual(rows, [row])

    def test_unknown_kind_is_ignored(self):
        self.assertEqual(tools.gate_lint(Path("."), ["php"], []), [])


if __name__ == "__main__":
    unittest.main()
