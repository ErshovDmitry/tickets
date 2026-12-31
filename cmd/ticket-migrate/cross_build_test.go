package main

// WHY: the build matrix writes artifacts into dist/, so it runs only when
// TICKETS_CROSS_BUILD is set; the ordinary `go test ./...` stays hermetic and
// never writes into the repo.

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

type distTarget struct {
	goos, goarch, out string
}

var distTargets = []distTarget{
	{"linux", "amd64", "ticket-migrate-linux-amd64"},
	{"linux", "arm64", "ticket-migrate-linux-arm64"},
	{"darwin", "amd64", "ticket-migrate-darwin-amd64"},
	{"darwin", "arm64", "ticket-migrate-darwin-arm64"},
	{"windows", "amd64", "ticket-migrate.exe"},
	{"windows", "arm64", "ticket-migrate-windows-arm64.exe"},
}

func TestCrossBuildDist(t *testing.T) {
	if os.Getenv("TICKETS_CROSS_BUILD") == "" {
		t.Skip("TICKETS_CROSS_BUILD not set; skipping the dist/ build matrix")
	}
	// WHY: dist/ is gitignored and absent in a clean checkout, and go build -o does not create the parent directory.
	if err := os.MkdirAll(filepath.Join("..", "..", "dist"), 0o755); err != nil {
		t.Fatalf("create dist/: %v", err)
	}
	for _, tgt := range distTargets {
		t.Run(tgt.goos+"/"+tgt.goarch, func(t *testing.T) {
			out := filepath.Join("..", "..", "dist", tgt.out)
			cmd := exec.Command("go", "build", "-o", out, ".")
			cmd.Env = append(os.Environ(),
				"CGO_ENABLED=0",
				"GOOS="+tgt.goos,
				"GOARCH="+tgt.goarch,
			)
			if msg, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("go build %s/%s: %v\n%s", tgt.goos, tgt.goarch, err, msg)
			}
			info, err := os.Stat(out)
			if err != nil {
				t.Fatalf("artifact %s: %v", out, err)
			}
			if info.Size() == 0 {
				t.Fatalf("artifact %s is empty", out)
			}
		})
	}
}
