"""Unit-тесты гейтов линтеров, тестов и мутаций пакета code_gates."""

import tempfile
import unittest
import unittest.mock
from pathlib import Path

try:
    from .gate_loader import load
except ImportError:
    from gate_loader import load

core, mutation, tools = load("core"), load("mutation"), load("tools")


class CppBuildTest(unittest.TestCase):
    def test_no_cmake_lists(self):
        with tempfile.TemporaryDirectory() as tmp:
            status, out, path = tools.cpp_build(Path(tmp), coverage=False)
        self.assertEqual((status, out, path), ("no-cmake-lists", "нет CMakeLists.txt", None))

    def test_no_cmake(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "CMakeLists.txt").write_text("x\n", encoding="utf-8")
            with unittest.mock.patch.object(tools, "which", return_value=False):
                status, out, path = tools.cpp_build(root, coverage=False)
        self.assertEqual((status, out, path), ("no-cmake", "нет cmake", None))

    def test_configure_and_build_failures_clean_up(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "CMakeLists.txt").write_text("x\n", encoding="utf-8")
            with unittest.mock.patch.object(tools, "which", return_value=True), \
                    unittest.mock.patch.object(tools, "run", return_value=(1, "configure error")):
                status, out, path = tools.cpp_build(root, coverage=True)
            self.assertEqual((status, out, path), ("configure-failed", "configure error", None))
            with unittest.mock.patch.object(tools, "which", return_value=True), \
                    unittest.mock.patch.object(tools, "run", side_effect=[(0, ""), (2, "build error")]):
                status, out, path = tools.cpp_build(root, coverage=False, compiler="clang++",
                                                    extra_cxx_flags="-g")
            self.assertEqual((status, out, path), ("build-failed", "build error", None))

    def test_cpp_status_mapping(self):
        self.assertEqual(tools.cpp_status("no-cmake-lists"), core.SKIP)
        self.assertEqual(tools.cpp_status("no-cmake"), core.MISSING)
        self.assertEqual(tools.cpp_status("configure-failed"), core.FAIL)
        self.assertEqual(tools.cpp_status("build-failed"), core.FAIL)
        self.assertEqual(tools.cpp_status("unknown"), core.FAIL)

    def test_clang_tidy_command(self):
        def checks(cmd):
            return [arg for arg in cmd if arg.startswith("--checks=")]

        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.assertEqual(len(checks(tools.clang_tidy_command(root, Path("/build")))), 1)
            (root / ".clang-tidy").write_text("x\n", encoding="utf-8")
            self.assertEqual(checks(tools.clang_tidy_command(root, Path("/build"))), [])


