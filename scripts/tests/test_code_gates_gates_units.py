"""Unit-тесты статических гейтов code_gates: размер, комментарии, функции, секреты, границы."""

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


class GateSizeTest(unittest.TestCase):
    def sized(self, name, lines):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            path = root / name
            path.write_text("\n".join(["x"] * lines), encoding="utf-8")
            return gates.gate_size(root, [path])

    def test_ok_below_warn_threshold(self):
        row = self.sized("s.py", 10)
        self.assertEqual((row.status, row.detail), (core.OK, "файлов проверено: 1"))

    def test_warn_and_fail_thresholds(self):
        warn = self.sized("w.py", core.FILE_WARN_LINES + 1)
        fail = self.sized("b.py", core.FILE_FAIL_LINES + 1)
        self.assertEqual(warn.status, core.WARN)
        self.assertIn(f"порог {core.FILE_WARN_LINES}", warn.detail)
        self.assertEqual(fail.status, core.FAIL)
        self.assertIn(f"порог {core.FILE_FAIL_LINES}", fail.detail)

    def test_bash_thresholds_are_separate(self):
        self.assertEqual(self.sized("s.sh", core.BASH_FILE_WARN_LINES).status, core.OK)
        self.assertEqual(self.sized("s.sh", core.BASH_FILE_WARN_LINES + 1).status, core.WARN)
        self.assertEqual(self.sized("s.sh", core.BASH_FILE_FAIL_LINES + 1).status, core.FAIL)


class CommentHelpersTest(unittest.TestCase):
    def test_hash_comments(self):
        self.assertEqual(gates.comment_body_line("# foo", ".py", False), ("foo", False))
        self.assertEqual(gates.comment_body_line("#!/usr/bin/env python", ".py", False), (None, False))
        self.assertEqual(gates.comment_body_line("X = 1", ".py", False), (None, False))

    def test_slash_comments(self):
        self.assertEqual(gates.comment_body_line("// x", ".go", False), ("x", False))
        self.assertEqual(gates.comment_body_line("//! doc", ".rs", False), ("doc", False))
        self.assertEqual(gates.comment_body_line("/* start", ".go", False), ("start", True))
        self.assertEqual(gates.comment_body_line("* more */", ".go", True), ("more */", False))
        self.assertEqual(gates.comment_body_line("// x", ".txt", False), (None, False))

    def test_linter_directives(self):
        self.assertTrue(gates.is_linter_directive("go:build linux", ".go"))
        self.assertTrue(gates.is_linter_directive("shellcheck disable=SC1", ".sh"))
        self.assertFalse(gates.is_linter_directive("shellcheck disable=SC1", ".go"))
        self.assertFalse(gates.is_linter_directive("shellcheckfoo", ".sh"))
        self.assertFalse(gates.is_linter_directive("plain", ".py"))


class CommentViolationsTest(unittest.TestCase):
    def violations(self, name, text):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / name
            path.write_text(text, encoding="utf-8")
            return gates.comment_violations(path)

    def test_bare_comment_is_reported_and_why_block_continues(self):
        found = self.violations("a.py", "# bare\n# WHY: reason\n# continuation\nX = 1\n# after code\n")
        self.assertEqual(found, [(1, "# bare"), (5, "# after code")])

    def test_todo_needs_ticket_reference(self):
        self.assertEqual(self.violations("a.py", "# TODO fix it\n"), [(1, "# TODO fix it")])
        self.assertEqual(self.violations("a.py", "# TODO T-123 fix it\n"), [])

    def test_go_directives_and_block_comments(self):
        found = self.violations("a.go", "//go:build linux\n// bare\n/* WHY: block\n more\n*/\npackage x\n")
        self.assertEqual(found, [(2, "// bare")])


class GateCommentsTest(unittest.TestCase):
    def row_for(self, rel, text):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            path = root / rel
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(text, encoding="utf-8")
            return gates.gate_comments(root, [path])

    def test_disabled_gate_returns_skip(self):
        row = self.row_for("a.py", "# bare\n")
        self.assertEqual((row.gate, row.status), ("комментарии", core.SKIP))

    def test_enabled_gate_flags_bare_and_passes_why(self):
        with unittest.mock.patch.object(gates, "COMMENTS_GATE", True):
            self.assertEqual(self.row_for("a.py", "# bare\n").status, core.FAIL)
            self.assertEqual(self.row_for("a.py", "# WHY: because\n").status, core.OK)

    def test_docs_evidence_prefix_is_excluded(self):
        with unittest.mock.patch.object(gates, "COMMENTS_GATE", True):
            row = self.row_for("docs/evidence/a.py", "# bare\n")
        self.assertEqual(row.status, core.OK)
        self.assertIn("исключено docs/evidence: 1", row.detail)


