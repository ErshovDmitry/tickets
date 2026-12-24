"""Unit-тесты code_gates.gates: тексты строк, границы порогов и аргументы вызовов."""

import tempfile
import unittest
import unittest.mock
from pathlib import Path

try:
    from .gate_loader import load
except ImportError:
    from gate_loader import load

core, gates = load("core"), load("gates")

CSV_ROW = '1,2,10,0,5,"f@1-5@a.py","a.py","f","f",1,5'


class GateSizeRowsTest(unittest.TestCase):
    def sized(self, name, lines):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            path = root / name
            path.write_text("\n".join(["x"] * lines), encoding="utf-8")
            return gates.gate_size(root, [path])

    def many(self, count, lines):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            files = []
            for index in range(count):
                path = root / f"f{index:02d}.py"
                path.write_text("\n".join(["x"] * lines), encoding="utf-8")
                files.append(path)
            return gates.gate_size(root, files)

    def test_exact_thresholds_are_not_violations(self):
        self.assertEqual(self.sized("a.py", core.FILE_WARN_LINES),
                         core.Row("размер файлов", core.OK, "файлов проверено: 1"))
        self.assertEqual(self.sized("a.py", core.FILE_FAIL_LINES).status, core.WARN)
        self.assertEqual(self.sized("a.sh", core.BASH_FILE_FAIL_LINES).status, core.WARN)

    def test_fail_row_lists_first_ten_files(self):
        row = self.many(12, core.FILE_FAIL_LINES + 1)
        items = "; ".join(f"f{index:02d}.py: {core.FILE_FAIL_LINES + 1} строк (порог {core.FILE_FAIL_LINES})"
                          for index in range(10))
        self.assertEqual(row, core.Row("размер файлов", core.FAIL, "длиннее своего порога: " + items))

    def test_warn_row_lists_first_ten_files(self):
        row = self.many(12, core.FILE_WARN_LINES + 1)
        items = "; ".join(f"f{index:02d}.py: {core.FILE_WARN_LINES + 1} строк (порог {core.FILE_WARN_LINES})"
                          for index in range(10))
        self.assertEqual(row, core.Row("размер файлов", core.WARN, "длиннее порога warn: " + items))


class CommentBodyLineTest(unittest.TestCase):
    def test_hash_body_keeps_leading_x(self):
        self.assertEqual(gates.comment_body_line("#X marks", ".py", False), ("X marks", False))

    def test_slash_body_keeps_leading_x(self):
        self.assertEqual(gates.comment_body_line("/*XX body", ".go", False), ("XX body", True))
        self.assertEqual(gates.comment_body_line("//X marks", ".go", False), ("X marks", False))

    def test_block_continuation_strips_leading_star_only(self):
        self.assertEqual(gates.comment_body_line("* tail *", ".go", True), ("tail *", True))
        self.assertEqual(gates.comment_body_line("*X tail", ".go", True), ("X tail", True))

    def test_double_bang_keeps_second_bang(self):
        self.assertEqual(gates.comment_body_line("//!! bang", ".go", False), ("! bang", False))

    def test_code_line_in_slash_file_is_not_a_comment(self):
        self.assertEqual(gates.comment_body_line("package x", ".go", False), (None, False))


