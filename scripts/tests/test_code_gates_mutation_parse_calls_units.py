"""Unit-тесты code_gates.mutation: разбор вывода раннеров и аргументы команд."""

import json
import tempfile
import unittest
import unittest.mock
from pathlib import Path

try:
    from .gate_loader import load
except ImportError:
    from gate_loader import load

core, mutation = load("core"), load("mutation")


class ParseCargoMutantsTest(unittest.TestCase):
    def test_only_missed_and_timed_out(self):
        out = "MISSED   a.rs:1\nTIMED OUT b.rs:2\nok c.rs:3\n"
        self.assertEqual(mutation.parse_cargo_mutants(out), ["MISSED   a.rs:1", "TIMED OUT b.rs:2"])


class ParseGremlinsTest(unittest.TestCase):
    def test_lived_and_not_covered_lines(self):
        out = "mutant 1 LIVED  x\nmutant 2 NOT COVERED y\nmutant 3 KILLED z\n"
        self.assertEqual(mutation.parse_gremlins(out),
                         ["mutant 1 LIVED  x", "mutant 2 NOT COVERED y"])

    def test_lived_summary_fallback(self):
        self.assertEqual(mutation.parse_gremlins("Lived: 3\nNot covered: 0\n"), ["Lived: 3"])

    def test_not_covered_summary_fallback(self):
        self.assertEqual(mutation.parse_gremlins("Not covered: 2\n"), ["Not covered: 2"])

    def test_zero_summary_is_ignored(self):
        self.assertEqual(mutation.parse_gremlins("Lived: 0\nNot covered: 0\n"), [])

    def test_single_survivor_summary(self):
        self.assertEqual(mutation.parse_gremlins("Lived: 1\n"), ["Lived: 1"])

    def test_summary_is_skipped_when_lines_found(self):
        out = "mutant 1 LIVED x\nLived: 5\n"
        self.assertEqual(mutation.parse_gremlins(out), ["mutant 1 LIVED x"])


class ParseMutmutTest(unittest.TestCase):
    def test_command_arguments_and_statuses(self):
        out = "a: survived\nb: timeout\nc: suspicious\nd: killed\ne: survived extra\n"
        with unittest.mock.patch.object(mutation, "run", return_value=(0, out)) as run_mock:
            result = mutation.parse_mutmut(Path("/root"))
        self.assertEqual(run_mock.call_args, unittest.mock.call(
            ["mutmut", "results"], Path("/root"), 300, limit=None))
        self.assertEqual(result, ["a: survived", "b: timeout", "c: suspicious"])


class ParseMullTest(unittest.TestCase):
    def test_counts_and_summary(self):
        out = "warning: Killed: a\nwarning: Survived: b\nSurviving mutants: 5\n"
        self.assertEqual(mutation.parse_mull(out), (5, 6))

    def test_counts_without_summary(self):
        out = "warning: Killed: a\nwarning: Killed: b\nwarning: Survived: c\n"
        self.assertEqual(mutation.parse_mull(out), (1, 3))


class MullToolsTest(unittest.TestCase):
    def tools(self, version, available, plugin_exists):
        with unittest.mock.patch.object(mutation, "run", return_value=(0, version)) as run_mock, \
                unittest.mock.patch.object(mutation, "which",
                                           side_effect=lambda name: name in available) as which_mock, \
                unittest.mock.patch.object(mutation.Path, "exists", return_value=plugin_exists):
            result = mutation.mull_tools()
        self.assertEqual(run_mock.call_args, unittest.mock.call(["clang", "--version"], Path.cwd(), 60))
        return result, which_mock

    def test_versioned_runner_and_plugin(self):
        (runner, plugin), which_mock = self.tools("clang version 18.1.0 (x)\n", {"mull-runner-18"}, True)
        self.assertEqual((runner, plugin), ("mull-runner-18", "/usr/lib/mull-ir-frontend-18"))
        self.assertEqual(which_mock.call_args_list, [unittest.mock.call("mull-runner-18")])

    def test_fallback_runner(self):
        (runner, plugin), which_mock = self.tools("clang version 18.1.0\n", {"mull-runner"}, True)
        self.assertEqual((runner, plugin), ("mull-runner", "/usr/lib/mull-ir-frontend-18"))
        self.assertEqual(which_mock.call_args_list,
                         [unittest.mock.call("mull-runner-18"), unittest.mock.call("mull-runner")])

    def test_without_version(self):
        (runner, plugin), which_mock = self.tools("gcc 14\n", {"mull-runner"}, True)
        self.assertEqual((runner, plugin), ("mull-runner", None))
        self.assertEqual(which_mock.call_args_list, [unittest.mock.call("mull-runner")])

    def test_missing_runner(self):
        (runner, plugin), _ = self.tools("clang version 18.1.0\n", set(), True)
        self.assertEqual((runner, plugin), (None, "/usr/lib/mull-ir-frontend-18"))

    def test_missing_plugin(self):
        (runner, plugin), _ = self.tools("clang version 18.1.0\n", {"mull-runner-18"}, False)
        self.assertEqual((runner, plugin), ("mull-runner-18", None))


