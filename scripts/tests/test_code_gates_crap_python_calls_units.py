"""Unit-тесты code_gates.crap: покрытие python, аргументы команд и тексты строк."""

import json
import unittest
import unittest.mock
from pathlib import Path

try:
    from .gate_loader import load
except ImportError:
    from gate_loader import load

core, crap = load("core"), load("crap")


class CoverageCommandCallsTest(unittest.TestCase):
    def test_which_receives_coverage(self):
        with unittest.mock.patch.object(crap, "which", return_value=True) as which_mock:
            result = crap.coverage_command(Path("/root"))
        self.assertEqual(result, ["coverage"])
        self.assertEqual(which_mock.call_args, unittest.mock.call("coverage"))

    def test_probe_command_arguments(self):
        with unittest.mock.patch.object(crap, "which", return_value=False), \
                unittest.mock.patch.object(crap, "venv_python", return_value="/venv/python") as venv_mock, \
                unittest.mock.patch.object(crap, "run", return_value=(0, "")) as run_mock:
            result = crap.coverage_command(Path("/root"))
        self.assertEqual(result, ["/venv/python", "-m", "coverage"])
        self.assertEqual(venv_mock.call_args, unittest.mock.call("pytest"))
        self.assertEqual(run_mock.call_args, unittest.mock.call(
            ["/venv/python", "-c", "import coverage"], Path("/root"), 120))

    def test_probe_failure_returns_none(self):
        with unittest.mock.patch.object(crap, "which", return_value=False), \
                unittest.mock.patch.object(crap, "venv_python", return_value="/venv/python"), \
                unittest.mock.patch.object(crap, "run", return_value=(1, "")):
            self.assertIsNone(crap.coverage_command(Path("/root")))

    def test_without_venv_probe_is_skipped(self):
        with unittest.mock.patch.object(crap, "which", return_value=False), \
                unittest.mock.patch.object(crap, "venv_python", return_value=None), \
                unittest.mock.patch.object(crap, "run") as run_mock:
            self.assertIsNone(crap.coverage_command(Path("/root")))
        run_mock.assert_not_called()


class PythonCoverageReportTest(unittest.TestCase):
    def report(self, results, payload=None):
        calls = []

        def fake_run(*args, **kwargs):
            calls.append((args, kwargs))
            rc, out = results.pop(0)
            if payload is not None and len(calls) == 2:
                cmd = args[0]
                Path(cmd[cmd.index("-o") + 1]).write_text(payload, encoding="utf-8")
            return rc, out

        with unittest.mock.patch.object(crap, "run", side_effect=fake_run):
            result = crap.python_coverage_report(Path("/root"), ["coverage"])
        return result, calls

    def test_command_arguments(self):
        _, calls = self.report([(0, ""), (1, "boom")])
        self.assertEqual(calls[0], ((["coverage", "run", "-m", "pytest", "-q"], Path("/root")),
                                    {"limit": None}))
        args, kwargs = calls[1]
        self.assertEqual(args[0][:2], ["coverage", "json"])
        self.assertEqual(args[0][2], "-o")
        self.assertEqual(Path(args[0][3]).name, "cov.json")
        self.assertEqual(args[1:], (Path("/root"), 300))
        self.assertEqual(kwargs, {})

    def test_failed_tests_row(self):
        result, _ = self.report([(1, "t" * 500)])
        self.assertEqual(result, (None, f"тесты не прошли: {'t' * 300}"))

    def test_json_error_row(self):
        result, _ = self.report([(0, ""), (1, "j" * 500)])
        self.assertEqual(result, (None, f"coverage json rc=1: {'j' * 300}"))

    def test_missing_json_file_row(self):
        result, _ = self.report([(0, ""), (0, "no file")])
        self.assertEqual(result, (None, "coverage json rc=0: no file"))

    def test_report_is_parsed(self):
        payload = json.dumps({"files": {"a.py": {"executed_lines": [1]}}})
        result, _ = self.report([(0, ""), (0, "")], payload=payload)
        self.assertEqual(result, ({"files": {"a.py": {"executed_lines": [1]}}}, ""))

    def test_report_is_read_as_utf8(self):
        payload = json.dumps({"files": {}})

        def fake_run(cmd, cwd, timeout=None, limit=None):
            if "-o" in cmd:
                Path(cmd[cmd.index("-o") + 1]).write_text(payload, encoding="utf-8")
            return 0, ""

        with unittest.mock.patch.object(crap.Path, "read_text", return_value=payload) as read_mock, \
                unittest.mock.patch.object(crap, "run", side_effect=fake_run):
            result = crap.python_coverage_report(Path("/root"), ["coverage"])
        self.assertEqual(result, ({"files": {}}, ""))
        self.assertEqual(read_mock.call_args, unittest.mock.call(encoding="utf-8"))


