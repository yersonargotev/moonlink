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
	"runtime"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/cli/go-gh/v2/pkg/browser"
	"github.com/yersonargotev/moonlink/internal/app"
)

// OS is the real machine.
type OS struct {
	home      string
	configDir string
	cacheDir  string
	gh        string // the gh to run for Command.Name "gh"; "" finds it on PATH
}

// NewOS returns an OS whose file access is rooted at home, with the user
// config directory at configDir and the user cache directory at cacheDir.
func NewOS(home, configDir, cacheDir string) *OS {
	return &OS{home: home, configDir: configDir, cacheDir: cacheDir}
}

// UseGH makes Exec run path whenever a command names "gh". The desktop
// app, which may start without gh on its PATH, sets the gh it resolved.
func (o *OS) UseGH(path string) { o.gh = path }

func (o *OS) Platform() string { return runtime.GOOS }

func (o *OS) Home() string { return o.home }

func (o *OS) Getenv(key string) string { return os.Getenv(key) }

func (o *OS) ConfigDir() string { return o.configDir }

func (o *OS) CacheDir() string { return o.cacheDir }

func (o *OS) ReadFile(name string) ([]byte, error) { return os.ReadFile(name) }

func (o *OS) ReadDir(name string) ([]fs.DirEntry, error) { return os.ReadDir(name) }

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

func (o *OS) MkdirAll(path string, perm fs.FileMode) error { return os.MkdirAll(path, perm) }

func (o *OS) Remove(name string) error { return os.Remove(name) }

func (o *OS) Exec(ctx context.Context, c app.Command) ([]byte, error) {
	name := c.Name
	if name == "gh" && o.gh != "" {
		name = o.gh
	}
	cmd := exec.CommandContext(ctx, name, c.Args...)
	if len(c.Env) > 0 {
		cmd.Env = append(os.Environ(), c.Env...)
	}
	if c.Interactive {
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("%s: %w", c, err)
		}
		return nil, nil
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return out, fmt.Errorf("%s: %w: %s", c, err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// OpenBrowser opens url with gh's browser rules (GH_BROWSER, gh's `browser`
// config, BROWSER, then the OS default). The launcher's output is
// discarded so it cannot corrupt the TUI.
func (o *OS) OpenBrowser(url string) error {
	return browser.New("", io.Discard, io.Discard).Browse(url)
}

// CopyToClipboard writes text with the OS clipboard tools.
func (o *OS) CopyToClipboard(text string) error { return clipboard.WriteAll(text) }

// Clock is the wall clock.
type Clock struct{}

func (Clock) Now() time.Time { return time.Now() }

func (Clock) After(d time.Duration) <-chan time.Time { return time.After(d) }
