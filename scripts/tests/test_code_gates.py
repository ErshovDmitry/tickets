import shutil
import subprocess
import sys
import tempfile
import unittest
import unittest.mock
from pathlib import Path

SCRIPTS_DIR = Path(__file__).resolve().parents[1]
GATE = SCRIPTS_DIR / "code-gates"

# WHY: загрузка пакета пишет scripts/code_gates/__pycache__ рядом с кодом — мусор в git status.
sys.dont_write_bytecode = True
sys.path.insert(0, str(SCRIPTS_DIR))

from code_gates import core, crap, gates

HOOKS = """package fixture

var deleteEntryHook = func(ref string) {}
"""

HOOKS_TEST = """package fixture

import "testing"

func TestDeleteEntryHook(t *testing.T) {
\tdeleteEntryHook("ref")
}
"""


def git(root, *args):
    subprocess.run(
        ["git", "-c", "commit.gpgsign=false", "-c", "user.email=t@example.com",
         "-c", "user.name=t", *args],
        cwd=root, check=True, capture_output=True, text=True,
    )


def git_repo_with_two_commits(root):
    git(root, "init", "-b", "main")
    (root / "first.py").write_text("FIRST = 1\n", encoding="utf-8")
    git(root, "add", "first.py")
    git(root, "commit", "-m", "first")
    base = subprocess.run(["git", "rev-parse", "HEAD"], cwd=root, check=True,
                          capture_output=True, text=True).stdout.strip()
    (root / "second.py").write_text("SECOND = 2\n", encoding="utf-8")
    git(root, "add", "second.py")
    git(root, "commit", "-m", "second")
    return base


class CrapGoTest(unittest.TestCase):
    @unittest.skipUnless(shutil.which("go") and shutil.which("lizard"), "нужны go и lizard")
    def test_crap_go_skips_zero_stmt_function(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "go.mod").write_text("module fixture\n\ngo 1.26\n", encoding="utf-8")
            source = root / "hooks.go"
            source.write_text(HOOKS, encoding="utf-8")
            (root / "hooks_test.go").write_text(HOOKS_TEST, encoding="utf-8")
            row = crap.gate_crap_go(root, [source])
        self.assertEqual(row.gate, "CRAP[go]")
        self.assertNotEqual(row.status, core.FAIL, row.detail)


class CommentsGateTest(unittest.TestCase):
    def test_comments_gate_disabled_returns_skip(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            path = root / "a.py"
            path.write_text("# простой комментарий\nX = 1\n", encoding="utf-8")
            row = gates.gate_comments(root, [path])
        self.assertEqual(row.status, core.SKIP, row.detail)
        self.assertEqual(row.gate, "комментарии")

    def test_comments_gate_enabled_flags_bare_comment(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            path = root / "a.py"
            path.write_text("# простой комментарий\nX = 1\n", encoding="utf-8")
            with unittest.mock.patch.object(gates, "COMMENTS_GATE", True):
                row = gates.gate_comments(root, [path])
        self.assertEqual(row.status, core.FAIL, row.detail)

    def test_comments_gate_enabled_passes_file_without_comments(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            path = root / "a.py"
            path.write_text("VALUE = 1\n", encoding="utf-8")
            with unittest.mock.patch.object(gates, "COMMENTS_GATE", True):
                row = gates.gate_comments(root, [path])
        self.assertEqual(row.status, core.OK, row.detail)

    def test_comments_gate_enabled_passes_why_comment(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            path = root / "a.py"
            path.write_text("# WHY: потому что так надо\nX = 1\n", encoding="utf-8")
            with unittest.mock.patch.object(gates, "COMMENTS_GATE", True):
                row = gates.gate_comments(root, [path])
        self.assertEqual(row.status, core.OK, row.detail)


class ChangedFilesTest(unittest.TestCase):
    @unittest.skipUnless(shutil.which("git"), "нужен git")
    def test_changed_files_base(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            base = git_repo_with_two_commits(root)
            rc, files, error = core.changed_files(root, base=base)
            names = {path.name for path in files}
        self.assertEqual(rc, 0, error)
        self.assertIn("second.py", names)
        self.assertNotIn("first.py", names)


class CliBaseTest(unittest.TestCase):
    @unittest.skipUnless(shutil.which("git") and shutil.which("lizard"), "нужны git и lizard")
    def test_cli_diff_base_checks_only_new_file(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            base = git_repo_with_two_commits(root)
            proc = subprocess.run(
                [sys.executable, str(GATE), "--diff", "--base", base, "--no-tests"],
                cwd=root, capture_output=True, text=True,
            )
        self.assertIn("файлов проверено: 1", proc.stdout)
        # WHY: без gitleaks гейт секретов уходит в «не проверено», а код возврата становится 2 (шапка скрипта).
        self.assertEqual(proc.returncode, 0 if shutil.which("gitleaks") else 2,
                         proc.stdout + proc.stderr)

    def test_cli_base_without_diff_is_rejected(self):
        proc = subprocess.run(
            [sys.executable, str(GATE), "--base", "HEAD"],
            cwd=GATE.parent, capture_output=True, text=True,
        )
        self.assertEqual(proc.returncode, 2, proc.stdout + proc.stderr)
        self.assertIn("--base требует --diff", proc.stderr)

    def test_cli_help_exits_zero(self):
        proc = subprocess.run(
            [sys.executable, str(GATE), "--help"],
            cwd=GATE.parent, capture_output=True, text=True,
        )
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertIn("--no-tests", proc.stdout)


if __name__ == "__main__":
    unittest.main()
