"""Unit-тесты code_gates.mutation: гейты мутаций по стекам — команды, аргументы и тексты строк."""

import contextlib
import tempfile
import unittest
import unittest.mock
from pathlib import Path

try:
    from .gate_loader import load
except ImportError:
    from gate_loader import load

core, mutation = load("core"), load("mutation")

MULL_INSTALL = ("rpm с github.com/mull-project/mull/releases: Mull-<ver>-rhel-amd64-*.rpm"
                " + Mull-<llvm>-<ver>-LLVM-*-rhel-amd64-*.rpm")


class MutationRustTest(unittest.TestCase):
    def test_missing_tool_row(self):
        with unittest.mock.patch.object(mutation, "which", return_value=False) as which_mock:
            rows = mutation.mutation_rust(Path("/root"))
        self.assertEqual(which_mock.call_args, unittest.mock.call("cargo-mutants"))
        self.assertEqual(rows, [core.Row("мутации[rust]", core.MISSING, "нет cargo-mutants",
                                         "cargo install cargo-mutants --locked")])

    def gate(self, result):
        with unittest.mock.patch.object(mutation, "which", return_value=True), \
                unittest.mock.patch.object(mutation, "run", return_value=result) as run_mock:
            rows = mutation.mutation_rust(Path("/root"))
        self.assertEqual(run_mock.call_args, unittest.mock.call(
            ["cargo", "mutants", "--no-config", "--timeout", "120"], Path("/root"), 3600, limit=None))
        return rows

    def test_error_row(self):
        self.assertEqual(self.gate((2, "e" * 600)),
                         [core.Row("мутации[rust]", core.FAIL, f"cargo mutants rc=2: {'e' * 400}")])

    def test_survivors_row_lists_first_five(self):
        out = "".join(f"MISSED a.rs:{index}\n" for index in range(7))
        items = "; ".join(f"MISSED a.rs:{index}" for index in range(5))
        self.assertEqual(self.gate((1, out)),
                         [core.Row("мутации[rust]", core.FAIL, f"выживших мутантов: 7 — {items}")])

    def test_ok_row(self):
        self.assertEqual(self.gate((0, "all killed")), [core.Row("мутации[rust]", core.OK,
                                                                 "выживших мутантов нет")])


class MutationGoTest(unittest.TestCase):
    def test_missing_tool_row(self):
        with unittest.mock.patch.object(mutation, "which", return_value=False) as which_mock:
            rows = mutation.mutation_go(Path("/root"))
        self.assertEqual(which_mock.call_args, unittest.mock.call("gremlins"))
        self.assertEqual(rows, [core.Row(
            "мутации[go]", core.MISSING, "нет gremlins",
            "GOTOOLCHAIN=auto GOBIN=$HOME/.local/bin go install github.com/go-gremlins/gremlins/cmd/gremlins@latest")])

    def gate(self, result):
        with unittest.mock.patch.object(mutation, "which", return_value=True), \
                unittest.mock.patch.object(mutation, "run", return_value=result) as run_mock:
            rows = mutation.mutation_go(Path("/root"))
        self.assertEqual(run_mock.call_args, unittest.mock.call(
            ["gremlins", "unleash"], Path("/root"), 3600, limit=None))
        return rows

    def test_error_row(self):
        self.assertEqual(self.gate((2, "e" * 600)),
                         [core.Row("мутации[go]", core.FAIL, f"gremlins rc=2: {'e' * 400}")])

    def test_survivors_row_lists_first_five(self):
        out = "".join(f"mutant {index} LIVED x\n" for index in range(7))
        items = "; ".join(f"mutant {index} LIVED x" for index in range(5))
        self.assertEqual(self.gate((1, out)),
                         [core.Row("мутации[go]", core.FAIL, f"не поймано тестами: 7 — {items}")])

    def test_ok_row(self):
        self.assertEqual(self.gate((0, "all killed")),
                         [core.Row("мутации[go]", core.OK, "выживших и непокрытых мутантов нет")])