class FunctionItemsTest(unittest.TestCase):
    def test_warn_and_bad_split(self):
        rows = [("/root/a.py", 1, 10, 3, 20, 20), ("/root/b.py", 1, 90, 3, 90, 90),
                ("/root/c.py", 1, 10, 30, 20, 20), ("/root/d.py", 1, 60, 3, 60, 60),
                ("/root/e.py", 1, 10, 20, 20, 20)]
        warn, bad = gates.function_items(Path("/root"), rows)
        self.assertEqual(warn, ["d.py:1-60 CCN=3 длина=60", "e.py:1-10 CCN=20 длина=20"])
        self.assertEqual(bad, ["b.py:1-90 CCN=3 длина=90", "c.py:1-10 CCN=30 длина=20"])

    def test_relative_path_is_kept(self):
        self.assertEqual(gates.function_items(Path("/root"), [("pkg/a.py", 1, 5, 1, 5, 5)]), ([], []))


class LizardFunctionsTest(unittest.TestCase):
    CSV = ('1,2,10,0,5,"f@1-5@a.py","a.py","f","f",1,5\n'
           "short,row\n"
           '1,x,10,0,5,"g@1-5@a.py","a.py","g","g",1,5\n')

    def test_parses_rows_and_skips_malformed(self):
        with unittest.mock.patch.object(gates, "run", return_value=(0, self.CSV)):
            rc, rows, _ = gates.lizard_functions(Path("."), [Path("a.py")])
        self.assertEqual(rc, 0)
        self.assertEqual(rows, [("a.py", 1, 5, 2, 5, 1)])

    def test_lizard_failure_is_propagated(self):
        with unittest.mock.patch.object(gates, "run", return_value=(2, "boom")):
            rc, rows, out = gates.lizard_functions(Path("."), [Path("a.py")])
        self.assertEqual((rc, rows, out), (2, [], "boom"))


class GateFunctionsTest(unittest.TestCase):
    def test_only_shell_files_are_skipped(self):
        row = gates.gate_functions(Path("."), [Path("a.sh")])
        self.assertEqual((row.gate, row.status), ("функции", core.SKIP))

    def test_missing_lizard_is_not_checked(self):
        with unittest.mock.patch.object(gates, "tool_missing", return_value="нет lizard"):
            row = gates.gate_functions(Path("."), [Path("a.py")])
        self.assertEqual((row.status, row.install), (core.MISSING, "pipx install lizard"))

    def test_lizard_error_is_not_checked(self):
        with unittest.mock.patch.object(gates, "tool_missing", return_value=None), \
                unittest.mock.patch.object(gates, "lizard_functions", return_value=(1, [], "boom")):
            row = gates.gate_functions(Path("."), [Path("a.py")])
        self.assertEqual(row.status, core.MISSING)
        self.assertIn("lizard rc=1", row.detail)

    def rows_for(self, functions):
        with unittest.mock.patch.object(gates, "tool_missing", return_value=None), \
                unittest.mock.patch.object(gates, "lizard_functions", return_value=(0, functions, "")):
            return gates.gate_functions(Path("/root"), [Path("/root/a.py")])

    def test_statuses(self):
        bad = [("/root/a.py", 1, 90, 3, 90, 90)]
        warn = [("/root/a.py", 1, 60, 3, 60, 60)]
        good = [("/root/a.py", 1, 10, 3, 10, 10)]
        self.assertEqual(self.rows_for(bad).status, core.FAIL)
        self.assertEqual(self.rows_for(warn).status, core.WARN)
        self.assertEqual(self.rows_for(good).status, core.OK)
        empty = self.rows_for([])
        self.assertEqual(empty.status, core.WARN)
        self.assertIn("lizard вернул 0 функций", empty.detail)


