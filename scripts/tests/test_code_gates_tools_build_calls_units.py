"""Unit-тесты code_gates.tools: сборка C/C++ и команда clang-tidy."""

import tempfile
import unittest
import unittest.mock
from pathlib import Path

try:
    from .gate_loader import load
except ImportError:
    from gate_loader import load

core, tools = load("core"), load("tools")

COVERAGE_FLAGS = ["-DCMAKE_C_FLAGS=--coverage -O0 -g", "-DCMAKE_CXX_FLAGS=--coverage -O0 -g",
                  "-DCMAKE_EXE_LINKER_FLAGS=--coverage", "-DCMAKE_SHARED_LINKER_FLAGS=--coverage"]


class CppBuildTest(unittest.TestCase):
    def root_with_cmake(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        (root / "CMakeLists.txt").write_text("project(x)\n", encoding="utf-8")
        return root

    def build(self, results, **kwargs):
        root = self.root_with_cmake()
        with unittest.mock.patch.object(tools, "which", return_value=True) as which_mock, \
                unittest.mock.patch.object(tools, "run", side_effect=results) as run_mock, \
                unittest.mock.patch.object(tools.shutil, "rmtree") as rmtree_mock:
            status, out, path = tools.cpp_build(root, **kwargs)
        self.assertEqual(which_mock.call_args, unittest.mock.call("cmake"))
        return status, out, path, run_mock, rmtree_mock

    def test_no_cmake_lists(self):
        with tempfile.TemporaryDirectory() as tmp:
            self.assertEqual(tools.cpp_build(Path(tmp), coverage=False),
                             ("no-cmake-lists", "нет CMakeLists.txt", None))

    def test_no_cmake(self):
        root = self.root_with_cmake()
        with unittest.mock.patch.object(tools, "which", return_value=False) as which_mock:
            result = tools.cpp_build(root, coverage=False)
        self.assertEqual(which_mock.call_args, unittest.mock.call("cmake"))
        self.assertEqual(result, ("no-cmake", "нет cmake", None))

    def test_configure_and_build_arguments(self):
        status, out, path, run_mock, _ = self.build([(0, ""), (0, "")], coverage=False)
        self.assertEqual((status, out), ("ok", ""))
        configure, build = run_mock.call_args_list
        root = configure.args[1]
        build_dir = configure.args[0][4]
        self.assertEqual(configure.args[0], ["cmake", "-S", str(root), "-B", build_dir,
                                             "-DCMAKE_BUILD_TYPE=Debug",
                                             "-DCMAKE_EXPORT_COMPILE_COMMANDS=ON"])
        self.assertTrue(Path(build_dir).name.startswith("code-gates-build-"))
        self.assertEqual(configure.args[1:], (root, 600))
        self.assertEqual(build.args, (["cmake", "--build", build_dir, "-j", "4"], root, 1800))
        self.assertEqual(path, Path(build_dir))

    def test_compiler_and_flags(self):
        _, _, _, run_mock, _ = self.build([(0, ""), (0, "")], coverage=False,
                                          compiler="clang++", extra_cxx_flags="-g -O0")
        cmd = run_mock.call_args_list[0].args[0]
        self.assertEqual(cmd[7:], ["-DCMAKE_CXX_COMPILER=clang++", "-DCMAKE_C_COMPILER=clang",
                                   "-DCMAKE_CXX_FLAGS=-g -O0"])

    def test_compiler_without_plus_keeps_name(self):
        _, _, _, run_mock, _ = self.build([(0, ""), (0, "")], coverage=False, compiler="myclangX")
        cmd = run_mock.call_args_list[0].args[0]
        self.assertEqual(cmd[7:], ["-DCMAKE_CXX_COMPILER=myclangX", "-DCMAKE_C_COMPILER=myclangX"])

    def test_coverage_flags(self):
        _, _, _, run_mock, _ = self.build([(0, ""), (0, "")], coverage=True)
        self.assertEqual(run_mock.call_args_list[0].args[0][7:], COVERAGE_FLAGS)

    def test_configure_failure(self):
        status, out, path, _, rmtree_mock = self.build([(1, "configure error")], coverage=False)
        self.assertEqual((status, out, path), ("configure-failed", "configure error", None))
        self.assertTrue(Path(rmtree_mock.call_args.args[0]).name.startswith("code-gates-build-"))
        self.assertEqual(rmtree_mock.call_args.kwargs, {"ignore_errors": True})

    def test_build_failure(self):
        status, out, path, _, rmtree_mock = self.build([(0, ""), (1, "build error")], coverage=False)
        self.assertEqual((status, out, path), ("build-failed", "build error", None))
        self.assertTrue(Path(rmtree_mock.call_args.args[0]).name.startswith("code-gates-build-"))
        self.assertEqual(rmtree_mock.call_args.kwargs, {"ignore_errors": True})

    def test_without_build_step(self):
        status, out, path, run_mock, _ = self.build([(0, "")], coverage=False, build=False)
        self.assertEqual((status, out), ("ok", ""))
        self.assertEqual(len(run_mock.call_args_list), 1)


class CppStatusTest(unittest.TestCase):
    def test_statuses(self):
        self.assertEqual(tools.cpp_status("no-cmake-lists"), core.SKIP)
        self.assertEqual(tools.cpp_status("no-cmake"), core.MISSING)
        self.assertEqual(tools.cpp_status("configure-failed"), core.FAIL)
        self.assertEqual(tools.cpp_status("build-failed"), core.FAIL)
        self.assertEqual(tools.cpp_status("ok"), core.FAIL)


class ClangTidyCommandTest(unittest.TestCase):
    def test_with_config(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / ".clang-tidy").write_text("Checks: '*'\n", encoding="utf-8")
            cmd = tools.clang_tidy_command(root, Path("/build"))
        self.assertEqual(cmd, ["clang-tidy", "-p", "/build", "--warnings-as-errors=*"])

    def test_without_config(self):
        with tempfile.TemporaryDirectory() as tmp:
            cmd = tools.clang_tidy_command(Path(tmp), Path("/build"))
        self.assertEqual(cmd, [
            "clang-tidy", "-p", "/build", "--warnings-as-errors=*",
            "--checks=-*,bugprone-*,clang-analyzer-*,performance-*,portability-*,"
            "-portability-avoid-pragma-once,-bugprone-easily-swappable-parameters"])


if __name__ == "__main__":
    unittest.main()