class LintGateTest(unittest.TestCase):
    def test_lint_bash_without_shell_files(self):
        rows = tools.lint_bash(Path("."), [Path("a.py")])
        self.assertEqual([(row.gate, row.status) for row in rows], [("линтер[bash]", core.SKIP)])

    def test_lint_bash_missing_shellcheck(self):
        with unittest.mock.patch.object(tools, "which", return_value=False):
            row = tools.lint_bash(Path("."), [Path("a.sh")])[0]
        self.assertEqual((row.status, row.install), (core.MISSING, "dnf install ShellCheck"))

    def test_lint_bash_result(self):
        with unittest.mock.patch.object(tools, "which", return_value=True), \
                unittest.mock.patch.object(tools, "run", return_value=(0, "")):
            self.assertEqual(tools.lint_bash(Path("."), [Path("a.sh")])[0].status, core.OK)
        with unittest.mock.patch.object(tools, "which", return_value=True), \
                unittest.mock.patch.object(tools, "run", return_value=(1, "SC2086")):
            row = tools.lint_bash(Path("."), [Path("a.sh")])[0]
        self.assertEqual((row.status, row.detail), (core.FAIL, "SC2086"))

    def test_lint_go_missing_go(self):
        with unittest.mock.patch.object(tools, "which", return_value=False):
            row = tools.lint_go(Path("."))[0]
        self.assertEqual((row.gate, row.status, row.install), ("линтер[go]", core.MISSING, "dnf install golang"))

    def test_lint_go_vet_and_gofmt(self):
        with unittest.mock.patch.object(tools, "which", return_value=True), \
                unittest.mock.patch.object(tools, "run", side_effect=[(0, ""), (0, "a.go\nb.go\n")]):
            rows = tools.lint_go(Path("."))
        self.assertEqual([(row.gate, row.status) for row in rows],
                         [("линтер[go]", core.OK), ("формат[go]", core.WARN)])
        self.assertIn("a.go; b.go", rows[1].detail)

    def test_lint_rust_python_js_cpp_missing_tools(self):
        with unittest.mock.patch.object(tools, "which", return_value=False):
            self.assertEqual(tools.lint_python(Path("."))[0].status, core.MISSING)
            self.assertEqual(tools.lint_js(Path("."))[0].status, core.MISSING)
            self.assertEqual(tools.lint_cpp(Path("."), [])[0].status, core.MISSING)
        with unittest.mock.patch.object(tools, "run", return_value=(1, "no clippy")):
            self.assertEqual(tools.lint_rust(Path("."))[0].status, core.MISSING)

    def lint_cpp_with(self, status, run_result):
        with tempfile.TemporaryDirectory() as tmp:
            build = Path(tmp) / "build"
            build.mkdir()
            with unittest.mock.patch.object(tools, "which", return_value=True), \
                    unittest.mock.patch.object(tools, "cpp_build", return_value=(status, "нет cmake", build)), \
                    unittest.mock.patch.object(tools, "run", return_value=run_result):
                return tools.lint_cpp(Path("."), [Path("a.cpp"), Path("b.h")])[0]

    def test_lint_cpp_without_build(self):
        row = self.lint_cpp_with("no-cmake", (0, ""))
        self.assertEqual((row.status, row.install), (core.MISSING, "dnf install cmake"))

    def test_lint_cpp_result(self):
        self.assertEqual(self.lint_cpp_with("ok", (0, "")).status, core.OK)
        row = self.lint_cpp_with("ok", (1, "warning: x"))
        self.assertEqual((row.status, row.detail), (core.FAIL, "warning: x"))

    def test_lint_js_without_config(self):
        with tempfile.TemporaryDirectory() as tmp, \
                unittest.mock.patch.object(tools, "which", return_value=True):
            row = tools.lint_js(Path(tmp))[0]
        self.assertEqual(row.status, core.SKIP)

    def test_gate_lint_order(self):
        with unittest.mock.patch.object(tools, "which", return_value=False), \
                unittest.mock.patch.object(tools, "run", return_value=(1, "")):
            rows = tools.gate_lint(Path("."), ["rust", "go", "python", "c/cpp", "bash", "js"], [])
        self.assertEqual([row.gate for row in rows],
                         ["линтер[rust]", "линтер[go]", "линтер[python]", "линтер[c/cpp]",
                          "линтер[bash]", "линтер[js]"])
        self.assertEqual(tools.gate_lint(Path("."), [], []), [])


class TestsGateTest(unittest.TestCase):
    def test_tests_python_missing_pytest(self):
        with unittest.mock.patch.object(tools, "which", return_value=False):
            row = tools.tests_python(Path("."))[0]
        self.assertEqual((row.status, row.install), (core.MISSING, "pipx install pytest"))

    def test_tests_rust_go_results(self):
        with unittest.mock.patch.object(tools, "run", return_value=(0, "")):
            self.assertEqual(tools.tests_rust(Path("."))[0].status, core.OK)
            self.assertEqual(tools.tests_go(Path("."))[0].status, core.OK)
        with unittest.mock.patch.object(tools, "run", return_value=(1, "FAIL")):
            row = tools.tests_go(Path("."))[0]
        self.assertEqual((row.status, row.detail), (core.FAIL, "FAIL"))

    def test_tests_js_without_script(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "package.json").write_text('{"scripts": {}}', encoding="utf-8")
            row = tools.tests_js(root)[0]
        self.assertEqual(row.status, core.SKIP)

    def test_tests_cpp_without_cmake_lists(self):
        with tempfile.TemporaryDirectory() as tmp:
            row = tools.tests_cpp(Path(tmp))[0]
        self.assertEqual((row.gate, row.status), ("тесты[c/cpp]", core.SKIP))

    def test_gate_tests_order(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "package.json").write_text('{"scripts": {}}', encoding="utf-8")
            with unittest.mock.patch.object(tools, "which", return_value=False), \
                    unittest.mock.patch.object(tools, "run", return_value=(0, "")):
                rows = tools.gate_tests(root, ["rust", "go", "python", "c/cpp", "js"])
        self.assertEqual([row.gate for row in rows],
                         ["тесты[rust]", "тесты[go]", "тесты[python]", "тесты[c/cpp]", "тесты[js]"])
        self.assertEqual(tools.gate_tests(root, []), [])


