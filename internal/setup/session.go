// Package setup changes the machine so MoonLink and git work per profile.
//
// Every step goes through a Session, the shared machinery that makes setup
// safe to run and re-run:
//
//   - Session.Edit previews a file change as a unified diff, asks for
//     confirmation, backs the file up (once per run), and writes it. An
//     edit that changes nothing is skipped silently.
//   - Session.Do shows a mutating command, asks for confirmation, and runs
//     it through the app.System port.
//   - Session.OK reports something already in place.
//
// Steps decide what is missing by reading state first, so a second run
// against an already set-up machine confirms nothing and changes nothing.
// Doctor reads the same state, read-only, through inspect.go.
// With Yes set (`--yes`) confirmations are answered automatically; a
// declined confirmation returns ErrDeclined.
//
// Steps, in the order `moonlink setup` runs them: GH (install gh) once;
// per profile Auth (login, scopes, SSO; gh.go), SSH (ssh.go), Rewrites and
// Signing (git.go); then the optional APM (apm.go) and MlkAlias (alias.go). When only the
// user can act (gh refreshes only the active account and MoonLink never
// switches), Auth prints the commands to run and the profile's steps go on
// without what is missing: only the key upload waits for the scopes.
package setup

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"

	udiff "github.com/aymanbagabas/go-udiff"

	"github.com/yersonargotev/moonlink/internal/app"
)

// ErrDeclined is returned when the user answers no to a confirmation.
var ErrDeclined = errors.New("declined")

// BackupSuffix precedes the timestamp in backup file names:
// <file>.moonlink-backup-20260105T090000Z.
const BackupSuffix = ".moonlink-backup-"

// Session carries the user's answers, output, and per-run state across
// setup steps.
type Session struct {
	App *app.App
	Yes bool // answer every confirmation with yes

	in       *bufio.Reader
	out      io.Writer
	backedUp map[string]bool
	changes  int
}

// NewSession reads answers from in and writes previews and progress to out.
func NewSession(a *app.App, in io.Reader, out io.Writer, yes bool) *Session {
	return &Session{App: a, Yes: yes, in: bufio.NewReader(in), out: out, backedUp: map[string]bool{}}
}

// Changes is how many edits and commands the session has applied.
func (s *Session) Changes() int { return s.changes }

// Printf writes progress output.
func (s *Session) Printf(format string, args ...any) { fmt.Fprintf(s.out, format, args...) }

// OK reports that what is already in place needs no change.
func (s *Session) OK(what, detail string) { s.Printf("  ✓ %s: %s\n", what, detail) }

// Confirm asks question and returns ErrDeclined unless the answer is yes.
// End of input counts as no.
func (s *Session) Confirm(question string) error {
	if s.Yes {
		return nil
	}
	s.Printf("  %s [y/N] ", question)
	line, err := s.in.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if errors.Is(err, io.EOF) {
		s.Printf("\n")
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return nil
	}
	return ErrDeclined
}

// Do describes c, confirms, and runs it. Interactive commands take over the
// terminal (for example to prompt for a passphrase).
func (s *Session) Do(ctx context.Context, what string, c app.Command) ([]byte, error) {
	s.Printf("  → %s\n      $ %s\n", what, c)
	if err := s.Confirm("Run it?"); err != nil {
		return nil, err
	}
	out, err := s.App.System.Exec(ctx, c)
	if err != nil {
		return out, err
	}
	s.changes++
	return out, nil
}

// Edit applies change to the file at path. A missing file reads as empty
// and the written file gets perm. When the content changes, Edit prints a
// unified diff, confirms, backs up the existing file, and writes. It reports
// whether it wrote.
func (s *Session) Edit(path string, perm fs.FileMode, change func(old string) (string, error)) (bool, error) {
	sys := s.App.System
	data, err := sys.ReadFile(path)
	exists := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	old := string(data)
	updated, err := change(old)
	if err != nil {
		return false, err
	}
	if updated == old {
		return false, nil
	}

	shown := s.Tilde(path)
	from := "a/" + shown
	if !exists {
		from = "/dev/null"
	}
	s.Printf("  → edit %s\n", shown)
	for line := range strings.SplitSeq(strings.TrimSuffix(udiff.Unified(from, "b/"+shown, old, updated), "\n"), "\n") {
		s.Printf("      %s\n", line)
	}
	if err := s.Confirm("Write it?"); err != nil {
		return false, err
	}
	if exists && !s.backedUp[path] {
		backup := path + BackupSuffix + s.App.Clock.Now().UTC().Format("20060102T150405Z")
		if err := sys.WriteFile(backup, data, 0o600); err != nil {
			return false, fmt.Errorf("back up %s: %w", shown, err)
		}
		s.backedUp[path] = true
		s.Printf("      backed up to %s\n", s.Tilde(backup))
	}
	if err := sys.WriteFile(path, []byte(updated), perm); err != nil {
		return false, err
	}
	s.changes++
	return true, nil
}

// Tilde shows path relative to the home directory as ~/...
func (s *Session) Tilde(path string) string { return Tilde(s.App.System, path) }

// Tilde shows path relative to sys's home directory as ~/...
func Tilde(sys app.System, path string) string {
	rel, err := filepath.Rel(sys.Home(), path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return path
	}
	return "~/" + filepath.ToSlash(rel)
}

// untilde expands a leading ~/ (as ssh and git configs write it) against
// sys's home directory.
func untilde(sys app.System, path string) string {
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		return filepath.Join(sys.Home(), filepath.FromSlash(rest))
	}
	if path == "~" {
		return sys.Home()
	}
	return path
}