class CommentViolationsCallsTest(unittest.TestCase):
    def violations(self, name, text):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / name
            path.write_text(text, encoding="utf-8")
            return gates.comment_violations(path)

    def test_file_is_read_as_utf8_with_replace(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "a.py"
            path.write_text("# bare\n", encoding="utf-8")
            with unittest.mock.patch.object(gates.Path, "read_text", return_value="# bare\n") as read_mock:
                found = gates.comment_violations(path)
        self.assertEqual(found, [(1, "# bare")])
        self.assertEqual(read_mock.call_args, unittest.mock.call(encoding="utf-8", errors="replace"))

    def test_block_comment_body_is_checked(self):
        self.assertEqual(self.violations("a.go", "/*\nbare line\n*/\n"), [(2, "bare line")])

    def test_line_comment_does_not_open_block(self):
        self.assertEqual(self.violations("a.go", "// a\npackage x\n"), [(1, "// a")])

    def test_first_bare_comment_is_reported(self):
        self.assertEqual(self.violations("a.py", "# bare\n"), [(1, "# bare")])

    def test_shellcheck_directive_needs_shell_extension(self):
        self.assertEqual(self.violations("a.sh", "# shellcheck disable=SC1\n"), [])

    def test_long_comment_is_cut_to_120_characters(self):
        raw = "# " + "y" * 200
        self.assertEqual(self.violations("a.py", raw + "\n"), [(1, raw[:120])])


class GateCommentsRowsTest(unittest.TestCase):
    def row_for(self, rel, text):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            path = root / rel
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(text, encoding="utf-8")
            return gates.gate_comments(root, [path])

    def test_disabled_row_text(self):
        self.assertEqual(self.row_for("a.py", "# bare\n"), core.Row(
            "комментарии", core.SKIP,
            "гейт отключён (T-0006): Why-правило не стандарт Go-репозитория"))

    def test_ok_row_without_tail(self):
        with unittest.mock.patch.object(gates, "COMMENTS_GATE", True):
            row = self.row_for("a.py", "# WHY: because\n")
        self.assertEqual(row, core.Row("комментарии", core.OK, "файлов проверено: 1"))

    def test_skipped_count_is_difference(self):
        with unittest.mock.patch.object(gates, "COMMENTS_GATE", True):
            row = self.row_for("docs/evidence/a.py", "# bare\n")
        self.assertEqual(row, core.Row("комментарии", core.OK,
                                       "файлов проверено: 0 (исключено docs/evidence: 1)"))

    def test_fail_row_lists_first_ten_violations(self):
        text = "".join("# bare\n" for _ in range(12))
        with unittest.mock.patch.object(gates, "COMMENTS_GATE", True):
            row = self.row_for("a.py", text)
        items = "; ".join(f"a.py:{num}: # bare" for num in range(1, 11))
        self.assertEqual(row, core.Row("комментарии", core.FAIL,
                                       f"без WHY:/TODO-ссылки (12): {items}"))


class FunctionItemsBoundariesTest(unittest.TestCase):
    def test_exact_thresholds_are_not_violations(self):
        rows = [("/root/a.py", 1, 5, core.CCN_WARN, core.FUNC_WARN_LINES, 5),
                ("/root/b.py", 1, 5, core.CCN_FAIL, core.FUNC_FAIL_LINES, 5)]
        self.assertEqual(gates.function_items(Path("/root"), rows),
                         (["b.py:1-5 CCN=25 длина=80"], []))

    def test_path_outside_root_is_kept_absolute(self):
        warn, bad = gates.function_items(Path("/root"), [("/other/a.py", 1, 5, 1, 60, 60)])
        self.assertEqual((warn, bad), (["/other/a.py:1-5 CCN=1 длина=60"], []))


class LizardFunctionsCallsTest(unittest.TestCase):
    def test_run_arguments(self):
        with unittest.mock.patch.object(gates, "run", return_value=(0, "")) as run_mock:
            gates.lizard_functions(Path("/root"), [Path("/root/a.py")])
        self.assertEqual(run_mock.call_args, unittest.mock.call(
            ["lizard", "--csv", "/root/a.py"], Path("/root"), 600, limit=None))

    def parse(self, out):
        with unittest.mock.patch.object(gates, "run", return_value=(0, out)):
            return gates.lizard_functions(Path("."), [Path("a.py")])

    def test_short_row_does_not_stop_parsing(self):
        rc, rows, _ = self.parse("short,row\n" + CSV_ROW + "\n")
        self.assertEqual((rc, rows), (0, [("a.py", 1, 5, 2, 5, 1)]))

    def test_malformed_row_does_not_stop_parsing(self):
        broken = '1,x,10,0,5,"g@1-5@a.py","a.py","g","g",1,5'
        rc, rows, _ = self.parse(broken + "\n" + CSV_ROW + "\n")
        self.assertEqual((rc, rows), (0, [("a.py", 1, 5, 2, 5, 1)]))


class GateFunctionsRowsTest(unittest.TestCase):
    def rows_for(self, functions, files=None):
        files = files or [Path("/root/a.py")]
        with unittest.mock.patch.object(gates, "tool_missing", return_value=None), \
                unittest.mock.patch.object(gates, "lizard_functions", return_value=(0, functions, "")) as mock:
            row = gates.gate_functions(Path("/root"), files)
        self.assertEqual(mock.call_args, unittest.mock.call(Path("/root"), files))
        return row

    def test_shell_only_row_text(self):
        self.assertEqual(gates.gate_functions(Path("."), [Path("a.sh")]), core.Row(
            "функции", core.SKIP, "только .sh/.bash: lizard не анализирует shell"))

    def test_missing_tool_arguments_and_row(self):
        with unittest.mock.patch.object(gates, "tool_missing", return_value="нет lizard") as tool_mock:
            row = gates.gate_functions(Path("/root"), [Path("/root/a.py")])
        self.assertEqual(tool_mock.call_args, unittest.mock.call("lizard"))
        self.assertEqual(row, core.Row("функции", core.MISSING, "нет lizard", "pipx install lizard"))

    def test_lizard_error_row_keeps_last_200_characters(self):
        with unittest.mock.patch.object(gates, "tool_missing", return_value=None), \
                unittest.mock.patch.object(gates, "lizard_functions", return_value=(2, [], "z" * 500)):
            row = gates.gate_functions(Path("/root"), [Path("/root/a.py")])
        self.assertEqual(row, core.Row("функции", core.MISSING, f"lizard rc=2: {'z' * 200}",
                                       "pipx install lizard"))

    def test_fail_row_lists_first_ten_functions(self):
        functions = [("/root/a.py", 1, 90, 3, 90, 90) for _ in range(12)]
        row = self.rows_for(functions)
        items = "; ".join(f"a.py:1-90 CCN=3 длина=90" for _ in range(10))
        self.assertEqual(row, core.Row(
            "функции", core.FAIL,
            f"функций проверено: 12; длина>{core.FUNC_FAIL_LINES} или CCN>{core.CCN_FAIL}: {items}"))

    def test_warn_row_lists_first_ten_functions(self):
        functions = [("/root/a.py", 1, 60, 3, 60, 60) for _ in range(12)]
        row = self.rows_for(functions)
        items = "; ".join(f"a.py:1-60 CCN=3 длина=60" for _ in range(10))
        self.assertEqual(row, core.Row(
            "функции", core.WARN,
            f"функций проверено: 12; длина>{core.FUNC_WARN_LINES} или CCN>{core.CCN_WARN}: {items}"))

    def test_zero_functions_row(self):
        row = self.rows_for([])
        self.assertEqual(row, core.Row(
            "функции", core.WARN,
            "lizard вернул 0 функций на непустых файлах (1); проверить разбор lizard"))

    def test_ok_row(self):
        self.assertEqual(self.rows_for([("/root/a.py", 1, 10, 3, 10, 10)]),
                         core.Row("функции", core.OK, "функций проверено: 1"))


if __name__ == "__main__":
    unittest.main()