class MutationParsersTest(unittest.TestCase):
    def test_parse_cargo_mutants(self):
        out = "ok\nMISSED crate::f\nTIMED OUT crate::g\nCAUGHT crate::h\n"
        self.assertEqual(mutation.parse_cargo_mutants(out), ["MISSED crate::f", "TIMED OUT crate::g"])

    def test_parse_gremlins_lines_and_summary(self):
        self.assertEqual(mutation.parse_gremlins("a LIVED b\nc NOT COVERED d\n"),
                         ["a LIVED b", "c NOT COVERED d"])
        self.assertEqual(mutation.parse_gremlins("Lived: 3\nNot covered: 0\n"), ["Lived: 3"])
        self.assertEqual(mutation.parse_gremlins("Lived: 0\nNot covered: 0\n"), [])
        self.assertEqual(mutation.parse_gremlins("x LIVED y\nLived: 5\n"), ["x LIVED y"])

    def test_parse_mull(self):
        self.assertEqual(mutation.parse_mull("warning: Killed: 1\nwarning: Survived: 2\n"), (1, 2))
        self.assertEqual(mutation.parse_mull("warning: Killed: 4\nSurviving mutants: 7\n"), (7, 8))
        self.assertEqual(mutation.parse_mull(""), (0, 0))

    def test_parse_mutmut(self):
        out = "a.py::f: survived\nb.py::g: killed\nc.py::h: timeout\n"
        with unittest.mock.patch.object(mutation, "run", return_value=(0, out)):
            self.assertEqual(mutation.parse_mutmut(Path(".")),
                             ["a.py::f: survived", "c.py::h: timeout"])

    def test_mull_tools(self):
        with unittest.mock.patch.object(mutation, "run", return_value=(0, "clang version 18.1.0")), \
                unittest.mock.patch.object(mutation, "which", return_value=False):
            self.assertEqual(mutation.mull_tools(), (None, None))
        with unittest.mock.patch.object(mutation, "run", return_value=(0, "clang version 18.1.0")), \
                unittest.mock.patch.object(mutation, "which", side_effect=[False, True]):
            runner, _ = mutation.mull_tools()
        self.assertEqual(runner, "mull-runner")

    def test_ctest_binaries(self):
        payload = '{"tests": [{"command": ["/bin/sh", "x"]}, {"command": ["/bin/sh"]}, {"command": []}]}'
        with unittest.mock.patch.object(mutation, "run", return_value=(0, "noise " + payload)):
            self.assertEqual(mutation.ctest_binaries(Path("/build"), Path(".")), ["/bin/sh"])
        with unittest.mock.patch.object(mutation, "run", return_value=(1, "boom")):
            self.assertEqual(mutation.ctest_binaries(Path("/build"), Path(".")), [])
        with unittest.mock.patch.object(mutation, "run", return_value=(0, "{broken")):
            self.assertEqual(mutation.ctest_binaries(Path("/build"), Path(".")), [])

    def test_run_mull_binaries(self):
        out = "warning: Killed: 1\nwarning: Survived: 2\n"
        with unittest.mock.patch.object(mutation, "run", return_value=(0, out)):
            survived, total, failure = mutation.run_mull_binaries("mull-runner", ["/bin/sh"], Path("."))
        self.assertEqual((survived, total, failure), (1, 2, None))
        with unittest.mock.patch.object(mutation, "run", return_value=(1, "boom")):
            survived, total, failure = mutation.run_mull_binaries("mull-runner", ["/bin/sh"], Path("."))
        self.assertEqual((survived, total, failure.status), (0, 0, core.FAIL))


