"""Unit-тесты чистых функций code_gates.core: обход файлов, стек, запуск процессов."""

import subprocess
import sys
import tempfile
import unittest
import unittest.mock
from pathlib import Path

try:
    from .gate_loader import load
except ImportError:
    from gate_loader import load

core = load("core")


class IterCodeTest(unittest.TestCase):
    def test_filters_extensions_and_skip_dirs(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "b.go").write_text("package x\n", encoding="utf-8")
            (root / "a.py").write_text("X = 1\n", encoding="utf-8")
            (root / "c.txt").write_text("text\n", encoding="utf-8")
            (root / "vendor").mkdir()
            (root / "vendor" / "v.py").write_text("Y = 2\n", encoding="utf-8")
            found = [str(path.relative_to(root)) for path in core.iter_code(root)]
        self.assertEqual(found, ["a.py", "b.go"])


class ChangedFilesTest(unittest.TestCase):
    def test_git_error_returns_code_and_message(self):
        with tempfile.TemporaryDirectory() as tmp:
            rc, files, error = core.changed_files(Path(tmp))
        self.assertNotEqual(rc, 0)
        self.assertEqual(files, [])
        self.assertTrue(error)

    def test_collects_existing_code_files_only(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "a.py").write_text("X = 1\n", encoding="utf-8")
            (root / "b.md").write_text("text\n", encoding="utf-8")
            with unittest.mock.patch.object(core, "run", return_value=(0, "a.py\nb.md\ngone.py\n")):
                rc, files, error = core.changed_files(root)
        self.assertEqual((rc, error), (0, ""))
        self.assertEqual([path.name for path in files], ["a.py"])

    def test_base_adds_first_git_command(self):
        seen = []

        def fake_run(cmd, *_args, **_kwargs):
            seen.append(cmd[1:3])
            return 0, ""

        with unittest.mock.patch.object(core, "run", side_effect=fake_run):
            rc, files, _ = core.changed_files(Path("."), base="main")
        self.assertEqual((rc, files), (0, []))
        self.assertEqual(seen[0], ["diff", "--name-only"])


class DetectTest(unittest.TestCase):
    def detect_in(self, manifests, sources=()):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            for name in (*manifests, *sources):
                (root / name).write_text("x\n", encoding="utf-8")
            return core.detect(root)

    def test_empty_root(self):
        self.assertEqual(self.detect_in([]), [])

    def test_manifests(self):
        self.assertEqual(self.detect_in(["go.mod"]), ["go"])
        self.assertEqual(self.detect_in(["Cargo.toml"]), ["rust"])
        self.assertEqual(self.detect_in(["pyproject.toml"]), ["python"])
        self.assertEqual(self.detect_in(["requirements.txt"]), ["python"])
        self.assertEqual(self.detect_in(["tox.ini"]), ["python"])
        self.assertEqual(self.detect_in(["package.json"]), ["js"])

    def test_bash_and_cpp_need_sources(self):
        self.assertEqual(self.detect_in([], ["run.sh"]), ["bash"])
        self.assertEqual(self.detect_in(["CMakeLists.txt"]), [])
        self.assertEqual(self.detect_in(["Makefile"], ["main.cpp"]), ["c/cpp"])


class CrapFormulaTest(unittest.TestCase):
    def test_formula(self):
        self.assertEqual(core.crap(0, 0.0), 0.0)
        self.assertEqual(core.crap(10, 1.0), 10.0)
        self.assertEqual(core.crap(10, 0.0), 110.0)
        self.assertAlmostEqual(core.crap(3, 0.5), 4.125)


class PickTest(unittest.TestCase):
    def test_exact_relative_and_suffix_keys(self):
        root = Path("/root")
        self.assertEqual(core.pick({"a.py": 1}, "a.py", root), "a.py")
        self.assertEqual(core.pick({"a.py": 1}, "/root/a.py", root), "a.py")
        self.assertEqual(core.pick({"pkg/a.py": 1}, "a.py", root), "pkg/a.py")
        self.assertEqual(core.pick({"a.py": 1}, "/root/pkg/a.py", root), "a.py")

    def test_unknown_path_returns_none(self):
        self.assertIsNone(core.pick({"b.py": 1}, "a.py", Path("/root")))


class RunTest(unittest.TestCase):
    def test_missing_command_returns_127(self):
        rc, out = core.run(["code-gates-no-such-binary"], Path.cwd(), 30)
        self.assertEqual(rc, 127)
        self.assertIn("нет команды", out)

    def test_output_is_truncated_to_limit(self):
        rc, out = core.run([sys.executable, "-c", "print('x' * 100)"], Path.cwd(), 60, limit=10)
        self.assertEqual(rc, 0)
        self.assertEqual(out, "x" * 9 + "\n")

    def test_full_output_without_limit(self):
        rc, out = core.run([sys.executable, "-c", "print('y' * 50)"], Path.cwd(), 60, limit=None)
        self.assertEqual((rc, len(out)), (0, 51))

    def test_timeout_returns_124(self):
        with unittest.mock.patch.object(core.subprocess, "run",
                                        side_effect=subprocess.TimeoutExpired(cmd="x", timeout=1)):
            rc, out = core.run(["sleep", "10"], Path.cwd(), 1)
        self.assertEqual(rc, 124)
        self.assertIn("таймаут 1s", out)


class ToolMissingTest(unittest.TestCase):
    def test_absent_binary(self):
        with unittest.mock.patch.object(core.shutil, "which", return_value=None):
            self.assertEqual(core.tool_missing("radon"), "нет radon")
            self.assertFalse(core.which("radon"))

    def test_binary_fails_to_run(self):
        with unittest.mock.patch.object(core.shutil, "which", return_value="/bin/radon"), \
                unittest.mock.patch.object(core, "run", return_value=(1, "boom")):
            self.assertEqual(core.tool_missing("radon"), "radon не запускается (rc=1): boom")
            self.assertTrue(core.which("radon"))

    def test_working_binary(self):
        with unittest.mock.patch.object(core.shutil, "which", return_value="/bin/radon"), \
                unittest.mock.patch.object(core, "run", return_value=(0, "radon 6")):
            self.assertIsNone(core.tool_missing("radon"))


class VenvPythonTest(unittest.TestCase):
    def test_shebang_interpreter(self):
        with tempfile.TemporaryDirectory() as tmp:
            script = Path(tmp) / "radon"
            script.write_text("#!python -E\nbody\n", encoding="utf-8")
            with unittest.mock.patch.object(core.shutil, "which", return_value=str(script)):
                self.assertEqual(core.venv_python("radon"), "python")

    def test_absent_binary_and_unreadable_file(self):
        with unittest.mock.patch.object(core.shutil, "which", return_value=None):
            self.assertIsNone(core.venv_python("radon"))
        with unittest.mock.patch.object(core.shutil, "which", return_value="/nonexistent/radon"):
            self.assertIsNone(core.venv_python("radon"))

    def test_empty_shebang(self):
        with tempfile.TemporaryDirectory() as tmp:
            script = Path(tmp) / "radon"
            script.write_text("#!\n", encoding="utf-8")
            with unittest.mock.patch.object(core.shutil, "which", return_value=str(script)):
                self.assertIsNone(core.venv_python("radon"))


if __name__ == "__main__":
    unittest.main()
