package cli

import (
	"github.com/spf13/cobra"

	"github.com/yersonargotev/moonlink/internal/app"
)

func newPRCmd(a *app.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pr",
		Short: "List and manage a project's pull requests",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newItemListCmd(a, app.KindPullRequest, "List the open pull requests you authored, are assigned to, or are asked to review (or all with --all) in one project, or in every reachable one plus your My work without --project"),
		newViewCmd(a, app.KindPullRequest, "Print the conversation of a pull request: its description, then its comments and reviews in the order they were written"),
		newAssignCmd(a, app.KindPullRequest, assign), newAssignCmd(a, app.KindPullRequest, unassign), newCommentCmd(a, app.KindPullRequest),
		newStatusCmd(a, app.KindPullRequest))
	return cmd
}
