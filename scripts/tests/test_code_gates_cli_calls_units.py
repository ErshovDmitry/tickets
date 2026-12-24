"""Unit-тесты code_gates.cli: тексты справки, аргументы гейтов и разбор ошибок git."""

import contextlib
import io
import os
import tempfile
import unittest
import unittest.mock
from pathlib import Path

try:
    from .gate_loader import load
except ImportError:
    from gate_loader import load

cli, core = load("cli"), load("core")

STATIC = ("gate_size", "gate_functions", "gate_comments", "gate_secrets", "gate_arch")
LIST_GATES = ("gate_lint", "gate_tests", "gate_crap", "gate_mutation")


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


class ParseArgsHelpTest(unittest.TestCase):
    OPTIONS = (("--dir", "корень проекта"),
               ("--diff", "статические гейты только по изменённым файлам"),
               ("--base", "сравнивать изменённые файлы с базовой ревизией (для --diff)"),
               ("--no-tests", "не запускать тесты"),
               ("--mutation", "запустить мутационные тесты"))

    def help_lines(self):
        with unittest.mock.patch.dict(os.environ, {"COLUMNS": "200"}):
            code, text = parse_failure(["--help"])
        self.assertEqual(code, 0)
        return text.splitlines()

    def test_description_is_its_own_line(self):
        self.assertIn("гейты правил кода", self.help_lines())

    def test_each_option_help_ends_its_line(self):
        lines = self.help_lines()
        for flag, help_text in self.OPTIONS:
            with self.subTest(flag=flag):
                option_lines = [line for line in lines if line.strip().startswith(flag)]
                self.assertTrue(any(line.rstrip().endswith(help_text) for line in option_lines),
                                option_lines)

    def test_base_without_diff_error_message(self):
        code, err = parse_failure(["--base", "HEAD"])
        self.assertEqual(code, 2)
        self.assertTrue(err.strip().splitlines()[-1].endswith("--base требует --diff"), err)


class DiffFilesErrorsTest(unittest.TestCase):
    def row_for(self, git_out, rc=128):
        with unittest.mock.patch.object(cli, "changed_files", return_value=(rc, [], git_out)):
            return cli.diff_files(Path("/root"), None)

    def test_base_is_forwarded_to_changed_files(self):
        with unittest.mock.patch.object(cli, "changed_files", return_value=(0, [], "")) as mock:
            cli.diff_files(Path("/root"), "main")
        self.assertEqual(mock.call_args, unittest.mock.call(Path("/root"), base="main"))

    def test_fatal_line_is_reported(self):
        files, row = self.row_for("noise\nfatal: not a git repository\nerror: later\n")
        self.assertEqual(files, [])
        self.assertEqual((row.gate, row.status), ("git diff", core.MISSING))
        self.assertEqual(row.detail, "git не отработал (rc=128): fatal: not a git repository")
        self.assertEqual(row.install, "запустить в git-репозитории или без --diff")

    def test_error_line_is_reported(self):
        _, row = self.row_for("noise\nerror: pathspec unknown\n")
        self.assertEqual(row.detail, "git не отработал (rc=128): error: pathspec unknown")

    def test_unknown_output_uses_fallback(self):
        _, row = self.row_for("noise only\n")
        self.assertEqual(row.detail, "git не отработал (rc=128): не git-репозиторий")


