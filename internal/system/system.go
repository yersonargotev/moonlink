// Package system holds the production adapters for the app.System and
// app.Clock ports: the real filesystem, os/exec, and the wall clock.
package system

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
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

// Clock is the wall clock.
type Clock struct{}

func (Clock) Now() time.Time { return time.Now() }
