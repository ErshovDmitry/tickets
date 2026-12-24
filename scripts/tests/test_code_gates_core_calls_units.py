"""Unit-тесты code_gates.core: аргументы вызовов, тексты сообщений и ветвления обхода."""

import subprocess
import tempfile
import unittest
import unittest.mock
from pathlib import Path

try:
    from .gate_loader import load
except ImportError:
    from gate_loader import load

core = load("core")


class ToolMissingCallsTest(unittest.TestCase):
    def test_which_receives_binary_name(self):
        with unittest.mock.patch.object(core.shutil, "which", return_value=None) as which_mock:
            self.assertEqual(core.tool_missing("radon"), "нет radon")
        self.assertEqual(which_mock.call_args, unittest.mock.call("radon"))

    def test_version_probe_arguments(self):
        with unittest.mock.patch.object(core.shutil, "which", return_value="/bin/radon"), \
                unittest.mock.patch.object(core, "run", return_value=(0, "radon 6")) as run_mock:
            self.assertIsNone(core.tool_missing("radon"))
        self.assertEqual(run_mock.call_args,
                         unittest.mock.call(["/bin/radon", "--version"], Path.cwd(), 30))

    def test_failure_detail_keeps_last_160_characters(self):
        with unittest.mock.patch.object(core.shutil, "which", return_value="/bin/radon"), \
                unittest.mock.patch.object(core, "run", return_value=(1, "a" * 200)):
            self.assertEqual(core.tool_missing("radon"), f"radon не запускается (rc=1): {'a' * 160}")

    def test_empty_output_placeholder(self):
        with unittest.mock.patch.object(core.shutil, "which", return_value="/bin/radon"), \
                unittest.mock.patch.object(core, "run", return_value=(1, "  \n")):
            self.assertEqual(core.tool_missing("radon"), "radon не запускается (rc=1): пустой вывод")


class RunArgumentsTest(unittest.TestCase):
    def proc(self, stdout="", stderr="", returncode=0):
        return subprocess.CompletedProcess(args=["x"], returncode=returncode, stdout=stdout, stderr=stderr)

    def test_subprocess_arguments_and_default_timeout(self):
        with unittest.mock.patch.object(core.subprocess, "run", return_value=self.proc()) as run_mock:
            rc, out = core.run(["x"], Path.cwd())
        self.assertEqual((rc, out), (0, ""))
        self.assertEqual(run_mock.call_args, unittest.mock.call(
            ["x"], cwd=Path.cwd(), capture_output=True, text=True, timeout=900))

    def test_default_limit_keeps_last_4000_characters(self):
        proc = self.proc(stdout="x" * 3000, stderr="y" * 2000)
        with unittest.mock.patch.object(core.subprocess, "run", return_value=proc):
            rc, out = core.run(["x"], Path.cwd())
        self.assertEqual((rc, len(out)), (0, 4000))
        self.assertEqual(out, ("x" * 3000 + "y" * 2000)[-4000:])

    def test_timeout_message_joins_command_with_spaces(self):
        expired = subprocess.TimeoutExpired(cmd="x", timeout=1)
        with unittest.mock.patch.object(core.subprocess, "run", side_effect=expired):
            rc, out = core.run(["sleep", "10"], Path.cwd(), 1)
        self.assertEqual((rc, out), (124, "таймаут 1s: sleep 10"))


class IterCodeWalkTest(unittest.TestCase):
    def test_skipped_entries_do_not_stop_the_walk(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "skip.txt").write_text("x", encoding="utf-8")
            (root / "vendor").mkdir()
            (root / "vendor" / "v.py").write_text("x", encoding="utf-8")
            (root / "pkg").mkdir()
            (root / "pkg" / "good.py").write_text("x", encoding="utf-8")
            ordered = [root / "skip.txt", root / "vendor" / "v.py", root / "pkg" / "good.py"]
            with unittest.mock.patch.object(type(root), "rglob", return_value=ordered):
                found = core.iter_code(root)
        self.assertEqual([path.name for path in found], ["good.py"])


