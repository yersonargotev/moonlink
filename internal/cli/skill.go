package cli

import (
	_ "embed"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/skill"
)

// agentGuide is the text that teaches a coding agent the CLI. It ships in
// the binary so it always describes the installed version.
//
//go:embed agent_guide.md
var agentGuide string

func newSkillCmd(a *app.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skill",
		Short: "Teach coding agents to use MoonLink",
		Long: `Teach coding agents such as Claude Code and Codex to use MoonLink.

"moonlink skill setup" installs a small skill named ` + skill.Name + ` into each
agent. The skill tells the agent to run "moonlink skill show", which prints the
agent guide for the installed version, so upgrading MoonLink also updates what
agents are told.`,
		Args: cobra.NoArgs,
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "show",
		Short: "Print the agent guide: how a coding agent uses this version of MoonLink",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := io.WriteString(cmd.OutOrStdout(), agentGuide)
			return err
		},
	}, newSkillSetupCmd(a), newSkillStatusCmd(a), newSkillRemoveCmd(a))
	return cmd
}

// newSkillSetupCmd is `skill setup`. It never asks, and exits 1 when a
// destination holds a skill MoonLink did not install.
func newSkillSetupCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "setup",
		Short: "Install the " + skill.Name + " skill into Claude Code and into ~/.agents (Codex and compatible agents)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			before, err := skill.Setup(a.System)
			if err != nil {
				return err
			}
			var conflict bool
			for _, d := range before {
				switch d.State {
				case skill.Missing:
					fmt.Fprintf(cmd.OutOrStdout(), "Installed %s\n", d.Path)
				case skill.Outdated:
					fmt.Fprintf(cmd.OutOrStdout(), "Updated %s\n", d.Path)
				case skill.Installed:
					fmt.Fprintf(cmd.OutOrStdout(), "Already installed %s\n", d.Path)
				case skill.Conflict:
					conflict = true
					fmt.Fprintf(cmd.ErrOrStderr(), "Conflict %s: MoonLink did not install what is there, so it was left unchanged. Move it away and run setup again.\n", d.Path)
				}
			}
			if conflict {
				return exitCode(1)
			}
			return nil
		},
	}
}

func newSkillStatusCmd(a *app.App) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Report where the " + skill.Name + " skill is installed",
		Long: `Report where the ` + skill.Name + ` skill is installed. Each destination is one of:

  installed  the skill of this MoonLink version
  outdated   the skill of another MoonLink version; "moonlink skill setup" updates it
  missing    nothing
  conflict   something MoonLink did not install; setup and remove leave it alone`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ds := skill.Status(a.System)
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), struct {
					Destinations []skill.Destination `json:"destinations"`
				}{ds})
			}
			for _, d := range ds {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%-7s %-10s %s\n", d.Agent, d.State, d.Path); err != nil {
					return err
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the destinations as JSON")
	return cmd
}

// newSkillRemoveCmd is `skill remove`. It never asks.
func newSkillRemoveCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "remove",
		Short: "Remove the " + skill.Name + " skill that setup installed",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			before, err := skill.Remove(a.System)
			if err != nil {
				return err
			}
			for _, d := range before {
				switch d.State {
				case skill.Installed, skill.Outdated:
					fmt.Fprintf(cmd.OutOrStdout(), "Removed %s\n", d.Path)
				case skill.Missing:
					fmt.Fprintf(cmd.OutOrStdout(), "Not installed %s\n", d.Path)
				case skill.Conflict:
					fmt.Fprintf(cmd.OutOrStdout(), "Left %s: MoonLink did not install what is there\n", d.Path)
				}
			}
			return nil
		},
	}
}
