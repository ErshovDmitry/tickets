"""Unit-тесты гейтов CRAP пакета code_gates: разбор покрытия и строки отчёта."""

import tempfile
import unittest
import unittest.mock
from pathlib import Path

try:
    from .gate_loader import load
except ImportError:
    from gate_loader import load

core, crap = load("core"), load("crap")


class CrapRowTest(unittest.TestCase):
    def test_fail_warn_ok_branches(self):
        files = [Path("a.py")]
        fail = crap.crap_row("CRAP[go]", ["a.go:1 CRAP=142"], 1, [], files)
        warn = crap.crap_row("CRAP[go]", [], 0, [], files)
        ok = crap.crap_row("CRAP[go]", [], 3, [], files)
        self.assertEqual((fail.status, fail.detail), (core.FAIL, "выше 30: a.go:1 CRAP=142"))
        self.assertEqual(warn.status, core.WARN)
        self.assertIn("0 функций с покрытием", warn.detail)
        self.assertEqual((ok.status, ok.detail), (core.OK, "функций проверено: 3"))

    def test_zero_checked_without_files_is_ok(self):
        row = crap.crap_row("CRAP[go]", [], 0, [], [])
        self.assertEqual(row.status, core.OK)


class PythonCrapBadTest(unittest.TestCase):
    def test_reports_complex_uncovered_block_only(self):
        report = {"files": {"a.py": {"executed_lines": [1, 2], "missing_lines": [3, 4]}}}
        complexities = {"a.py": [{"name": "f", "lineno": 1, "endline": 4, "complexity": 30},
                                 {"name": "g", "lineno": 50, "endline": 60, "complexity": 5}]}
        bad, checked = crap.python_crap_bad(report, complexities, Path("/root"))
        self.assertEqual((bad, checked), (["a.py:1 f CRAP=142"], 1))

    def test_covered_block_is_not_reported(self):
        report = {"files": {"a.py": {"executed_lines": [1, 2], "missing_lines": []}}}
        complexities = {"a.py": [{"name": "f", "lineno": 1, "endline": 2, "complexity": 30}]}
        self.assertEqual(crap.python_crap_bad(report, complexities, Path("/root")), ([], 1))

    def test_unknown_file_is_skipped(self):
        report = {"files": {}}
        complexities = {"a.py": [{"name": "f", "lineno": 1, "endline": 4, "complexity": 30}]}
        self.assertEqual(crap.python_crap_bad(report, complexities, Path("/root")), ([], 0))


class GoCrapBadTest(unittest.TestCase):
    def test_zero_statement_function_is_skipped(self):
        blocks = {"a.go": [(1, 10, 0, 0)]}
        lrows = [("a.go", 1, 10, 30, 10, 10)]
        self.assertEqual(crap.go_crap_bad(blocks, lrows, Path("/root")), ([], 0))

    def test_uncovered_function_is_reported(self):
        blocks = {"a.go": [(1, 10, 4, 1), (11, 20, 4, 0)]}
        lrows = [("a.go", 1, 20, 30, 20, 20), ("a.go", 1, 10, 2, 10, 10), ("zz.go", 1, 5, 3, 5, 5)]
        bad, checked = crap.go_crap_bad(blocks, lrows, Path("/root"))
        self.assertEqual((bad, checked), (["a.go:1 CRAP=142 CCN=30"], 2))


