// Package system holds the production adapters for the app.System and
// app.Clock ports: the real filesystem, os/exec, and the wall clock.
package system

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/cli/go-gh/v2/pkg/browser"
)

// OS is the real machine.
type OS struct {
	home      string
	configDir string
}

// NewOS returns an OS whose file access is rooted at home, with the user
// config directory at configDir.
func NewOS(home, configDir string) *OS { return &OS{home: home, configDir: configDir} }

func (o *OS) Home() string { return o.home }

func (o *OS) ConfigDir() string { return o.configDir }

func (o *OS) ReadFile(name string) ([]byte, error) { return os.ReadFile(name) }

// WriteFile writes data to a temp file beside name and renames it into
// place, so a crash never leaves a half-written file.
func (o *OS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	dir := filepath.Dir(name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(name)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // no-op after a successful rename
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(perm); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), name)
}

func (o *OS) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return out, fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// OpenBrowser opens url with gh's browser rules (GH_BROWSER, gh's `browser`
// config, BROWSER, then the OS default). The launcher's output is
// discarded so it cannot corrupt the TUI.
func (o *OS) OpenBrowser(url string) error {
	return browser.New("", io.Discard, io.Discard).Browse(url)
}

// Clock is the wall clock.
type Clock struct{}

func (Clock) Now() time.Time { return time.Now() }