class CtestBinariesTest(unittest.TestCase):
    def test_binaries_are_collected_once(self):
        with tempfile.TemporaryDirectory() as tmp:
            build = Path(tmp)
            first, second = build / "t1", build / "t2"
            for path in (first, second):
                path.write_text("", encoding="utf-8")
            payload = json.dumps({"tests": [
                {"command": [str(first), "--x"]},
                {"command": [str(first)]},
                {"command": [str(second)]},
                {"command": []},
                {"command": [str(build / "missing")]},
                {},
            ]})
            with unittest.mock.patch.object(mutation, "run", return_value=(0, "noise " + payload)) as run_mock:
                found = mutation.ctest_binaries(build, Path("/root"))
        self.assertEqual(run_mock.call_args, unittest.mock.call(
            ["ctest", "--test-dir", str(build), "--show-only=json-v1"], Path("/root"), 300, limit=None))
        self.assertEqual(found, [str(first), str(second)])

    def test_failed_command_returns_nothing(self):
        with unittest.mock.patch.object(mutation, "run", return_value=(1, '{"tests": []}')):
            self.assertEqual(mutation.ctest_binaries(Path("/build"), Path("/root")), [])

    def test_output_without_json_returns_nothing(self):
        with unittest.mock.patch.object(mutation, "run", return_value=(0, "no json here")):
            self.assertEqual(mutation.ctest_binaries(Path("/build"), Path("/root")), [])

    def test_broken_json_returns_nothing(self):
        with unittest.mock.patch.object(mutation, "run", return_value=(0, "{broken")):
            self.assertEqual(mutation.ctest_binaries(Path("/build"), Path("/root")), [])

    def test_payload_without_tests_returns_nothing(self):
        with unittest.mock.patch.object(mutation, "run", return_value=(0, '{"version": 1}')):
            self.assertEqual(mutation.ctest_binaries(Path("/build"), Path("/root")), [])


class RunMullBinariesTest(unittest.TestCase):
    def command(self, binary):
        return ["mull-runner", "--reporters", "IDE", "--ide-reporter-show-killed",
                "--no-output", "--workers", "4", "--timeout", "1000", binary]

    def run_binaries(self, results):
        with unittest.mock.patch.object(mutation, "run", side_effect=results) as run_mock:
            result = mutation.run_mull_binaries("mull-runner", ["b1", "b2"], Path("/build"))
        return result, run_mock

    def test_command_arguments_and_totals(self):
        out = "warning: Killed: a\nwarning: Survived: b\n"
        (survived, total, failure), run_mock = self.run_binaries([(0, out), (0, out)])
        self.assertEqual((survived, total, failure), (2, 4, None))
        self.assertEqual(run_mock.call_args_list, [
            unittest.mock.call(self.command("b1"), Path("/build"), 3600, limit=None),
            unittest.mock.call(self.command("b2"), Path("/build"), 3600, limit=None)])

    def test_failure_row(self):
        (survived, total, failure), _ = self.run_binaries([(2, "m" * 500)])
        self.assertEqual((survived, total), (0, 0))
        self.assertEqual(failure, core.Row("мутации[c/cpp]", core.FAIL, f"mull rc=2: {'m' * 300}"))

    def test_error_with_mutants_continues(self):
        out = "warning: Survived: b\n"
        (survived, total, failure), _ = self.run_binaries([(2, out), (0, out)])
        self.assertEqual((survived, total, failure), (2, 2, None))


if __name__ == "__main__":
    unittest.main()