class LcovTest(unittest.TestCase):
    def test_parse_lcov_skips_malformed_lines(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "cov.lcov"
            path.write_text("SF:a.go\nDA:1,1\nDA:2,0\nDA:bad,x\nDA:3\nend_of_record\nSF:b.go\n",
                            encoding="utf-8")
            data = crap.parse_lcov(path)
        self.assertEqual(data, {"a.go": {1: 1, 2: 0}, "b.go": {}})

    def test_lcov_crap_bad(self):
        data = {"a.go": {1: 1, 2: 0}}
        bad, checked = crap.lcov_crap_bad(data, [("a.go", 1, 2, 30, 2, 2)], Path("/root"))
        self.assertEqual((bad, checked), (["a.go:1 CRAP=142 CCN=30"], 1))
        self.assertEqual(crap.lcov_crap_bad(data, [("zz.go", 1, 2, 30, 2, 2)], Path("/root")), ([], 0))


class CoverageCommandTest(unittest.TestCase):
    def test_coverage_binary(self):
        with unittest.mock.patch.object(crap, "which", return_value=True):
            self.assertEqual(crap.coverage_command(Path(".")), ["coverage"])

    def test_pytest_venv_with_coverage(self):
        with unittest.mock.patch.object(crap, "which", return_value=False), \
                unittest.mock.patch.object(crap, "venv_python", return_value="/venv/python"), \
                unittest.mock.patch.object(crap, "run", return_value=(0, "")):
            self.assertEqual(crap.coverage_command(Path(".")), ["/venv/python", "-m", "coverage"])

    def test_nothing_available(self):
        with unittest.mock.patch.object(crap, "which", return_value=False), \
                unittest.mock.patch.object(crap, "venv_python", return_value=None):
            self.assertIsNone(crap.coverage_command(Path(".")))


class CrapGateTest(unittest.TestCase):
    def test_gate_crap_dispatches_by_stack(self):
        rows = crap.gate_crap(Path("."), ["bash", "unknown"], [])
        self.assertEqual([(row.gate, row.status) for row in rows], [("CRAP[bash]", core.SKIP)])
        self.assertEqual(crap.gate_crap(Path("."), [], []), [])

    def test_gate_crap_python_missing_tools(self):
        with unittest.mock.patch.object(crap, "which", return_value=False):
            row = crap.gate_crap_python(Path("."), [])
        self.assertEqual((row.status, row.install), (core.MISSING, "pipx install radon"))
        with unittest.mock.patch.object(crap, "which", return_value=True), \
                unittest.mock.patch.object(crap, "coverage_command", return_value=None):
            row = crap.gate_crap_python(Path("."), [])
        self.assertEqual((row.status, row.install), (core.MISSING, "pipx inject pytest coverage"))

    def test_gate_crap_go_rust_cpp_missing_tools(self):
        with unittest.mock.patch.object(crap, "which", return_value=False):
            self.assertEqual(crap.gate_crap_go(Path("."), []).status, core.MISSING)
            self.assertEqual(crap.gate_crap_rust(Path("."), []).status, core.MISSING)
            self.assertEqual(crap.gate_crap_cpp(Path("."), []).status, core.MISSING)

    def test_cpp_lcov_data_without_build(self):
        with unittest.mock.patch.object(crap, "cpp_build", return_value=("no-cmake", "нет cmake", None)):
            data, failure = crap.cpp_lcov_data(Path("."))
        self.assertEqual((data, failure.status, failure.install), (None, core.MISSING, "dnf install cmake"))

    def cpp_lcov(self, results):
        with tempfile.TemporaryDirectory() as tmp:
            build = Path(tmp) / "build"
            build.mkdir()

            def fake_run(cmd, *_args, **_kwargs):
                if "lcov" in cmd[0]:
                    (build / "cov.lcov").write_text("SF:a.cpp\nDA:1,1\n", encoding="utf-8")
                return results.pop(0)

            with unittest.mock.patch.object(crap, "cpp_build", return_value=("ok", "", build)), \
                    unittest.mock.patch.object(crap, "run", side_effect=fake_run):
                return crap.cpp_lcov_data(Path("."))

    def test_cpp_lcov_data_test_failure(self):
        data, failure = self.cpp_lcov([(1, "tests failed")])
        self.assertEqual((data, failure.status), (None, core.FAIL))
        self.assertIn("тесты не прошли", failure.detail)

    def test_cpp_lcov_data_lcov_failure(self):
        data, failure = self.cpp_lcov([(0, ""), (1, "lcov boom")])
        self.assertEqual((data, failure.status), (None, core.FAIL))
        self.assertIn("lcov rc=1", failure.detail)

    def test_cpp_lcov_data_success_and_gate(self):
        data, failure = self.cpp_lcov([(0, ""), (0, "")])
        self.assertEqual((data, failure), ({"a.cpp": {1: 1}}, None))
        with unittest.mock.patch.object(crap, "which", return_value=True), \
                unittest.mock.patch.object(crap, "cpp_lcov_data", return_value=(data, None)), \
                unittest.mock.patch.object(crap, "lizard_functions",
                                           return_value=(0, [("a.cpp", 1, 1, 2, 1, 1)], "")):
            row = crap.gate_crap_cpp(Path("."), [Path("a.cpp")])
        self.assertEqual((row.gate, row.status), ("CRAP[c/cpp]", core.OK))

    def test_lizard_rows_or_row(self):
        with unittest.mock.patch.object(crap, "lizard_functions", return_value=(1, [], "boom")):
            rows, failure = crap.lizard_rows_or_row("CRAP[go]", Path("."), [])
        self.assertEqual((rows, failure.status), ([], core.MISSING))
        with unittest.mock.patch.object(crap, "lizard_functions", return_value=(0, [("a.go", 1, 2, 1, 2, 2)], "")):
            rows, failure = crap.lizard_rows_or_row("CRAP[go]", Path("."), [])
        self.assertEqual((rows, failure), ([("a.go", 1, 2, 1, 2, 2)], None))


if __name__ == "__main__":
    unittest.main()
