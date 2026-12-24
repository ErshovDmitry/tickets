"""Unit-тесты CLI пакета code_gates: разбор аргументов, порядок гейтов, отчёт."""

import contextlib
import io
import sys
import tempfile
import unittest
import unittest.mock
from pathlib import Path

try:
    from .gate_loader import load
except ImportError:
    from gate_loader import load

cli, core = load("cli"), load("core")


def capture(func, *args, **kwargs):
    out = io.StringIO()
    with contextlib.redirect_stdout(out):
        result = func(*args, **kwargs)
    return result, out.getvalue()


def parse_failure(argv):
    out, err = io.StringIO(), io.StringIO()
    with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
        try:
            cli.parse_args(argv)
        except SystemExit as exc:
            return exc.code, out.getvalue() + err.getvalue()
    raise AssertionError("parse_args завершился без ошибки")


class LoaderTest(unittest.TestCase):
    def test_load_does_not_touch_sys_path_and_is_idempotent(self):
        before = list(sys.path)
        first = load("core")
        self.assertEqual(sys.path, before)
        self.assertIs(load("core"), first)
        self.assertIs(sys.modules[first.__name__], first)


class ParseArgsTest(unittest.TestCase):
    def test_defaults(self):
        args = cli.parse_args([])
        self.assertEqual((args.dir, args.diff, args.base, args.no_tests, args.mutation),
                         (".", False, None, False, False))

    def test_all_flags(self):
        args = cli.parse_args(["--dir", "x", "--diff", "--base", "main", "--no-tests", "--mutation"])
        self.assertEqual((args.dir, args.diff, args.base, args.no_tests, args.mutation),
                         ("x", True, "main", True, True))

    def test_base_without_diff_is_rejected(self):
        code, err = parse_failure(["--base", "HEAD"])
        self.assertEqual(code, 2)
        self.assertIn("--base требует --diff", err)

    def test_unknown_flag_is_rejected(self):
        code, _ = parse_failure(["--nope"])
        self.assertEqual(code, 2)

    def test_help_exits_zero(self):
        code, text = parse_failure(["--help"])
        self.assertEqual(code, 0)
        self.assertIn("--no-tests", text)


class PrintRowsTest(unittest.TestCase):
    def test_columns_and_install_hint(self):
        rows = [core.Row("короткий", core.OK, "деталь"),
                core.Row("длинное имя", core.MISSING, "нет тула", "pipx install tool")]
        _, out = capture(cli.print_rows, rows)
        lines = out.splitlines()
        width = len("длинное имя")
        self.assertEqual(lines[0], f"{'короткий'.ljust(width)}  {'ok':12}  деталь")
        self.assertEqual(lines[1], f"{'длинное имя'.ljust(width)}  {'не проверено':12}  нет тула")
        self.assertEqual(lines[2], f"{' ' * width}  {'установить':12}  pipx install tool")
        self.assertEqual(len(lines), 3)

    def test_install_hint_skipped_for_other_statuses(self):
        rows = [core.Row("a", core.FAIL, "нарушение", "pipx install tool")]
        _, out = capture(cli.print_rows, rows)
        self.assertEqual(len(out.splitlines()), 1)


class PrintSummaryTest(unittest.TestCase):
    def test_ok_returns_zero(self):
        rows = [core.Row("a", core.OK, "x"), core.Row("b", core.SKIP, "y")]
        code, out = capture(cli.print_summary, rows, [Path("a.py")], ["go"])
        self.assertEqual(code, 0)
        self.assertIn("стек: go; файлов проверено: 1 (.py); нарушений: 0; предупреждений: 0; не проверено: 0", out)

    def test_fail_returns_one(self):
        rows = [core.Row("a", core.FAIL, "x"), core.Row("b", core.WARN, "y")]
        code, out = capture(cli.print_summary, rows, [], [])
        self.assertEqual(code, 1)
        self.assertIn("нарушений: 1; предупреждений: 1; не проверено: 0", out)
        self.assertIn("стек: не определён; файлов проверено: 0 (—)", out)

    def test_missing_returns_two(self):
        rows = [core.Row("a", core.MISSING, "x")]
        code, _ = capture(cli.print_summary, rows, [], [])
        self.assertEqual(code, 2)

    def test_fail_wins_over_missing(self):
        rows = [core.Row("a", core.FAIL, "x"), core.Row("b", core.MISSING, "y")]
        code, _ = capture(cli.print_summary, rows, [], [])
        self.assertEqual(code, 1)

    def test_extensions_are_sorted_and_deduplicated(self):
        files = [Path("a.py"), Path("b.go"), Path("c.py")]
        _, out = capture(cli.print_summary, [], files, [])
        self.assertIn("файлов проверено: 3 (.go, .py)", out)