class PythonCrapBadTest(unittest.TestCase):
    REPORT = {"files": {"a.py": {"executed_lines": [1, 2], "missing_lines": [3]}}}

    def blocks(self, **fields):
        return {"a.py": [{"name": "f", **fields}]}

    def test_bad_entry_text_and_checked(self):
        bad, checked = crap.python_crap_bad(self.REPORT, self.blocks(lineno=1, endline=3, complexity=30),
                                            Path("."))
        value = core.crap(30, 2 / 3)
        self.assertEqual((bad, checked), ([f"a.py:1 f CRAP={value:.0f}"], 1))

    def test_exact_limit_is_not_bad(self):
        report = {"files": {"a.py": {"executed_lines": [1, 2], "missing_lines": []}}}
        bad, checked = crap.python_crap_bad(report, self.blocks(lineno=1, endline=2, complexity=30), Path("."))
        self.assertEqual((bad, checked), ([], 1))

    def test_uncovered_block_does_not_stop_scan(self):
        blocks = {"a.py": [{"name": "g", "lineno": 10, "endline": 12, "complexity": 30},
                           {"name": "f", "lineno": 1, "endline": 3, "complexity": 30}]}
        bad, checked = crap.python_crap_bad(self.REPORT, blocks, Path("."))
        value = core.crap(30, 2 / 3)
        self.assertEqual((bad, checked), ([f"a.py:1 f CRAP={value:.0f}"], 1))

    def test_unknown_file_is_skipped(self):
        blocks = {"b.py": [{"name": "f", "lineno": 1, "endline": 3, "complexity": 30}]}
        self.assertEqual(crap.python_crap_bad(self.REPORT, blocks, Path(".")), ([], 0))

    def test_report_without_files_is_skipped(self):
        blocks = self.blocks(lineno=1, endline=3, complexity=30)
        self.assertEqual(crap.python_crap_bad({}, blocks, Path(".")), ([], 0))

    def test_single_line_range_is_inclusive(self):
        bad, checked = crap.python_crap_bad(self.REPORT, self.blocks(lineno=2, endline=2, complexity=30),
                                            Path("."))
        self.assertEqual((bad, checked), ([], 1))

    def test_missing_line_only_block(self):
        bad, checked = crap.python_crap_bad(self.REPORT, self.blocks(lineno=3, endline=3, complexity=30),
                                            Path("."))
        value = core.crap(30, 0.0)
        self.assertEqual((bad, checked), ([f"a.py:3 f CRAP={value:.0f}"], 1))

    def test_block_without_line_numbers(self):
        blocks = {"a.py": [{"name": "f", "complexity": 30}]}
        self.assertEqual(crap.python_crap_bad(self.REPORT, blocks, Path(".")), ([], 0))

    def test_block_without_complexity(self):
        report = {"files": {"a.py": {"executed_lines": [1], "missing_lines": []}}}
        blocks = {"a.py": [{"name": "f", "lineno": 1, "endline": 1}]}
        self.assertEqual(crap.python_crap_bad(report, blocks, Path(".")), ([], 1))

    def test_absolute_path_is_matched_by_relative_key(self):
        report = {"files": {"pkg/a.py": {"executed_lines": [], "missing_lines": [1]}}}
        blocks = {"/root/a.py": [{"name": "f", "lineno": 1, "endline": 1, "complexity": 30}]}
        bad, checked = crap.python_crap_bad(report, blocks, Path("/root"))
        value = core.crap(30, 0.0)
        self.assertEqual((bad, checked), ([f"/root/a.py:1 f CRAP={value:.0f}"], 1))

    def test_two_blocks_are_counted(self):
        blocks = {"a.py": [{"name": "f", "lineno": 1, "endline": 1, "complexity": 1},
                           {"name": "g", "lineno": 2, "endline": 2, "complexity": 1}]}
        bad, checked = crap.python_crap_bad(self.REPORT, blocks, Path("."))
        self.assertEqual((bad, checked), ([], 2))