class CollectRowsArgumentsTest(unittest.TestCase):
    def patched(self, argv, root, files, diff_result=None):
        mocks = {}
        with contextlib.ExitStack() as stack:
            mocks["detect"] = stack.enter_context(
                unittest.mock.patch.object(cli, "detect", return_value=["go"]))
            mocks["iter_code"] = stack.enter_context(
                unittest.mock.patch.object(cli, "iter_code", return_value=files))
            if diff_result is not None:
                mocks["diff_files"] = stack.enter_context(
                    unittest.mock.patch.object(cli, "diff_files", return_value=diff_result))
            for name in STATIC:
                mocks[name] = stack.enter_context(
                    unittest.mock.patch.object(cli, name, return_value=core.Row(name, core.OK, name)))
            for name in LIST_GATES:
                mocks[name] = stack.enter_context(
                    unittest.mock.patch.object(cli, name, return_value=[]))
            result, out = capture(cli.collect_rows, cli.parse_args(argv), root)
        return result, out, mocks

    def test_every_gate_receives_root_eco_and_files(self):
        root = Path("/root")
        files = [Path("/root/a.py")]
        (rows, got_files, eco), _, mocks = self.patched(["--mutation"], root, files)
        self.assertEqual((got_files, eco), (files, ["go"]))
        self.assertEqual(mocks["detect"].call_args, unittest.mock.call(root))
        self.assertEqual(mocks["iter_code"].call_args, unittest.mock.call(root))
        for name in ("gate_size", "gate_functions", "gate_comments"):
            with self.subTest(gate=name):
                self.assertEqual(mocks[name].call_args, unittest.mock.call(root, files))
        self.assertEqual(mocks["gate_secrets"].call_args, unittest.mock.call(root))
        self.assertEqual(mocks["gate_arch"].call_args, unittest.mock.call(root, ["go"]))
        self.assertEqual(mocks["gate_lint"].call_args, unittest.mock.call(root, ["go"], files))
        self.assertEqual(mocks["gate_tests"].call_args, unittest.mock.call(root, ["go"]))
        self.assertEqual(mocks["gate_crap"].call_args, unittest.mock.call(root, ["go"], files))
        self.assertEqual(mocks["gate_mutation"].call_args, unittest.mock.call(root, ["go"]))
        self.assertEqual(rows[0].gate, "gate_size")

    def test_mutation_skip_row_is_exact(self):
        (_, _, _), _, mocks = self.patched([], Path("/root"), [Path("/root/a.py")])
        skip = core.Row("мутации", core.SKIP, "не запущено: добавь --mutation")
        with unittest.mock.patch.object(cli, "gate_mutation") as mutation_mock:
            (rows, _, _), _, _ = self.patched([], Path("/root"), [Path("/root/a.py")])
        self.assertEqual(rows[-1], skip)
        self.assertFalse(mocks["gate_mutation"].called)
        self.assertFalse(mutation_mock.called)

    def test_diff_files_receives_root_and_base(self):
        _, _, mocks = self.patched(["--diff", "--base", "main", "--no-tests"], Path("/root"), [], ([], None))
        self.assertEqual(mocks["diff_files"].call_args, unittest.mock.call(Path("/root"), "main"))

    def test_empty_diff_prints_exact_notice(self):
        _, out, _ = self.patched(["--diff", "--no-tests"], Path("/root"), [], ([], None))
        self.assertEqual(out.splitlines(), ["изменённых файлов нет — статические гейты пропущены"])


class PrintSummaryTextTest(unittest.TestCase):
    def test_stack_is_joined_with_comma(self):
        rows = [core.Row("a", core.OK, "x")]
        code, out = capture(cli.print_summary, rows, [], ["go", "python"])
        self.assertEqual(code, 0)
        self.assertIn("стек: go, python;", out)


class MainArgumentsTest(unittest.TestCase):
    def test_collect_rows_receives_parsed_args_and_resolved_root(self):
        rows = [core.Row("a", core.OK, "x")]
        with tempfile.TemporaryDirectory() as tmp:
            with unittest.mock.patch.object(cli, "collect_rows", return_value=(rows, [], [])) as mock:
                code, _ = capture(cli.main, ["--dir", tmp, "--no-tests"])
        self.assertEqual(code, 0)
        args, root = mock.call_args.args
        self.assertEqual(root, Path(tmp).resolve())
        self.assertEqual((args.dir, args.no_tests), (tmp, True))


if __name__ == "__main__":
    unittest.main()
