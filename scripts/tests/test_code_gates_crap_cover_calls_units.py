"""Unit-тесты code_gates.crap: покрытие go/lcov, разбор отчётов и диспетчер гейтов."""

import tempfile
import unittest
import unittest.mock
from pathlib import Path

try:
    from .gate_loader import load
except ImportError:
    from gate_loader import load

core, crap = load("core"), load("crap")

LROW = ("a.go", 1, 5, 30, 5, 5)


class GoCoverBlocksTest(unittest.TestCase):
    def test_command_arguments(self):
        with unittest.mock.patch.object(crap, "run", return_value=(1, "e" * 500)) as run_mock:
            blocks, error = crap.go_cover_blocks(Path("/root"))
        cmd = run_mock.call_args.args[0]
        self.assertEqual(cmd[:3], ["go", "test", "-coverprofile"])
        self.assertEqual(Path(cmd[3]).name, "cover.out")
        self.assertEqual(cmd[4:], ["./..."])
        self.assertEqual(run_mock.call_args.args[1], Path("/root"))
        self.assertEqual(run_mock.call_args.kwargs, {})
        self.assertEqual((blocks, error), (None, f"go test rc=1: {'e' * 300}"))

    def parse(self, profile):
        def fake_run(cmd, cwd, timeout=None, limit=None):
            Path(cmd[cmd.index("-coverprofile") + 1]).write_text(profile, encoding="utf-8")
            return 0, ""

        with unittest.mock.patch.object(crap, "run", side_effect=fake_run):
            return crap.go_cover_blocks(Path("/root"))

    def test_profile_is_parsed(self):
        profile = ("mode: set\n"
                   "pkg/a.go:1.1,2.5 3 1\n"
                   "broken\n"
                   "pkg/a.go:3.1,4.5 2 0\n")
        self.assertEqual(self.parse(profile), ({"pkg/a.go": [(1, 2, 3, 1), (3, 4, 2, 0)]}, ""))

    def test_profile_is_read_as_utf8(self):
        with unittest.mock.patch.object(crap.Path, "read_text", return_value="mode: set\n") as read_mock, \
                unittest.mock.patch.object(crap, "run", return_value=(0, "")):
            result = crap.go_cover_blocks(Path("/root"))
        self.assertEqual(result, ({}, ""))
        self.assertEqual(read_mock.call_args, unittest.mock.call(encoding="utf-8"))


class GoCrapBadTest(unittest.TestCase):
    def test_bad_entry_text_and_checked(self):
        bad, checked = crap.go_crap_bad({"a.go": [(1, 5, 4, 0)]}, [LROW], Path("."))
        value = core.crap(30, 0.0)
        self.assertEqual((bad, checked), ([f"a.go:1 CRAP={value:.0f} CCN=30"], 1))

    def test_only_blocks_inside_function_are_counted(self):
        blocks = {"a.go": [(1, 5, 4, 1), (0, 3, 4, 0), (1, 5, 10, 0), (4, 9, 4, 0)]}
        bad, checked = crap.go_crap_bad(blocks, [LROW], Path("."))
        value = core.crap(30, 4 / 14)
        self.assertEqual((bad, checked), ([f"a.go:1 CRAP={value:.0f} CCN=30"], 1))

    def test_blocks_without_statements_are_skipped(self):
        blocks = {"a.go": [(1, 5, 0, 0)], "b.go": [(1, 5, 4, 0)]}
        lrows = [LROW, ("b.go", 1, 5, 30, 5, 5)]
        bad, checked = crap.go_crap_bad(blocks, lrows, Path("."))
        value = core.crap(30, 0.0)
        self.assertEqual((bad, checked), ([f"b.go:1 CRAP={value:.0f} CCN=30"], 1))

    def test_unknown_file_does_not_stop_scan(self):
        blocks = {"a.go": [(1, 5, 4, 0)]}
        lrows = [("zz.go", 1, 5, 30, 5, 5), LROW]
        bad, checked = crap.go_crap_bad(blocks, lrows, Path("."))
        value = core.crap(30, 0.0)
        self.assertEqual((bad, checked), ([f"a.go:1 CRAP={value:.0f} CCN=30"], 1))

    def test_exact_limit_is_not_bad(self):
        bad, checked = crap.go_crap_bad({"a.go": [(1, 5, 4, 4)]}, [LROW], Path("."))
        self.assertEqual((bad, checked), ([], 1))

    def test_absolute_path_is_matched_by_relative_key(self):
        blocks = {"pkg/a.go": [(1, 5, 4, 0)]}
        lrows = [("/root/a.go", 1, 5, 30, 5, 5)]
        bad, checked = crap.go_crap_bad(blocks, lrows, Path("/root"))
        value = core.crap(30, 0.0)
        self.assertEqual((bad, checked), ([f"pkg/a.go:1 CRAP={value:.0f} CCN=30"], 1))


