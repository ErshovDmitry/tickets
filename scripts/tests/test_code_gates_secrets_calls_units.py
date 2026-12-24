"""Unit-тесты code_gates.gates: секреты и границы модулей — команды, тексты строк, аргументы."""

import hashlib
import json
import tempfile
import unittest
import unittest.mock
from pathlib import Path

try:
    from .gate_loader import load
except ImportError:
    from gate_loader import load

core, gates = load("core"), load("gates")

INSTALL = "скачать релиз gitleaks в ~/.local/bin (github.com/gitleaks/gitleaks/releases)"


class CodeLeaksTest(unittest.TestCase):
    def test_item_without_file_key_is_rejected(self):
        self.assertEqual(gates.code_leaks([{}]), [])

    def test_known_extensions_and_skip_dirs(self):
        raw = [{"File": "a.py"}, {"File": "b.md"}, {"File": "vendor/c.py"}, {"File": "d.go"}]
        self.assertEqual(gates.code_leaks(raw), [{"File": "a.py"}, {"File": "d.go"}])


class AllowedSecretDigestTest(unittest.TestCase):
    def test_line_is_selected_by_start_line(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "a.py").write_text("first\nsecond\n", encoding="utf-8")
            item = {"File": "a.py", "StartLine": 1}
            first = hashlib.sha256(b"first").hexdigest()
            second = hashlib.sha256(b"second").hexdigest()
            with unittest.mock.patch.object(gates, "SECRET_LINE_ALLOW", {first: "x"}):
                self.assertTrue(gates.allowed_secret_digest(root, item))
            with unittest.mock.patch.object(gates, "SECRET_LINE_ALLOW", {second: "x"}):
                self.assertFalse(gates.allowed_secret_digest(root, item))

    def test_file_is_read_as_utf8(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "a.py").write_text("TOKEN\n", encoding="utf-8")
            with unittest.mock.patch.object(gates.Path, "read_text", return_value="TOKEN\n") as read_mock, \
                    unittest.mock.patch.object(gates, "SECRET_LINE_ALLOW", {}):
                gates.allowed_secret_digest(root, {"File": "a.py", "StartLine": 1})
        self.assertEqual(read_mock.call_args, unittest.mock.call(encoding="utf-8"))

    def test_two_allowed_leaks_are_counted(self):
        leaks = [{"File": "a.py", "StartLine": 1}, {"File": "b.py", "StartLine": 1}]
        with unittest.mock.patch.object(gates, "allowed_secret_digest", return_value=True):
            kept, allowed = gates.split_allowed_leaks(Path("."), leaks)
        self.assertEqual((kept, allowed), ([], 2))


class ReadGitleaksReportTest(unittest.TestCase):
    def report(self, result, payload=None):
        calls = []

        def fake_run(cmd, cwd, timeout=None, limit=None):
            calls.append((cmd, cwd, timeout))
            if payload is not None:
                Path(cmd[cmd.index("--report-path") + 1]).write_text(payload, encoding="utf-8")
            return result

        with unittest.mock.patch.object(gates, "run", side_effect=fake_run):
            raw, failure = gates.read_gitleaks_report(Path("/root"))
        return raw, failure, calls

    def test_command_arguments_and_report_path(self):
        raw, failure, calls = self.report((0, ""), payload="[]")
        self.assertEqual((raw, failure), ([], None))
        cmd, cwd, timeout = calls[0]
        self.assertEqual(cmd[:8], ["gitleaks", "detect", "--no-git", "--no-banner", "--redact",
                                   "--report-format", "json", "--report-path"])
        self.assertEqual(Path(cmd[8]).name, "leaks.json")
        self.assertEqual(cmd[9:], ["--exit-code", "0"])
        self.assertEqual((cwd, timeout), (Path("/root"), 600))

    def test_missing_report_row_keeps_last_300_characters(self):
        _, failure, _ = self.report((1, "g" * 500))
        self.assertEqual(failure, core.Row("секреты", core.FAIL, f"gitleaks rc=1: {'g' * 300}"))

    def test_broken_json_row(self):
        _, failure, _ = self.report((0, ""), payload="{broken")
        self.assertEqual((failure.gate, failure.status), ("секреты", core.FAIL))
        self.assertTrue(failure.detail.startswith("отчёт gitleaks не читается: "), failure.detail)

    def test_empty_report_is_empty_list(self):
        raw, failure, _ = self.report((0, ""), payload="")
        self.assertEqual((raw, failure), ([], None))

    def test_report_is_read_as_utf8(self):
        with unittest.mock.patch.object(gates.Path, "read_text", return_value="[]") as read_mock, \
                unittest.mock.patch.object(gates, "run", side_effect=lambda cmd, *_a, **_k: (
                    Path(cmd[cmd.index("--report-path") + 1]).write_text("[]", encoding="utf-8"), (0, ""))[1]):
            raw, failure = gates.read_gitleaks_report(Path("/root"))
        self.assertEqual((raw, failure), ([], None))
        self.assertEqual(read_mock.call_args, unittest.mock.call(encoding="utf-8"))