class MutationPythonTest(unittest.TestCase):
    def test_missing_tool_row(self):
        with unittest.mock.patch.object(mutation, "which", return_value=False) as which_mock:
            rows = mutation.mutation_python(Path("/root"))
        self.assertEqual(which_mock.call_args, unittest.mock.call("mutmut"))
        self.assertEqual(rows, [core.Row("мутации[python]", core.MISSING, "нет mutmut",
                                         "pipx install mutmut")])

    def gate(self, result, survivors=None):
        with unittest.mock.patch.object(mutation, "which", return_value=True), \
                unittest.mock.patch.object(mutation, "run", return_value=result) as run_mock, \
                unittest.mock.patch.object(mutation, "parse_mutmut", return_value=survivors or []) as parse_mock:
            rows = mutation.mutation_python(Path("/root"))
        self.assertEqual(run_mock.call_args, unittest.mock.call(["mutmut", "run"], Path("/root"), 3600))
        return rows, parse_mock

    def test_source_paths_hint_row(self):
        out = "no source_paths configured " + "x" * 400
        rows, _ = self.gate((0, out))
        hint = "не заданы пути: добавь source_paths в секцию [mutmut] (pyproject.toml или setup.cfg); "
        self.assertEqual(rows, [core.Row("мутации[python]", core.FAIL,
                                         f"mutmut не отработал: {hint}{out[-300:]}")])

    def test_traceback_row_without_hint(self):
        out = "Traceback (most recent call last): " + "x" * 400
        rows, _ = self.gate((0, out))
        self.assertEqual(rows, [core.Row("мутации[python]", core.FAIL,
                                         f"mutmut не отработал: {out[-300:]}")])

    def test_lowercase_traceback_is_not_detected(self):
        rows, _ = self.gate((0, "traceback in output"))
        self.assertEqual(rows, [core.Row("мутации[python]", core.OK, "выживших мутантов нет")])

    def test_uppercase_traceback_is_not_detected(self):
        rows, _ = self.gate((0, "TRACEBACK in output"))
        self.assertEqual(rows, [core.Row("мутации[python]", core.OK, "выживших мутантов нет")])

    def test_survivors_row_lists_first_five(self):
        survivors = [f"a{index}: survived" for index in range(7)]
        rows, parse_mock = self.gate((0, "done"), survivors=survivors)
        self.assertEqual(parse_mock.call_args, unittest.mock.call(Path("/root")))
        items = "; ".join(survivors[:5])
        self.assertEqual(rows, [core.Row("мутации[python]", core.FAIL,
                                         f"выживших мутантов: 7 — {items}")])

    def test_ok_row(self):
        rows, _ = self.gate((0, "done"))
        self.assertEqual(rows, [core.Row("мутации[python]", core.OK, "выживших мутантов нет")])


