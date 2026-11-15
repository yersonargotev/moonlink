package main_test

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// The release build injects the version with this exact -ldflags path, so a
// module path change that misses it ships binaries that say "dev".
func TestVersionLdflagsSetTheReportedVersion(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	bin := filepath.Join(t.TempDir(), "moonlink")
	build := exec.Command("go", "build", "-o", bin,
		"-ldflags", "-X github.com/yersonargotev/moonlink/internal/app.Version=v9.8.7", ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	out, err := exec.Command(bin, "version").Output()
	if err != nil {
		t.Fatalf("moonlink version: %v", err)
	}
	if got, want := string(out), "moonlink v9.8.7\n"; got != want {
		t.Fatalf("moonlink version = %q, want %q", got, want)
	}
}