class DiffFilesTest(unittest.TestCase):
    def test_non_git_dir_returns_missing_row(self):
        with tempfile.TemporaryDirectory() as tmp:
            files, row = cli.diff_files(Path(tmp), None)
        self.assertEqual(files, [])
        self.assertEqual(row.gate, "git diff")
        self.assertEqual(row.status, core.MISSING)
        self.assertIn("git не отработал", row.detail)
        self.assertIn("без --diff", row.install)

    def test_git_success_returns_files_without_row(self):
        target = Path("a.py")
        with unittest.mock.patch.object(cli, "changed_files", return_value=(0, [target], "")):
            files, row = cli.diff_files(Path("."), "main")
        self.assertEqual(files, [target])
        self.assertIsNone(row)


class CollectRowsTest(unittest.TestCase):
    STATIC = ("gate_size", "gate_functions", "gate_comments", "gate_secrets", "gate_arch")

    def patched(self, root, argv):
        called = []

        def single(name):
            def inner(*_args, **_kwargs):
                called.append(name)
                return core.Row(name, core.OK, name)
            return inner

        def many(name):
            def inner(*_args, **_kwargs):
                called.append(name)
                return [core.Row(name, core.OK, name)]
            return inner

        with contextlib.ExitStack() as stack:
            stack.enter_context(unittest.mock.patch.object(cli, "detect", return_value=["go"]))
            stack.enter_context(unittest.mock.patch.object(cli, "iter_code", return_value=[root / "a.py"]))
            for name in self.STATIC:
                stack.enter_context(unittest.mock.patch.object(cli, name, side_effect=single(name)))
            for name in ("gate_lint", "gate_tests", "gate_crap", "gate_mutation"):
                stack.enter_context(unittest.mock.patch.object(cli, name, side_effect=many(name)))
            (rows, files, eco), _ = capture(cli.collect_rows, cli.parse_args(argv), root)
        return rows, files, eco, called

    def test_gate_order_and_mutation_skip(self):
        with tempfile.TemporaryDirectory() as tmp:
            rows, files, eco, called = self.patched(Path(tmp), [])
        self.assertEqual([row.gate for row in rows],
                         ["gate_size", "gate_functions", "gate_comments", "gate_secrets", "gate_arch",
                          "gate_lint", "gate_tests", "gate_crap", "мутации"])
        self.assertEqual(rows[-1].status, core.SKIP)
        self.assertNotIn("gate_mutation", called)
        self.assertEqual((files, eco), ([Path(tmp) / "a.py"], ["go"]))

    def test_no_tests_skips_test_and_crap_gates(self):
        with tempfile.TemporaryDirectory() as tmp:
            rows, _, _, called = self.patched(Path(tmp), ["--no-tests"])
        self.assertNotIn("gate_tests", called)
        self.assertNotIn("gate_crap", called)
        self.assertIn("gate_lint", called)
        self.assertEqual(rows[-1].gate, "мутации")

    def test_mutation_flag_runs_mutation_gate(self):
        with tempfile.TemporaryDirectory() as tmp:
            rows, _, _, called = self.patched(Path(tmp), ["--mutation", "--no-tests"])
        self.assertIn("gate_mutation", called)
        self.assertEqual(rows[-1].gate, "gate_mutation")


class CollectRowsDiffTest(unittest.TestCase):
    def collect(self, argv, diff_result):
        with tempfile.TemporaryDirectory() as tmp, contextlib.ExitStack() as stack:
            stack.enter_context(unittest.mock.patch.object(cli, "detect", return_value=[]))
            stack.enter_context(unittest.mock.patch.object(cli, "diff_files", return_value=diff_result))
            stack.enter_context(unittest.mock.patch.object(cli, "gate_secrets",
                                                          return_value=core.Row("s", core.OK, "")))
            stack.enter_context(unittest.mock.patch.object(cli, "gate_arch",
                                                          return_value=core.Row("a", core.OK, "")))
            stack.enter_context(unittest.mock.patch.object(cli, "gate_lint", return_value=[]))
            (rows, _, _), out = capture(cli.collect_rows, cli.parse_args(argv), Path(tmp))
        return rows, out

    def test_diff_without_changes_skips_static_gates(self):
        rows, out = self.collect(["--diff", "--no-tests"], ([], None))
        self.assertIn("изменённых файлов нет", out)
        self.assertEqual([row.gate for row in rows], ["s", "a", "мутации"])

    def test_diff_git_failure_row_is_reported(self):
        failure = core.Row("git diff", core.MISSING, "git не отработал")
        rows, out = self.collect(["--diff", "--no-tests"], ([], failure))
        self.assertEqual([row.gate for row in rows], ["git diff", "s", "a", "мутации"])
        self.assertNotIn("изменённых файлов нет", out)


class MainTest(unittest.TestCase):
    def test_missing_dir_returns_one(self):
        code, out = capture(cli.main, ["--dir", "/nonexistent-dir-xyz"])
        self.assertEqual(code, 1)
        self.assertIn("нет каталога", out)

    def test_main_prints_rows_and_returns_summary_code(self):
        rows = [core.Row("a", core.FAIL, "нарушение")]
        with unittest.mock.patch.object(cli, "collect_rows", return_value=(rows, [], ["go"])):
            code, out = capture(cli.main, ["--no-tests"])
        self.assertEqual(code, 1)
        self.assertIn("нарушение", out)
        self.assertIn("нарушений: 1", out)


if __name__ == "__main__":
    unittest.main()
