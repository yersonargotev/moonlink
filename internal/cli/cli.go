// Package cli is MoonLink's command-line surface, built on Cobra.
//
// Run is the single entry point used by main and by tests. It builds a fresh
// root command for every call so flag state never leaks between runs.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/cobra"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/tui"
)

// Run executes MoonLink with args and returns the process exit code.
func Run(ctx context.Context, a *app.App, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	root := newRootCmd(a)
	root.SetArgs(args)
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)
	err := root.ExecuteContext(ctx)
	var code exitCode
	switch {
	case err == nil:
		return 0
	case errors.As(err, &code):
		return int(code)
	default:
		fmt.Fprintln(stderr, "Error:", err)
		return 1
	}
}

// exitCode is returned by a command that has already reported its outcome
// and only needs a non-zero exit status.
type exitCode int

func (c exitCode) Error() string { return fmt.Sprintf("exit status %d", int(c)) }

func newRootCmd(a *app.App) *cobra.Command {
	root := &cobra.Command{
		Use:           "moonlink",
		Short:         "View and manage GitHub Projects, issues, and pull requests",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := tea.NewProgram(tui.New(a),
				tea.WithContext(cmd.Context()),
				tea.WithInput(cmd.InOrStdin()),
				tea.WithOutput(cmd.OutOrStdout()),
			).Run()
			return err
		},
	}
	// --version prints what the version command prints.
	root.Version = app.Version
	root.SetVersionTemplate("moonlink {{.Version}}\n")
	root.Flags().Bool("version", false, "Print the MoonLink version")
	root.AddCommand(newVersionCmd(), newInitCmd(a), newDoctorCmd(a), newProjectCmd(a), newRepoCmd(a), newIssueCmd(a), newPRCmd(a), newTodayCmd(a), newSetupCmd(a), newSkillCmd(a), newPackagesCmd(a), newGHCmd(a))
	return root
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the MoonLink version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), "moonlink", app.Version)
			return err
		},
	}
}

// notInstalled points a missing tool at moonlink setup.
func notInstalled(err error) error { return fmt.Errorf("%w; run moonlink setup to install it", err) }

// passedThrough is the outcome of a tool run attached to the terminal:
// missing when it is not on PATH, and its own exit status when it failed,
// which it has already reported.
func passedThrough(err, missing error) error {
	var status interface{ ExitCode() int }
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return missing
	case errors.As(err, &status):
		return exitCode(status.ExitCode())
	}
	return err
}

// writeJSON writes v as indented JSON, the format of every --json output.
func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