class GateCrapPythonTest(unittest.TestCase):
    FILES = [Path("/root/a.py")]

    def test_missing_radon_row(self):
        with unittest.mock.patch.object(crap, "which", return_value=False) as which_mock:
            row = crap.gate_crap_python(Path("/root"), self.FILES)
        self.assertEqual(which_mock.call_args, unittest.mock.call("radon"))
        self.assertEqual(row, core.Row("CRAP[python]", core.MISSING, "нет radon", "pipx install radon"))

    def test_missing_coverage_row(self):
        with unittest.mock.patch.object(crap, "which", return_value=True), \
                unittest.mock.patch.object(crap, "coverage_command", return_value=None) as command_mock:
            row = crap.gate_crap_python(Path("/root"), self.FILES)
        self.assertEqual(command_mock.call_args, unittest.mock.call(Path("/root")))
        self.assertEqual(row, core.Row("CRAP[python]", core.MISSING, "нет coverage.py",
                                       "pipx inject pytest coverage"))

    def test_coverage_error_row(self):
        with unittest.mock.patch.object(crap, "which", return_value=True), \
                unittest.mock.patch.object(crap, "coverage_command", return_value=["coverage"]), \
                unittest.mock.patch.object(crap, "python_coverage_report",
                                           return_value=(None, "boom")) as report_mock:
            row = crap.gate_crap_python(Path("/root"), self.FILES)
        self.assertEqual(report_mock.call_args, unittest.mock.call(Path("/root"), ["coverage"]))
        self.assertEqual(row, core.Row("CRAP[python]", core.FAIL, "boom"))

    def test_radon_command_arguments(self):
        with unittest.mock.patch.object(crap, "which", return_value=True), \
                unittest.mock.patch.object(crap, "coverage_command", return_value=["coverage"]), \
                unittest.mock.patch.object(crap, "python_coverage_report", return_value=({"files": {}}, "")), \
                unittest.mock.patch.object(crap, "run", return_value=(0, "{}")) as run_mock:
            row = crap.gate_crap_python(Path("/root"), self.FILES)
        self.assertEqual(run_mock.call_args, unittest.mock.call(
            ["radon", "cc", "--json", "/root/a.py"], Path("/root"), 300, limit=None))
        self.assertEqual(row, core.Row("CRAP[python]", core.OK, "функций проверено: 0"))

    def test_radon_error_row(self):
        with unittest.mock.patch.object(crap, "which", return_value=True), \
                unittest.mock.patch.object(crap, "coverage_command", return_value=["coverage"]), \
                unittest.mock.patch.object(crap, "python_coverage_report", return_value=({"files": {}}, "")), \
                unittest.mock.patch.object(crap, "run", return_value=(2, "r" * 500)):
            row = crap.gate_crap_python(Path("/root"), self.FILES)
        self.assertEqual(row, core.Row("CRAP[python]", core.FAIL, f"radon rc=2: {'r' * 300}"))

    def test_crap_bad_arguments(self):
        with unittest.mock.patch.object(crap, "which", return_value=True), \
                unittest.mock.patch.object(crap, "coverage_command", return_value=["coverage"]), \
                unittest.mock.patch.object(crap, "python_coverage_report", return_value=({"files": {}}, "")), \
                unittest.mock.patch.object(crap, "run", return_value=(0, "{}")), \
                unittest.mock.patch.object(crap, "python_crap_bad", return_value=([], 3)) as bad_mock:
            row = crap.gate_crap_python(Path("/root"), self.FILES)
        self.assertEqual(bad_mock.call_args, unittest.mock.call({"files": {}}, {}, Path("/root")))
        self.assertEqual(row, core.Row("CRAP[python]", core.OK, "функций проверено: 3"))

    def test_bad_row_lists_first_ten(self):
        radon = json.dumps({"a.py": [{"name": f"f{index}", "lineno": 1, "endline": 3, "complexity": 30}
                                     for index in range(12)]})
        report = {"files": {"a.py": {"executed_lines": [1], "missing_lines": [2, 3]}}}
        with unittest.mock.patch.object(crap, "which", return_value=True), \
                unittest.mock.patch.object(crap, "coverage_command", return_value=["coverage"]), \
                unittest.mock.patch.object(crap, "python_coverage_report", return_value=(report, "")), \
                unittest.mock.patch.object(crap, "run", return_value=(0, radon)):
            row = crap.gate_crap_python(Path("/root"), self.FILES)
        value = core.crap(30, 1 / 3)
        items = "; ".join(f"a.py:1 f{index} CRAP={value:.0f}" for index in range(10))
        self.assertEqual(row, core.Row("CRAP[python]", core.FAIL,
                                       f"выше {core.CRAP_LIMIT:.0f}: {items}"))


if __name__ == "__main__":
    unittest.main()
