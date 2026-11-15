package setup

import (
	"context"
	"errors"
	"os/exec"

	"github.com/yersonargotev/moonlink/internal/apm"
)

// APM optionally installs apm, which `moonlink packages install` runs:
// Homebrew on macOS, winget on Windows, and the install command to run
// yourself on Linux. Nothing else in MoonLink needs apm, so declining or
// failing to install it skips the step without aborting setup.
func APM(ctx context.Context, s *Session) error {
	sys := s.App.System
	v, err := apm.Version(ctx, sys)
	if err == nil {
		s.OK("apm", v)
		return nil
	}
	if !errors.Is(err, apm.ErrNotInstalled) {
		s.Printf("  ! apm: not working: %v\n", err)
		return nil
	}
	c, hint, ok := apm.InstallCommand(sys.Platform())
	if !ok {
		s.Printf("  - apm: not installed; %s\n", hint)
		return nil
	}
	switch _, err := s.Do(ctx, "install apm, for moonlink packages install", c); {
	case errors.Is(err, ErrDeclined):
		s.Printf("  - apm: skipped\n")
		return nil
	case errors.Is(err, exec.ErrNotFound):
		s.Printf("  ! apm: %v\n      %s\n", err, hint)
		return nil
	case err != nil:
		return err
	}
	v, err = apm.Version(ctx, sys)
	if err != nil {
		s.Printf("  ! apm: still not available after installing it (%v); open a new terminal and re-run moonlink setup\n", err)
		return nil
	}
	s.OK("apm", v)
	return nil
}
