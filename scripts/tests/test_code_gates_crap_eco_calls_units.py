"""Unit-тесты code_gates.crap: гейты rust и c/cpp — команды, аргументы и тексты строк."""

import tempfile
import unittest
import unittest.mock
from pathlib import Path

try:
    from .gate_loader import load
except ImportError:
    from gate_loader import load

core, crap = load("core"), load("crap")

LCOV_TEXT = "SF:a.rs\nDA:1,1\n"
LROWS = [("a.rs", 1, 2, 30, 2, 2)]


class GateCrapRustTest(unittest.TestCase):
    FILES = [Path("/root/a.rs")]

    def test_missing_tool_row(self):
        with unittest.mock.patch.object(crap, "which", return_value=False) as which_mock:
            row = crap.gate_crap_rust(Path("/root"), self.FILES)
        self.assertEqual(which_mock.call_args, unittest.mock.call("cargo-llvm-cov"))
        self.assertEqual(row, core.Row("CRAP[rust]", core.MISSING, "нет cargo-llvm-cov",
                                       "cargo install cargo-llvm-cov --locked"))

    def run_gate(self, result, write=True):
        calls = []

        def fake_run(cmd, cwd, timeout=None, limit=None):
            calls.append((cmd, cwd, timeout))
            if write:
                Path(cmd[cmd.index("--output-path") + 1]).write_text(LCOV_TEXT, encoding="utf-8")
            return result

        with unittest.mock.patch.object(crap, "which", return_value=True), \
                unittest.mock.patch.object(crap, "run", side_effect=fake_run), \
                unittest.mock.patch.object(crap, "lizard_rows_or_row", return_value=(LROWS, None)) as lizard_mock, \
                unittest.mock.patch.object(crap, "lcov_crap_bad", return_value=([], 1)) as bad_mock, \
                unittest.mock.patch.object(crap, "crap_row", return_value=core.Row("CRAP[rust]", core.OK, "x")) as row_mock:
            row = crap.gate_crap_rust(Path("/root"), self.FILES)
        return row, calls, lizard_mock, bad_mock, row_mock

    def test_command_arguments_and_rows(self):
        row, calls, lizard_mock, bad_mock, row_mock = self.run_gate((0, ""))
        cmd, cwd, timeout = calls[0]
        self.assertEqual(cmd[:4], ["cargo", "llvm-cov", "--lcov", "--output-path"])
        self.assertEqual(Path(cmd[4]).name, "cov.lcov")
        self.assertEqual((cwd, timeout), (Path("/root"), 1800))
        self.assertEqual(lizard_mock.call_args, unittest.mock.call("CRAP[rust]", Path("/root"), self.FILES))
        self.assertEqual(bad_mock.call_args, unittest.mock.call({"a.rs": {1: 1}}, LROWS, Path("/root")))
        self.assertEqual(row_mock.call_args, unittest.mock.call("CRAP[rust]", [], 1, LROWS, self.FILES))
        self.assertEqual(row, core.Row("CRAP[rust]", core.OK, "x"))

    def test_error_row(self):
        row, _, _, _, _ = self.run_gate((1, "c" * 500), write=False)
        self.assertEqual(row, core.Row("CRAP[rust]", core.FAIL, f"cargo llvm-cov rc=1: {'c' * 300}"))

    def test_missing_report_row(self):
        row, _, _, _, _ = self.run_gate((0, "no file"), write=False)
        self.assertEqual(row, core.Row("CRAP[rust]", core.FAIL, "cargo llvm-cov rc=0: no file"))

    def test_lizard_failure_is_returned(self):
        failure = core.Row("CRAP[rust]", core.MISSING, "x")
        with unittest.mock.patch.object(crap, "which", return_value=True), \
                unittest.mock.patch.object(crap, "run", side_effect=lambda cmd, *_a, **_k: (
                    Path(cmd[cmd.index("--output-path") + 1]).write_text(LCOV_TEXT, encoding="utf-8"),
                    (0, ""))[1]), \
                unittest.mock.patch.object(crap, "lizard_rows_or_row", return_value=([], failure)):
            row = crap.gate_crap_rust(Path("/root"), self.FILES)
        self.assertEqual(row, failure)


