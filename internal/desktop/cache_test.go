package desktop_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/desktop"
)

// logged sends slog's default logger to a buffer for the rest of the test.
func logged(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestARefreshThatCannotSaveTheCacheSaysSoAndKeepsTheBoards(t *testing.T) {
	log := logged(t)
	a, sys, _ := healthyMachine(t)
	if err := sys.MkdirAll(board.CachePath(sys), 0o755); err != nil { // a directory where the cache file goes
		t.Fatal(err)
	}

	got, err := desktop.New(a).Sidebar(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(got.SaveError, "save cache: ") {
		t.Errorf("SaveError = %q, want the cache's write error, as the TUI says it", got.SaveError)
	}
	if len(got.Projects) != 2 || got.Projects[0].Error != "" {
		t.Errorf("projects = %+v, want both read", got.Projects)
	}
	if !strings.Contains(log.String(), "save cache") {
		t.Errorf("log = %q, want the cache's write error", log.String())
	}
}