class GateSecretsRowsTest(unittest.TestCase):
    def row_for(self, raw, leaks, allowed=0):
        with unittest.mock.patch.object(gates, "which", return_value=True) as which_mock, \
                unittest.mock.patch.object(gates, "read_gitleaks_report", return_value=(raw, None)) as report_mock, \
                unittest.mock.patch.object(gates, "split_allowed_leaks", return_value=(leaks, allowed)):
            row = gates.gate_secrets(Path("/root"))
        self.assertEqual(which_mock.call_args, unittest.mock.call("gitleaks"))
        self.assertEqual(report_mock.call_args, unittest.mock.call(Path("/root")))
        return row

    def test_missing_tool_row(self):
        with unittest.mock.patch.object(gates, "which", return_value=False):
            row = gates.gate_secrets(Path("/root"))
        self.assertEqual(row, core.Row("секреты", core.MISSING, "нет gitleaks", INSTALL))

    def test_clean_row_without_tails(self):
        self.assertEqual(self.row_for([], []), core.Row("секреты", core.OK, "утечек не найдено"))

    def test_skipped_outside_code_is_counted(self):
        raw = [{"File": "a.md"}, {"File": "b.txt"}]
        self.assertEqual(self.row_for(raw, []),
                         core.Row("секреты", core.OK, "утечек не найдено (вне кода пропущено: 2)"))

    def test_allowed_false_positives_are_counted(self):
        self.assertEqual(self.row_for([], [], allowed=1), core.Row(
            "секреты", core.OK, "утечек не найдено (по sha256 строки исключено false-positive: 1)"))

    def test_skipped_counts_only_non_code_items(self):
        raw = [{"File": "a.md"}, {"File": "b.py"}]
        with unittest.mock.patch.object(gates, "which", return_value=True), \
                unittest.mock.patch.object(gates, "read_gitleaks_report", return_value=(raw, None)), \
                unittest.mock.patch.object(gates, "split_allowed_leaks", return_value=([], 1)):
            row = gates.gate_secrets(Path("/root"))
        self.assertEqual(row, core.Row(
            "секреты", core.OK,
            "утечек не найдено (вне кода пропущено: 1) (по sha256 строки исключено false-positive: 1)"))

    def test_fail_row_lists_first_eight_leaks(self):
        leaks = [{"File": f"f{index}.py", "StartLine": index, "RuleID": "generic"} for index in range(9)]
        head = "; ".join(f"f{index}.py:{index} generic" for index in range(8))
        self.assertEqual(self.row_for(leaks, leaks),
                         core.Row("секреты", core.FAIL, f"находок: 9 — {head}"))


class GateArchCallsTest(unittest.TestCase):
    def test_skip_rows(self):
        self.assertEqual(gates.gate_arch(Path("."), ["go"]),
                         core.Row("границы", core.SKIP, "для этого стека нет конфига границ"))
        with tempfile.TemporaryDirectory() as tmp:
            row = gates.gate_arch(Path(tmp), ["python"])
        self.assertEqual(row, core.Row("границы", core.SKIP,
                                       "границы модулей не заданы (нет конфига import-linter)"))

    def test_missing_tool_row(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / ".importlinter").write_text("x\n", encoding="utf-8")
            with unittest.mock.patch.object(gates, "which", return_value=False) as which_mock:
                row = gates.gate_arch(root, ["python"])
        self.assertEqual(which_mock.call_args, unittest.mock.call("lint-imports"))
        self.assertEqual(row, core.Row("границы", core.MISSING, "нет import-linter",
                                       "pipx install import-linter"))

    def test_run_arguments_and_ok_row(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / ".importlinter").write_text("x\n", encoding="utf-8")
            with unittest.mock.patch.object(gates, "which", return_value=True), \
                    unittest.mock.patch.object(gates, "run", return_value=(0, "")) as run_mock:
                row = gates.gate_arch(root, ["python"])
        self.assertEqual(run_mock.call_args, unittest.mock.call(["lint-imports"], root, 600))
        self.assertEqual(row, core.Row("границы", core.OK, "import-linter: нарушений нет"))

    def test_fail_row_keeps_last_400_characters(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / ".importlinter").write_text("x\n", encoding="utf-8")
            with unittest.mock.patch.object(gates, "which", return_value=True), \
                    unittest.mock.patch.object(gates, "run", return_value=(1, "q" * 600)):
                row = gates.gate_arch(root, ["python"])
        self.assertEqual(row, core.Row("границы", core.FAIL, "q" * 400))

    def test_pyproject_is_read_as_utf8_with_replace(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "pyproject.toml").write_text("[tool.importlinter]\n", encoding="utf-8")
            with unittest.mock.patch.object(gates.Path, "read_text",
                                           return_value="[tool.importlinter]\n") as read_mock, \
                    unittest.mock.patch.object(gates, "which", return_value=False):
                gates.gate_arch(root, ["python"])
        self.assertEqual(read_mock.call_args, unittest.mock.call(encoding="utf-8", errors="replace"))


if __name__ == "__main__":
    unittest.main()