class MutationGateTest(unittest.TestCase):
    def test_gate_mutation_without_stack(self):
        self.assertEqual(mutation.gate_mutation(Path("."), []), [])

    def test_gate_mutation_missing_runners(self):
        with unittest.mock.patch.object(mutation, "which", return_value=False), \
                unittest.mock.patch.object(mutation, "mull_tools", return_value=(None, None)):
            rows = mutation.gate_mutation(Path("."), ["rust", "go", "python", "c/cpp"])
        self.assertEqual([row.gate for row in rows],
                         ["мутации[rust]", "мутации[go]", "мутации[python]", "мутации[c/cpp]"])
        self.assertEqual({row.status for row in rows}, {core.MISSING})

    def test_mutation_rust_results(self):
        with unittest.mock.patch.object(mutation, "which", return_value=True), \
                unittest.mock.patch.object(mutation, "run", return_value=(0, "MISSED crate::f\n")):
            row = mutation.mutation_rust(Path("."))[0]
        self.assertEqual(row.status, core.FAIL)
        self.assertIn("выживших мутантов: 1", row.detail)
        with unittest.mock.patch.object(mutation, "which", return_value=True), \
                unittest.mock.patch.object(mutation, "run", return_value=(0, "all caught\n")):
            self.assertEqual(mutation.mutation_rust(Path("."))[0].status, core.OK)
        with unittest.mock.patch.object(mutation, "which", return_value=True), \
                unittest.mock.patch.object(mutation, "run", return_value=(2, "boom")):
            row = mutation.mutation_rust(Path("."))[0]
        self.assertEqual(row.status, core.FAIL)
        self.assertIn("cargo mutants rc=2", row.detail)

    def test_mutation_go_results(self):
        with unittest.mock.patch.object(mutation, "which", return_value=True), \
                unittest.mock.patch.object(mutation, "run", return_value=(0, "x LIVED y\n")):
            row = mutation.mutation_go(Path("."))[0]
        self.assertEqual(row.status, core.FAIL)
        with unittest.mock.patch.object(mutation, "which", return_value=True), \
                unittest.mock.patch.object(mutation, "run", return_value=(0, "clean\n")):
            self.assertEqual(mutation.mutation_go(Path("."))[0].status, core.OK)

    def test_mutation_python_results(self):
        with unittest.mock.patch.object(mutation, "which", return_value=True), \
                unittest.mock.patch.object(mutation, "run", return_value=(1, "no source_paths")):
            row = mutation.mutation_python(Path("."))[0]
        self.assertEqual(row.status, core.FAIL)
        self.assertIn("source_paths", row.detail)
        with unittest.mock.patch.object(mutation, "which", return_value=True), \
                unittest.mock.patch.object(mutation, "run", return_value=(0, "")), \
                unittest.mock.patch.object(mutation, "parse_mutmut", return_value=["a.py: survived"]):
            row = mutation.mutation_python(Path("."))[0]
        self.assertEqual(row.status, core.FAIL)
        with unittest.mock.patch.object(mutation, "which", return_value=True), \
                unittest.mock.patch.object(mutation, "run", return_value=(0, "")), \
                unittest.mock.patch.object(mutation, "parse_mutmut", return_value=[]):
            self.assertEqual(mutation.mutation_python(Path("."))[0].status, core.OK)

    def test_gate_mutation_cpp_without_build(self):
        with unittest.mock.patch.object(mutation, "mull_tools", return_value=("mull-runner", None)), \
                unittest.mock.patch.object(mutation, "cpp_build",
                                           return_value=("no-cmake-lists", "нет CMakeLists.txt", None)):
            row = mutation.gate_mutation_cpp(Path("."))
        self.assertEqual((row.gate, row.status), ("мутации[c/cpp]", core.SKIP))


if __name__ == "__main__":
    unittest.main()