class GateCrapCppTest(unittest.TestCase):
    FILES = [Path("/root/a.cpp")]

    def test_missing_lcov_row(self):
        with unittest.mock.patch.object(crap, "which", return_value=False) as which_mock:
            row = crap.gate_crap_cpp(Path("/root"), self.FILES)
        self.assertEqual(which_mock.call_args, unittest.mock.call("lcov"))
        self.assertEqual(row, core.Row("CRAP[c/cpp]", core.MISSING, "нет lcov", "dnf install lcov"))

    def test_data_failure_is_returned(self):
        failure = core.Row("CRAP[c/cpp]", core.FAIL, "x")
        with unittest.mock.patch.object(crap, "which", return_value=True), \
                unittest.mock.patch.object(crap, "cpp_lcov_data", return_value=({}, failure)) as data_mock:
            row = crap.gate_crap_cpp(Path("/root"), self.FILES)
        self.assertEqual(data_mock.call_args, unittest.mock.call(Path("/root")))
        self.assertEqual(row, failure)

    def test_lizard_failure_is_returned(self):
        failure = core.Row("CRAP[c/cpp]", core.MISSING, "x")
        with unittest.mock.patch.object(crap, "which", return_value=True), \
                unittest.mock.patch.object(crap, "cpp_lcov_data", return_value=({"a.cpp": {1: 1}}, None)), \
                unittest.mock.patch.object(crap, "lizard_rows_or_row", return_value=([], failure)) as lizard_mock:
            row = crap.gate_crap_cpp(Path("/root"), self.FILES)
        self.assertEqual(lizard_mock.call_args, unittest.mock.call("CRAP[c/cpp]", Path("/root"), self.FILES))
        self.assertEqual(row, failure)

    def test_rows_arguments(self):
        data = {"a.cpp": {1: 1}}
        lrows = [("a.cpp", 1, 2, 30, 2, 2)]
        expected = core.Row("CRAP[c/cpp]", core.OK, "x")
        with unittest.mock.patch.object(crap, "which", return_value=True), \
                unittest.mock.patch.object(crap, "cpp_lcov_data", return_value=(data, None)), \
                unittest.mock.patch.object(crap, "lizard_rows_or_row", return_value=(lrows, None)), \
                unittest.mock.patch.object(crap, "lcov_crap_bad", return_value=([], 1)) as bad_mock, \
                unittest.mock.patch.object(crap, "crap_row", return_value=expected) as row_mock:
            row = crap.gate_crap_cpp(Path("/root"), self.FILES)
        self.assertEqual(bad_mock.call_args, unittest.mock.call(data, lrows, Path("/root")))
        self.assertEqual(row_mock.call_args, unittest.mock.call("CRAP[c/cpp]", [], 1, lrows, self.FILES))
        self.assertEqual(row, expected)


class CppLcovDataTest(unittest.TestCase):
    def build(self, status, out):
        with unittest.mock.patch.object(crap, "cpp_build", return_value=(status, out, None)) as build_mock:
            data, failure = crap.cpp_lcov_data(Path("/root"))
        self.assertEqual(build_mock.call_args, unittest.mock.call(Path("/root"), coverage=True))
        return data, failure

    def test_no_cmake_row(self):
        self.assertEqual(self.build("no-cmake", "b" * 500),
                         (None, core.Row("CRAP[c/cpp]", core.MISSING, "b" * 300, "dnf install cmake")))

    def test_configure_failed_row(self):
        self.assertEqual(self.build("configure-failed", "c" * 500),
                         (None, core.Row("CRAP[c/cpp]", core.FAIL, "c" * 300)))

    def pipeline(self, results):
        calls = []

        def fake_run(cmd, cwd, timeout=None, limit=None):
            calls.append((cmd, cwd, timeout))
            return results.pop(0)

        with tempfile.TemporaryDirectory() as tmp:
            build = Path(tmp) / "build"
            build.mkdir()
            with unittest.mock.patch.object(crap, "cpp_build", return_value=("ok", "", build)), \
                    unittest.mock.patch.object(crap, "run", side_effect=fake_run), \
                    unittest.mock.patch.object(crap.shutil, "rmtree") as rmtree_mock:
                data, failure = crap.cpp_lcov_data(Path("/root"))
        return data, failure, calls, build, rmtree_mock

    def test_ctest_arguments_and_failure_row(self):
        data, failure, calls, build, rmtree_mock = self.pipeline([(1, "t" * 500)])
        self.assertEqual(calls[0], (["ctest", "--test-dir", str(build), "--output-on-failure"],
                                    Path("/root"), 1800))
        self.assertEqual((data, failure),
                         (None, core.Row("CRAP[c/cpp]", core.FAIL, f"тесты не прошли: {'t' * 300}")))
        self.assertEqual(rmtree_mock.call_args, unittest.mock.call(build, ignore_errors=True))

    def test_lcov_arguments_and_failure_row(self):
        data, failure, calls, build, _ = self.pipeline([(0, ""), (1, "l" * 500)])
        cmd, cwd, timeout = calls[1]
        self.assertEqual(cmd[:5], ["lcov", "--capture", "--directory", str(build), "--output-file"])
        self.assertEqual(Path(cmd[5]).name, "cov.lcov")
        self.assertEqual((cwd, timeout), (Path("/root"), 600))
        self.assertEqual((data, failure),
                         (None, core.Row("CRAP[c/cpp]", core.FAIL, f"lcov rc=1: {'l' * 300}")))

    def test_missing_lcov_row(self):
        data, failure, _, _, _ = self.pipeline([(0, ""), (0, "no file")])
        self.assertEqual((data, failure), (None, core.Row("CRAP[c/cpp]", core.FAIL, "lcov rc=0: no file")))

    def test_report_is_parsed(self):
        with tempfile.TemporaryDirectory() as tmp:
            build = Path(tmp) / "build"
            build.mkdir()
            (build / "cov.lcov").write_text("SF:a.cpp\nDA:1,1\n", encoding="utf-8")
            with unittest.mock.patch.object(crap, "cpp_build", return_value=("ok", "", build)), \
                    unittest.mock.patch.object(crap, "run", return_value=(0, "")), \
                    unittest.mock.patch.object(crap.shutil, "rmtree"):
                result = crap.cpp_lcov_data(Path("/root"))
        self.assertEqual(result, ({"a.cpp": {1: 1}}, None))


if __name__ == "__main__":
    unittest.main()