class GateMutationCppTest(unittest.TestCase):
    def test_missing_runner_row(self):
        with unittest.mock.patch.object(mutation, "mull_tools", return_value=(None, None)) as tools_mock:
            row = mutation.gate_mutation_cpp(Path("/root"))
        self.assertEqual(tools_mock.call_args, unittest.mock.call())
        self.assertEqual(row, core.Row("мутации[c/cpp]", core.MISSING, "нет mull-runner", MULL_INSTALL))

    def test_build_failure_row(self):
        with unittest.mock.patch.object(mutation, "mull_tools",
                                        return_value=("mull-runner", "/usr/lib/mull-ir-frontend-18")), \
                unittest.mock.patch.object(mutation, "cpp_build",
                                           return_value=("no-cmake", "b" * 500, None)) as build_mock:
            row = mutation.gate_mutation_cpp(Path("/root"))
        self.assertEqual(build_mock.call_args, unittest.mock.call(
            Path("/root"), coverage=False,
            extra_cxx_flags="-g -O0 -fpass-plugin=/usr/lib/mull-ir-frontend-18", compiler="clang++"))
        self.assertEqual(row, core.Row("мутации[c/cpp]", core.MISSING, "b" * 300, "dnf install cmake"))

    def test_configure_failed_row(self):
        with unittest.mock.patch.object(mutation, "mull_tools", return_value=("mull-runner", None)), \
                unittest.mock.patch.object(mutation, "cpp_build",
                                           return_value=("configure-failed", "c" * 500, None)):
            row = mutation.gate_mutation_cpp(Path("/root"))
        self.assertEqual(row, core.Row("мутации[c/cpp]", core.FAIL, "c" * 300))

    def test_ok_status_without_build_row(self):
        with unittest.mock.patch.object(mutation, "mull_tools", return_value=("mull-runner", None)), \
                unittest.mock.patch.object(mutation, "cpp_build", return_value=("ok", "o" * 500, None)), \
                unittest.mock.patch.object(mutation, "ctest_binaries", return_value=[]) as ctest_mock, \
                unittest.mock.patch.object(mutation.shutil, "rmtree"):
            row = mutation.gate_mutation_cpp(Path("/root"))
        self.assertEqual(row, core.Row("мутации[c/cpp]", core.FAIL, "o" * 300))
        ctest_mock.assert_not_called()

    def pipeline(self, binaries, mull_result):
        with tempfile.TemporaryDirectory() as tmp:
            build = Path(tmp)
            with unittest.mock.patch.object(mutation, "mull_tools", return_value=("mull-runner", None)), \
                    unittest.mock.patch.object(mutation, "cpp_build", return_value=("ok", "", build)) as build_mock, \
                    unittest.mock.patch.object(mutation, "ctest_binaries", return_value=binaries) as ctest_mock, \
                    unittest.mock.patch.object(mutation, "run_mull_binaries",
                                               return_value=mull_result) as mull_mock, \
                    unittest.mock.patch.object(mutation.shutil, "rmtree") as rmtree_mock:
                row = mutation.gate_mutation_cpp(Path("/root"))
        self.assertEqual(build_mock.call_args, unittest.mock.call(
            Path("/root"), coverage=False, extra_cxx_flags="-g -O0", compiler="clang++"))
        self.assertEqual(ctest_mock.call_args, unittest.mock.call(build, Path("/root")))
        self.assertEqual(rmtree_mock.call_args, unittest.mock.call(build, ignore_errors=True))
        return row, mull_mock, build

    def test_no_binaries_row(self):
        row, _, _ = self.pipeline([], (0, 0, None))
        self.assertEqual(row, core.Row("мутации[c/cpp]", core.SKIP, "ctest не нашёл тестовых программ"))

    def test_survived_row(self):
        row, mull_mock, build = self.pipeline(["b1"], (3, 10, None))
        self.assertEqual(mull_mock.call_args, unittest.mock.call("mull-runner", ["b1"], build))
        self.assertEqual(row, core.Row("мутации[c/cpp]", core.FAIL, "выживших мутантов: 3 из 10"))

    def test_ok_row(self):
        row, _, _ = self.pipeline(["b1"], (0, 10, None))
        self.assertEqual(row, core.Row("мутации[c/cpp]", core.OK,
                                       "выживших мутантов нет (проверено 10)"))

    def test_mull_failure_is_returned(self):
        failure = core.Row("мутации[c/cpp]", core.FAIL, "x")
        row, _, _ = self.pipeline(["b1"], (0, 0, failure))
        self.assertEqual(row, failure)


class GateMutationDispatchTest(unittest.TestCase):
    def test_each_kind_calls_its_gate(self):
        root = Path("/root")
        kinds = (("rust", "mutation_rust", True), ("go", "mutation_go", True),
                 ("python", "mutation_python", True), ("c/cpp", "gate_mutation_cpp", False))
        for kind, name, is_list in kinds:
            with self.subTest(kind=kind):
                row = core.Row(f"мутации[{kind}]", core.OK, "x")
                value = [row] if is_list else row
                with unittest.mock.patch.object(mutation, name, return_value=value) as gate_mock:
                    rows = mutation.gate_mutation(root, [kind])
                self.assertEqual(gate_mock.call_args, unittest.mock.call(root))
                self.assertEqual(rows, [row])

    def test_unknown_kind_is_ignored(self):
        names = ("mutation_rust", "mutation_go", "mutation_python", "gate_mutation_cpp")
        with contextlib.ExitStack() as stack:
            guards = {name: stack.enter_context(unittest.mock.patch.object(
                mutation, name, side_effect=AssertionError(name))) for name in names}
            rows = mutation.gate_mutation(Path("."), ["js"])
        for guard in guards.values():
            guard.assert_not_called()
        self.assertEqual(rows, [])


if __name__ == "__main__":
    unittest.main()