class SecretsTest(unittest.TestCase):
    def test_code_leaks_filters_extensions_and_skip_dirs(self):
        raw = [{"File": "a.py"}, {"File": "b.md"}, {"File": "vendor/c.py"}, {"File": "d.go"}]
        self.assertEqual(gates.code_leaks(raw), [{"File": "a.py"}, {"File": "d.go"}])

    def digest(self, root, item, allow):
        with unittest.mock.patch.object(gates, "SECRET_LINE_ALLOW", allow):
            return gates.allowed_secret_digest(root, item)

    def test_allowed_secret_digest(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "a.py").write_text("TOKEN = 'x'\n", encoding="utf-8")
            digest = hashlib.sha256(b"TOKEN = 'x'").hexdigest()
            item = {"File": "a.py", "StartLine": 1}
            self.assertTrue(self.digest(root, item, {digest: "false positive"}))
            self.assertFalse(self.digest(root, item, {}))
            self.assertFalse(self.digest(root, {"File": "", "StartLine": 1}, {digest: "x"}))
            self.assertFalse(self.digest(root, {"File": "a.py", "StartLine": "1"}, {digest: "x"}))
            self.assertFalse(self.digest(root, {"File": "a.py", "StartLine": 0}, {digest: "x"}))
            self.assertFalse(self.digest(root, {"File": "a.py", "StartLine": 9}, {digest: "x"}))
            self.assertFalse(self.digest(root, {"File": "gone.py", "StartLine": 1}, {digest: "x"}))

    def test_split_allowed_leaks_counts_excluded(self):
        leaks = [{"File": "a.py", "StartLine": 1}, {"File": "b.py", "StartLine": 1}]
        with unittest.mock.patch.object(gates, "allowed_secret_digest", side_effect=[True, False]):
            kept, allowed = gates.split_allowed_leaks(Path("."), leaks)
        self.assertEqual((kept, allowed), ([leaks[1]], 1))

    def report_run(self, payload):
        def fake_run(cmd, *_args, **_kwargs):
            Path(cmd[cmd.index("--report-path") + 1]).write_text(payload, encoding="utf-8")
            return 0, ""

        return fake_run

    def test_gate_secrets_without_gitleaks(self):
        with unittest.mock.patch.object(gates, "which", return_value=False):
            row = gates.gate_secrets(Path("."))
        self.assertEqual((row.gate, row.status), ("секреты", core.MISSING))
        self.assertIn("gitleaks", row.install)

    def test_gate_secrets_reports_leaks(self):
        payload = json.dumps([{"File": "a.py", "StartLine": 3, "RuleID": "generic"}])
        with unittest.mock.patch.object(gates, "which", return_value=True), \
                unittest.mock.patch.object(gates, "run", side_effect=self.report_run(payload)):
            row = gates.gate_secrets(Path("."))
        self.assertEqual(row.status, core.FAIL)
        self.assertIn("a.py:3 generic", row.detail)

    def test_gate_secrets_clean_and_skipped_outside_code(self):
        payload = json.dumps([{"File": "notes.md", "StartLine": 1, "RuleID": "generic"}])
        with unittest.mock.patch.object(gates, "which", return_value=True), \
                unittest.mock.patch.object(gates, "run", side_effect=self.report_run(payload)):
            row = gates.gate_secrets(Path("."))
        self.assertEqual(row.status, core.OK)
        self.assertIn("вне кода пропущено: 1", row.detail)

    def test_gate_secrets_without_report_and_broken_json(self):
        with unittest.mock.patch.object(gates, "which", return_value=True), \
                unittest.mock.patch.object(gates, "run", return_value=(1, "gitleaks упал")):
            row = gates.gate_secrets(Path("."))
        self.assertEqual(row.status, core.FAIL)
        self.assertIn("gitleaks rc=1", row.detail)
        with unittest.mock.patch.object(gates, "which", return_value=True), \
                unittest.mock.patch.object(gates, "run", side_effect=self.report_run("{broken")):
            row = gates.gate_secrets(Path("."))
        self.assertEqual(row.status, core.FAIL)
        self.assertIn("не читается", row.detail)


class GateArchTest(unittest.TestCase):
    def test_non_python_stack_is_skipped(self):
        row = gates.gate_arch(Path("."), ["go"])
        self.assertEqual((row.gate, row.status), ("границы", core.SKIP))

    def test_python_without_config_is_skipped(self):
        with tempfile.TemporaryDirectory() as tmp:
            row = gates.gate_arch(Path(tmp), ["python"])
        self.assertEqual(row.status, core.SKIP)
        self.assertIn("нет конфига import-linter", row.detail)

    def test_configured_project_needs_tool(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "pyproject.toml").write_text("[tool.importlinter]\n", encoding="utf-8")
            with unittest.mock.patch.object(gates, "which", return_value=False):
                row = gates.gate_arch(root, ["python"])
        self.assertEqual((row.status, row.install), (core.MISSING, "pipx install import-linter"))

    def test_lint_imports_result(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / ".importlinter").write_text("x\n", encoding="utf-8")
            with unittest.mock.patch.object(gates, "which", return_value=True), \
                    unittest.mock.patch.object(gates, "run", return_value=(0, "")):
                self.assertEqual(gates.gate_arch(root, ["python"]).status, core.OK)
            with unittest.mock.patch.object(gates, "which", return_value=True), \
                    unittest.mock.patch.object(gates, "run", return_value=(1, "contract broken")):
                row = gates.gate_arch(root, ["python"])
        self.assertEqual(row.status, core.FAIL)
        self.assertIn("contract broken", row.detail)


if __name__ == "__main__":
    unittest.main()