class ChangedFilesCommandsTest(unittest.TestCase):
    def test_commands_and_run_arguments(self):
        calls = []

        def fake_run(*args, **kwargs):
            calls.append((args, kwargs))
            return 0, ""

        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            with unittest.mock.patch.object(core, "run", side_effect=fake_run):
                result = core.changed_files(root)
        self.assertEqual(result, (0, [], ""))
        self.assertEqual([args for args, _ in calls], [
            (["git", "diff", "--name-only", "HEAD"], root, 120),
            (["git", "ls-files", "--others", "--exclude-standard"], root, 120),
        ])
        self.assertEqual([kwargs for _, kwargs in calls], [{"limit": None}, {"limit": None}])

    def test_base_adds_comparison_command_first(self):
        commands = []

        def fake_run(cmd, *_args, **_kwargs):
            commands.append(cmd)
            return 0, ""

        with unittest.mock.patch.object(core, "run", side_effect=fake_run):
            core.changed_files(Path("."), base="main")
        self.assertEqual(commands, [
            ["git", "diff", "--name-only", "main...HEAD"],
            ["git", "diff", "--name-only", "HEAD"],
            ["git", "ls-files", "--others", "--exclude-standard"],
        ])

    def test_error_output_keeps_last_300_characters(self):
        with unittest.mock.patch.object(core, "run", return_value=(128, "e" * 500)):
            result = core.changed_files(Path("."))
        self.assertEqual(result, (128, [], "e" * 300))

    def test_names_from_all_commands_are_merged(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "a.py").write_text("x", encoding="utf-8")
            (root / "b.py").write_text("x", encoding="utf-8")
            outputs = iter([(0, "a.py\n"), (0, "b.py\n")])
            with unittest.mock.patch.object(core, "run", side_effect=lambda *a, **k: next(outputs)):
                rc, files, error = core.changed_files(root)
        self.assertEqual((rc, error), (0, ""))
        self.assertEqual([path.name for path in files], ["a.py", "b.py"])


class DetectManifestsTest(unittest.TestCase):
    def detect_in(self, manifests, sources=()):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            for name in (*manifests, *sources):
                (root / name).write_text("x\n", encoding="utf-8")
            return core.detect(root)

    def test_python_manifests(self):
        for name in ("pyproject.toml", "setup.py", "requirements.txt", "tox.ini"):
            with self.subTest(name=name):
                self.assertEqual(self.detect_in([name]), ["python"])

    def test_cmake_manifest_with_sources(self):
        self.assertEqual(self.detect_in(["CMakeLists.txt"], ["main.c"]), ["c/cpp"])

    def test_each_c_suffix_is_recognised(self):
        for suffix in (".c", ".cpp", ".cc", ".h", ".hpp"):
            with self.subTest(suffix=suffix):
                self.assertEqual(self.detect_in(["Makefile"], [f"main{suffix}"]), ["c/cpp"])


class PickKeysTest(unittest.TestCase):
    def test_relative_key_matches_absolute_path_under_root(self):
        self.assertEqual(core.pick({"pkg/a.py": 1}, "/root/a.py", Path("/root")), "pkg/a.py")

    def test_path_outside_root_is_matched_by_suffix(self):
        self.assertEqual(core.pick({"a.py": 1}, "/other/a.py", Path("/root")), "a.py")

    def test_resolved_key_matches_unnormalised_path(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp).resolve()
            (root / "a.py").write_text("x", encoding="utf-8")
            (root / "pkg").mkdir()
            path = str(root / "pkg" / ".." / "a.py")
            key = str(root / "a.py")
            self.assertEqual(core.pick({key: 1}, path, root), key)


class VenvPythonReadTest(unittest.TestCase):
    def test_which_receives_binary_name(self):
        with unittest.mock.patch.object(core.shutil, "which", return_value=None) as which_mock:
            self.assertIsNone(core.venv_python("radon"))
        self.assertEqual(which_mock.call_args, unittest.mock.call("radon"))

    def test_shebang_is_read_as_utf8_with_replace(self):
        with unittest.mock.patch.object(core.shutil, "which", return_value="/bin/radon"), \
                unittest.mock.patch.object(core.Path, "read_text",
                                           return_value="#!python -E\n") as read_mock:
            self.assertEqual(core.venv_python("radon"), "python")
        self.assertEqual(read_mock.call_args, unittest.mock.call(encoding="utf-8", errors="replace"))


if __name__ == "__main__":
    unittest.main()
