package main_test

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// The release build injects the version with this exact -ldflags path, so a
// module path change that misses it ships binaries that say "dev".
func TestVersionLdflagsSetTheReportedVersion(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	bin := filepath.Join(t.TempDir(), "moonlink")
	if runtime.GOOS == "windows" {
		bin += ".exe" // exec only runs files with a PATHEXT extension
	}
	build := exec.Command("go", "build", "-o", bin,
		"-ldflags", "-X github.com/yersonargotev/moonlink/internal/app.Version=v9.8.7", ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	for _, arg := range []string{"version", "--version"} {
		out, err := exec.Command(bin, arg).Output()
		if err != nil {
			t.Fatalf("moonlink %s: %v", arg, err)
		}
		if got, want := string(out), "moonlink v9.8.7\n"; got != want {
			t.Fatalf("moonlink %s = %q, want %q", arg, got, want)
		}
	}
}
