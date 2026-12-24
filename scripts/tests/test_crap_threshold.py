import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

sys.dont_write_bytecode = True

CRAP_SCRIPT = Path(
    os.environ.get("CRAP_SCRIPT", Path(__file__).resolve().parents[1] / "crap.sh")
)
GO_MOD = "module fixture\n\ngo 1.26\n"
TOTAL_LINE = "total:\t(statements)\t50.0%\n"


def go_stub(cover_lines):
    body = "".join(cover_lines) + TOTAL_LINE
    return (
        "#!/usr/bin/env bash\n"
        'for arg in "$@"; do\n'
        "  case $arg in\n"
        '    -coverprofile=*) : >"${arg#-coverprofile=}" ;;\n'
        "    -func=*) cat <<'COVER_EOF'\n"
        f"{body}"
        "COVER_EOF\n"
        "      ;;\n"
        "  esac\n"
        "done\n"
        "exit 0\n"
    )


def gocyclo_stub(cyc_lines):
    body = "".join(cyc_lines)
    return (
        "#!/usr/bin/env bash\n"
        "cat <<'CYC_EOF'\n"
        f"{body}"
        "CYC_EOF\n"
        "exit 0\n"
    )


def function(cc, cov, func="writeRow", path="internal/store/store_write.go", line=42, pkg="store"):
    cover = f"{path}:{line}:\t{func}\t{cov}%\n"
    cyc = f"{cc} {pkg} {func} {path}:{line}:1\n"
    return cover, cyc


@unittest.skipUnless(
    subprocess.run(["bash", "-c", "exit 0"], capture_output=True).returncode == 0,
    "bash is required",
)
class CrapThresholdTest(unittest.TestCase):
    def run_crap(self, args, functions=()):
        cover_lines, cyc_lines = [], []
        for cover, cyc in functions:
            cover_lines.append(cover)
            cyc_lines.append(cyc)
        with tempfile.TemporaryDirectory() as tmp:
            tmp = Path(tmp)
            root = tmp / "root"
            root.mkdir()
            (root / "go.mod").write_text(GO_MOD)
            bin_dir = tmp / "bin"
            bin_dir.mkdir()
            for name, text in (("go", go_stub(cover_lines)), ("gocyclo", gocyclo_stub(cyc_lines))):
                stub = bin_dir / name
                stub.write_text(text)
                stub.chmod(0o755)
            env = dict(os.environ)
            env["PATH"] = f"{bin_dir}{os.pathsep}{env['PATH']}"
            env["GOCYCLO"] = str(bin_dir / "gocyclo")
            return subprocess.run(
                ["bash", str(CRAP_SCRIPT), "--root", str(root), *args],
                env=env,
                capture_output=True,
                text=True,
            )

    def test_just_above_threshold_exceeds(self):
        result = self.run_crap(["--threshold", "30"], [function(6, "12.6")])
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertIn("threshold: CRAP > 30 — 1 function(s) exceed", result.stdout)

    def test_exactly_at_threshold_passes(self):
        result = self.run_crap(["--threshold", "30"], [function(5, "0.0")])
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("threshold: CRAP > 30 — none exceed", result.stdout)

    def test_threshold_zero_fails(self):
        result = self.run_crap(["--threshold", "0"], [function(5, "0.0")])
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertIn("1 function(s) exceed", result.stdout)

    def test_high_threshold_passes(self):
        result = self.run_crap(["--threshold", "1000"], [function(6, "12.6")])
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("threshold: CRAP > 1000 — none exceed", result.stdout)

    def test_without_threshold_no_block(self):
        result = self.run_crap([], [function(6, "12.6")])
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertNotIn("threshold:", result.stdout)

    def test_bad_threshold_values(self):
        for value in ("x", "-1", "1.5"):
            result = self.run_crap(["--threshold", value], [function(6, "12.6")])
            self.assertEqual(result.returncode, 2, f"--threshold {value}: {result.stderr}")

    def test_threshold_without_value(self):
        result = self.run_crap(["--threshold"], [function(6, "12.6")])
        self.assertEqual(result.returncode, 2, result.stderr)

    def test_help_mentions_threshold(self):
        result = self.run_crap(["-h"])
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("--threshold", result.stdout)


if __name__ == "__main__":
    unittest.main()
