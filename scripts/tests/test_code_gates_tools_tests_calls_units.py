"""Unit-тесты code_gates.tools: гейты тестов по стекам — команды, аргументы и тексты строк."""

import json
import tempfile
import unittest
import unittest.mock
from pathlib import Path

try:
    from .gate_loader import load
except ImportError:
    from gate_loader import load

core, tools = load("core"), load("tools")


class TestsRustTest(unittest.TestCase):
    def run_tests(self, result):
        with unittest.mock.patch.object(tools, "run", return_value=result) as run_mock:
            rows = tools.tests_rust(Path("/root"))
        self.assertEqual(run_mock.call_args, unittest.mock.call(
            ["cargo", "test", "--quiet"], Path("/root")))
        return rows

    def test_ok_row(self):
        self.assertEqual(self.run_tests((0, "")), [core.Row("тесты[rust]", core.OK, "cargo test")])

    def test_fail_row(self):
        self.assertEqual(self.run_tests((1, "e" * 600)),
                         [core.Row("тесты[rust]", core.FAIL, "e" * 400)])


class TestsGoTest(unittest.TestCase):
    def run_tests(self, result):
        with unittest.mock.patch.object(tools, "run", return_value=result) as run_mock:
            rows = tools.tests_go(Path("/root"))
        self.assertEqual(run_mock.call_args, unittest.mock.call(["go", "test", "./..."], Path("/root")))
        return rows

    def test_ok_row(self):
        self.assertEqual(self.run_tests((0, "")), [core.Row("тесты[go]", core.OK, "go test ./...")])

    def test_fail_row(self):
        self.assertEqual(self.run_tests((1, "g" * 600)),
                         [core.Row("тесты[go]", core.FAIL, "g" * 400)])


class TestsPythonTest(unittest.TestCase):
    def test_missing_pytest(self):
        with unittest.mock.patch.object(tools, "which", return_value=False) as which_mock:
            rows = tools.tests_python(Path("/root"))
        self.assertEqual(which_mock.call_args, unittest.mock.call("pytest"))
        self.assertEqual(rows, [core.Row("тесты[python]", core.MISSING, "нет pytest",
                                         "pipx install pytest")])

    def run_tests(self, result):
        with unittest.mock.patch.object(tools, "which", return_value=True), \
                unittest.mock.patch.object(tools, "run", return_value=result) as run_mock:
            rows = tools.tests_python(Path("/root"))
        self.assertEqual(run_mock.call_args, unittest.mock.call(["pytest", "-q"], Path("/root")))
        return rows

    def test_ok_row(self):
        self.assertEqual(self.run_tests((0, "")), [core.Row("тесты[python]", core.OK, "pytest")])

    def test_fail_row(self):
        self.assertEqual(self.run_tests((1, "p" * 600)),
                         [core.Row("тесты[python]", core.FAIL, "p" * 400)])


class TestsCppTest(unittest.TestCase):
    def test_build_failure_row(self):
        with unittest.mock.patch.object(tools, "cpp_build",
                                       return_value=("no-cmake", "b" * 500, None)) as build_mock:
            rows = tools.tests_cpp(Path("/root"))
        self.assertEqual(build_mock.call_args, unittest.mock.call(Path("/root"), coverage=False))
        self.assertEqual(rows, [core.Row("тесты[c/cpp]", core.MISSING, "b" * 300,
                                         "dnf install cmake")])

    def test_configure_failed_row(self):
        with unittest.mock.patch.object(tools, "cpp_build",
                                       return_value=("configure-failed", "c" * 500, None)):
            rows = tools.tests_cpp(Path("/root"))
        self.assertEqual(rows, [core.Row("тесты[c/cpp]", core.FAIL, "c" * 300)])

    def run_tests(self, result):
        with tempfile.TemporaryDirectory() as tmp:
            build = Path(tmp)
            with unittest.mock.patch.object(tools, "cpp_build", return_value=("ok", "", build)), \
                    unittest.mock.patch.object(tools, "run", return_value=result) as run_mock, \
                    unittest.mock.patch.object(tools.shutil, "rmtree") as rmtree_mock:
                rows = tools.tests_cpp(Path("/root"))
            self.assertEqual(rmtree_mock.call_args, unittest.mock.call(build, ignore_errors=True))
        self.assertEqual(run_mock.call_args, unittest.mock.call(
            ["ctest", "--test-dir", str(build), "--output-on-failure"], Path("/root"), 1800))
        return rows

    def test_ok_row(self):
        self.assertEqual(self.run_tests((0, "")), [core.Row("тесты[c/cpp]", core.OK, "ctest")])

    def test_fail_row(self):
        self.assertEqual(self.run_tests((1, "t" * 600)),
                         [core.Row("тесты[c/cpp]", core.FAIL, "t" * 400)])


class TestsJsTest(unittest.TestCase):
    def root_with(self, payload):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        (root / "package.json").write_text(json.dumps(payload), encoding="utf-8")
        return root

    def test_without_test_script(self):
        root = self.root_with({"scripts": {"lint": "eslint ."}})
        self.assertEqual(tools.tests_js(root),
                         [core.Row("тесты[js]", core.SKIP, "в package.json нет scripts.test")])

    def test_without_scripts_key(self):
        root = self.root_with({"name": "x"})
        self.assertEqual(tools.tests_js(root),
                         [core.Row("тесты[js]", core.SKIP, "в package.json нет scripts.test")])

    def run_tests(self, result):
        root = self.root_with({"scripts": {"test": "jest"}})
        with unittest.mock.patch.object(tools, "run", return_value=result) as run_mock, \
                unittest.mock.patch.object(tools.Path, "read_text",
                                           return_value=json.dumps({"scripts": {"test": "jest"}})) as read_mock:
            rows = tools.tests_js(root)
        self.assertEqual(read_mock.call_args, unittest.mock.call(encoding="utf-8"))
        self.assertEqual(run_mock.call_args, unittest.mock.call(
            ["npm", "test", "--silent"], root))
        return rows

    def test_ok_row(self):
        self.assertEqual(self.run_tests((0, "")), [core.Row("тесты[js]", core.OK, "npm test")])

    def test_fail_row(self):
        self.assertEqual(self.run_tests((1, "j" * 600)),
                         [core.Row("тесты[js]", core.FAIL, "j" * 400)])


class GateTestsDispatchTest(unittest.TestCase):
    def test_each_kind_calls_its_tests(self):
        root = Path("/root")
        kinds = (("rust", "tests_rust"), ("go", "tests_go"), ("python", "tests_python"),
                 ("c/cpp", "tests_cpp"), ("js", "tests_js"))
        for kind, name in kinds:
            with self.subTest(kind=kind):
                row = core.Row(f"тесты[{kind}]", core.OK, "x")
                with unittest.mock.patch.object(tools, name, return_value=[row]) as tests_mock:
                    rows = tools.gate_tests(root, [kind])
                self.assertEqual(tests_mock.call_args, unittest.mock.call(root))
                self.assertEqual(rows, [row])

    def test_unknown_kind_is_ignored(self):
        self.assertEqual(tools.gate_tests(Path("."), ["php"]), [])


if __name__ == "__main__":
    unittest.main()
