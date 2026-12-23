import importlib.machinery
import importlib.util
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

GATE = Path(__file__).resolve().parents[1] / "code-gates"

# WHY: загрузка файла без расширения пишет scripts/__pycache__ рядом с кодом — мусор в git status.
sys.dont_write_bytecode = True
loader = importlib.machinery.SourceFileLoader("code_gates", str(GATE))
spec = importlib.util.spec_from_loader("code_gates", loader)
code_gates = importlib.util.module_from_spec(spec)
# WHY: @dataclass ищет свой класс в sys.modules[cls.__module__] — без регистрации модуля exec падает на python 3.14.
sys.modules["code_gates"] = code_gates
loader.exec_module(code_gates)

LOCK_LEGACY = """package fixture

import "fmt"

func lockLegacy(leg string, relock func() (func(), error)) (func(), error) {
	if relock == nil {
		return func() {}, nil
	}
	release, err := relock()
	if err != nil {
		return nil, fmt.Errorf("relock %s: %w", leg, err)
	}
	return release, nil
}
"""

LOCK_LEGACY_TEST = """package fixture

import "testing"

func TestLockLegacyNil(t *testing.T) {
	release, err := lockLegacy("leg", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	release()
}
"""


def git(root, *args):
    subprocess.run(
        ["git", "-c", "commit.gpgsign=false", "-c", "user.email=t@example.com",
         "-c", "user.name=t", *args],
        cwd=root, check=True, capture_output=True, text=True,
    )


class CrapGoTest(unittest.TestCase):
    @unittest.skipUnless(shutil.which("go") and shutil.which("lizard"), "нужны go и lizard")
    def test_crap_go_skips_zero_stmt_function(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "go.mod").write_text("module fixture\n\ngo 1.26\n", encoding="utf-8")
            source = root / "legacy.go"
            source.write_text(LOCK_LEGACY, encoding="utf-8")
            (root / "legacy_test.go").write_text(LOCK_LEGACY_TEST, encoding="utf-8")
            row = code_gates.gate_crap_go(root, [source])
        self.assertEqual(row.gate, "CRAP[go]")
        self.assertNotEqual(row.status, code_gates.FAIL, row.detail)


class ChangedFilesTest(unittest.TestCase):
    @unittest.skipUnless(shutil.which("git"), "нужен git")
    def test_changed_files_base(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            git(root, "init", "-b", "main")
            (root / "first.py").write_text("FIRST = 1\n", encoding="utf-8")
            git(root, "add", "first.py")
            git(root, "commit", "-m", "first")
            base = subprocess.run(["git", "rev-parse", "HEAD"], cwd=root, check=True,
                                  capture_output=True, text=True).stdout.strip()
            (root / "second.py").write_text("SECOND = 2\n", encoding="utf-8")
            git(root, "add", "second.py")
            git(root, "commit", "-m", "second")
            rc, files, error = code_gates.changed_files(root, base=base)
            names = {path.name for path in files}
        self.assertEqual(rc, 0, error)
        self.assertIn("second.py", names)
        self.assertNotIn("first.py", names)


if __name__ == "__main__":
    unittest.main()