class ParseLcovTest(unittest.TestCase):
    def parse(self, text):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "cov.lcov"
            path.write_text(text, encoding="utf-8")
            return crap.parse_lcov(path)

    def test_records_and_filters(self):
        text = ("DA:0,1\n"
                "SF: a.cpp \n"
                "DA:1,1\n"
                "DA:2,0\n"
                "DA:x,1\n"
                "DA:3\n"
                "DA:4,2,extra\n"
                "DA:5,z\n"
                "XX:7,1\n")
        self.assertEqual(self.parse(text), {"a.cpp": {1: 1, 2: 0, 4: 2}})

    def test_file_is_read_as_utf8_with_replace(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "cov.lcov"
            path.write_text("SF:a.cpp\n", encoding="utf-8")
            with unittest.mock.patch.object(crap.Path, "read_text", return_value="SF:a.cpp\n") as read_mock:
                crap.parse_lcov(path)
        self.assertEqual(read_mock.call_args, unittest.mock.call(encoding="utf-8", errors="replace"))


class LcovCrapBadTest(unittest.TestCase):
    def test_bad_entry_text_and_checked(self):
        data = {"a.cpp": {1: 1, 2: 0}}
        bad, checked = crap.lcov_crap_bad(data, [("a.cpp", 1, 2, 30, 2, 2)], Path("."))
        value = core.crap(30, 0.5)
        self.assertEqual((bad, checked), ([f"a.cpp:1 CRAP={value:.0f} CCN=30"], 1))

    def test_two_functions_are_counted(self):
        data = {"a.cpp": {1: 1, 2: 1}}
        lrows = [("a.cpp", 1, 1, 1, 1, 1), ("a.cpp", 2, 2, 1, 1, 1)]
        self.assertEqual(crap.lcov_crap_bad(data, lrows, Path(".")), ([], 2))

    def test_unknown_file_does_not_stop_scan(self):
        data = {"a.cpp": {1: 0}}
        lrows = [("zz.cpp", 1, 2, 30, 2, 2), ("a.cpp", 1, 2, 30, 2, 2)]
        bad, checked = crap.lcov_crap_bad(data, lrows, Path("."))
        value = core.crap(30, 0.0)
        self.assertEqual((bad, checked), ([f"a.cpp:1 CRAP={value:.0f} CCN=30"], 1))

    def test_exact_limit_is_not_bad(self):
        data = {"a.cpp": {1: 1}}
        bad, checked = crap.lcov_crap_bad(data, [("a.cpp", 1, 1, 30, 1, 1)], Path("."))
        self.assertEqual((bad, checked), ([], 1))

    def test_absolute_path_is_matched_by_relative_key(self):
        data = {"pkg/a.cpp": {1: 0}}
        bad, checked = crap.lcov_crap_bad(data, [("/root/a.cpp", 1, 1, 30, 1, 1)], Path("/root"))
        value = core.crap(30, 0.0)
        self.assertEqual((bad, checked), ([f"pkg/a.cpp:1 CRAP={value:.0f} CCN=30"], 1))


class CrapRowTest(unittest.TestCase):
    def test_bad_row_lists_first_ten(self):
        bad = [f"a.go:{index} CRAP=99" for index in range(12)]
        row = crap.crap_row("CRAP[go]", bad, 12, [], [])
        self.assertEqual(row, core.Row("CRAP[go]", core.FAIL,
                                       f"выше {core.CRAP_LIMIT:.0f}: " + "; ".join(bad[:10])))

    def test_zero_checked_row(self):
        row = crap.crap_row("CRAP[go]", [], 0, [LROW], [Path("a.go")])
        self.assertEqual(row, core.Row(
            "CRAP[go]", core.WARN,
            "CRAP не посчитан: 0 функций с покрытием (функций lizard: 1, файлов: 1)"))

    def test_ok_row(self):
        self.assertEqual(crap.crap_row("CRAP[go]", [], 3, [], [Path("a.go")]),
                         core.Row("CRAP[go]", core.OK, "функций проверено: 3"))


class LizardRowsOrRowTest(unittest.TestCase):
    def test_lizard_error_row(self):
        out = "l" * 500 + "\n"
        with unittest.mock.patch.object(crap, "lizard_functions", return_value=(2, [], out)) as mock:
            rows, failure = crap.lizard_rows_or_row("CRAP[go]", Path("/root"), [Path("/root/a.go")])
        self.assertEqual(mock.call_args, unittest.mock.call(Path("/root"), [Path("/root/a.go")]))
        self.assertEqual(rows, [])
        self.assertEqual(failure, core.Row("CRAP[go]", core.MISSING, f"lizard rc=2: {'l' * 200}",
                                           "pipx install lizard"))

    def test_success(self):
        lrows = [("a.go", 1, 5, 2, 5, 5)]
        with unittest.mock.patch.object(crap, "lizard_functions", return_value=(0, lrows, "")):
            result = crap.lizard_rows_or_row("CRAP[go]", Path("/root"), [])
        self.assertEqual(result, (lrows, None))


class GateCrapGoTest(unittest.TestCase):
    FILES = [Path("/root/a.go")]
    BLOCKS = {"a.go": [(1, 5, 4, 4)]}

    def test_missing_go_row(self):
        with unittest.mock.patch.object(crap, "which", return_value=False) as which_mock:
            row = crap.gate_crap_go(Path("/root"), self.FILES)
        self.assertEqual(which_mock.call_args, unittest.mock.call("go"))
        self.assertEqual(row, core.Row("CRAP[go]", core.MISSING, "нет go", "dnf install golang"))

    def test_cover_error_row(self):
        with unittest.mock.patch.object(crap, "which", return_value=True), \
                unittest.mock.patch.object(crap, "go_cover_blocks", return_value=(None, "boom")) as blocks_mock:
            row = crap.gate_crap_go(Path("/root"), self.FILES)
        self.assertEqual(blocks_mock.call_args, unittest.mock.call(Path("/root")))
        self.assertEqual(row, core.Row("CRAP[go]", core.FAIL, "boom"))

    def test_lizard_failure_is_returned(self):
        failure = core.Row("CRAP[go]", core.MISSING, "x")
        with unittest.mock.patch.object(crap, "which", return_value=True), \
                unittest.mock.patch.object(crap, "go_cover_blocks", return_value=(self.BLOCKS, "")), \
                unittest.mock.patch.object(crap, "lizard_rows_or_row",
                                           return_value=([], failure)) as lizard_mock:
            row = crap.gate_crap_go(Path("/root"), self.FILES)
        self.assertEqual(lizard_mock.call_args, unittest.mock.call("CRAP[go]", Path("/root"), self.FILES))
        self.assertEqual(row, failure)

    def test_rows_arguments(self):
        lrows = [LROW]
        expected = core.Row("CRAP[go]", core.OK, "x")
        with unittest.mock.patch.object(crap, "which", return_value=True), \
                unittest.mock.patch.object(crap, "go_cover_blocks", return_value=(self.BLOCKS, "")), \
                unittest.mock.patch.object(crap, "lizard_rows_or_row", return_value=(lrows, None)), \
                unittest.mock.patch.object(crap, "go_crap_bad", return_value=([], 1)) as bad_mock, \
                unittest.mock.patch.object(crap, "crap_row", return_value=expected) as row_mock:
            row = crap.gate_crap_go(Path("/root"), self.FILES)
        self.assertEqual(bad_mock.call_args, unittest.mock.call(self.BLOCKS, lrows, Path("/root")))
        self.assertEqual(row_mock.call_args, unittest.mock.call("CRAP[go]", [], 1, lrows, self.FILES))
        self.assertEqual(row, expected)


class GateCrapDispatchTest(unittest.TestCase):
    def test_each_kind_calls_its_gate(self):
        root, files = Path("/root"), [Path("/root/a.py")]
        kinds = (("python", "gate_crap_python"), ("go", "gate_crap_go"),
                 ("rust", "gate_crap_rust"), ("c/cpp", "gate_crap_cpp"))
        for kind, name in kinds:
            with self.subTest(kind=kind):
                expected = core.Row(f"CRAP[{kind}]", core.OK, "x")
                with unittest.mock.patch.object(crap, name, return_value=expected) as gate_mock:
                    rows = crap.gate_crap(root, [kind], files)
                self.assertEqual(gate_mock.call_args, unittest.mock.call(root, files))
                self.assertEqual(rows, [expected])

    def test_bash_row(self):
        self.assertEqual(crap.gate_crap(Path("."), ["bash"], []),
                         [core.Row("CRAP[bash]", core.SKIP, "shell: покрытие и CRAP не применимы")])

    def test_unknown_kind_is_ignored(self):
        self.assertEqual(crap.gate_crap(Path("."), ["js"], []), [])


if __name__ == "__main__":
    unittest.main()
