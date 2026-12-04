package system_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/system"
)

func TestExecRunsGHFromTheResolvedPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as gh")
	}
	dir := t.TempDir()
	gh := filepath.Join(dir, "my-gh")
	if err := os.WriteFile(gh, []byte("#!/bin/sh\necho \"resolved gh $*\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "") // gh is not on PATH
	o := system.NewOS(dir, dir, dir)
	o.UseGH(gh)

	out, err := o.Exec(context.Background(), app.Command{Name: "gh", Args: []string{"auth", "status"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(out)); got != "resolved gh auth status" {
		t.Errorf("output = %q", got)
	}
}
