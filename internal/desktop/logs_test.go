package desktop_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/desktop"
	"github.com/yersonargotev/moonlink/internal/fake"
)

func TestLogsGoToLibraryLogsMoonLink(t *testing.T) {
	sys := fake.NewSystem(t)
	if got, want := desktop.LogDir(sys), filepath.Join(sys.Home(), "Library", "Logs", "MoonLink"); got != want {
		t.Errorf("LogDir = %q, want %q", got, want)
	}
}

func TestOpenLogAppendsAcrossLaunchesAndKeepsOneOldFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Logs", "MoonLink")
	writeLaunch := func(line string) {
		t.Helper()
		f, err := desktop.OpenLog(dir)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.WriteString(line + "\n"); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}

	writeLaunch("first launch")
	writeLaunch("second launch")
	if got := read(t, filepath.Join(dir, "moonlink.log")); got != "first launch\nsecond launch\n" {
		t.Errorf("moonlink.log = %q, want both launches", got)
	}

	big := strings.Repeat("x", desktop.MaxLogSize)
	writeLaunch(big)
	writeLaunch("after the limit")
	if got := read(t, filepath.Join(dir, "moonlink.log")); got != "after the limit\n" {
		t.Errorf("moonlink.log = %q, want a fresh file past the limit", got)
	}
	if got := read(t, filepath.Join(dir, "moonlink.log.1")); !strings.HasSuffix(got, big+"\n") {
		t.Errorf("moonlink.log.1 does not hold the previous log")
	}
}

func TestAPinnedProjectThatCannotBeReadIsLogged(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	a, _, gh := healthyMachine(t)
	gh.FailBoard("github.com", "tok-acme", "acme", 12, errors.New("rate limited"))

	if _, err := desktop.New(a).Sidebar(context.Background()); err != nil {
		t.Fatal(err)
	}

	if out := buf.String(); !strings.Contains(out, "acme/12") || !strings.Contains(out, "rate limited") {
		t.Errorf("log = %q, want the project and its error", out)
	}
}

func read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
