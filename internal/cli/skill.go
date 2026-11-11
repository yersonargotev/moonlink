package cli

import (
	_ "embed"
	"io"

	"github.com/spf13/cobra"
)

// agentGuide is the text that teaches a coding agent the CLI. It ships in
// the binary so it always describes the installed version.
//
//go:embed agent_guide.md
var agentGuide string

func newSkillCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skill",
		Short: "Teach coding agents to use MoonLink",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "show",
		Short: "Print the agent guide: how a coding agent uses this version of MoonLink",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := io.WriteString(cmd.OutOrStdout(), agentGuide)
			return err
		},
	})
	return cmd
}
