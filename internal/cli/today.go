package cli

import (
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/board"
	"github.com/moonlink-cli/moonlink/internal/config"
	"github.com/moonlink-cli/moonlink/internal/display"
	"github.com/moonlink-cli/moonlink/internal/today"
)

// newTodayCmd is `today [--all] [--json]`: the Today summary across pinned
// projects. A project that fails to load is reported as a warning on
// stderr and exits 1 after printing the rest, like `project list`.
func newTodayCmd(a *app.App) *cobra.Command {
	var all, asJSON bool
	cmd := &cobra.Command{
		Use:   "today",
		Short: "Show your in-progress, up-next, and done-since-yesterday items across pinned projects",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load(a.System)
			if err != nil {
				return err
			}
			snap, failed := board.Refresh(cmd.Context(), a, cfg, board.Snapshot{})
			q := board.Query{All: allScope(cmd, cfg, all)}
			s := today.Build(cfg, snap.Boards, a.Clock.Now(), func(board.Board) board.Query { return q })
			if asJSON {
				err = writeTodayJSON(cmd.OutOrStdout(), s)
			} else {
				err = writeTodayTable(cmd.OutOrStdout(), s)
			}
			if err != nil {
				return err
			}
			for _, p := range cfg.Pinned {
				if e := failed[p.Ref()]; e != nil {
					fmt.Fprintln(cmd.ErrOrStderr(), "Warning:", e)
				}
			}
			if len(failed) > 0 {
				return exitCode(1)
			}
			return nil
		},
	}
	addAllFlag(cmd, &all)
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the summary as JSON")
	return cmd
}

func writeTodayTable(w io.Writer, s today.Summary) error {
	for i, g := range s.Groups {
		if i > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprintf(w, "%s (%d)\n", g.Title, len(g.Rows))
		tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
		for _, r := range g.Rows {
			fmt.Fprintf(tw, "  %s\t%s\t%s\t%s\n", display.Clean(r.Item.Key()), display.Clean(r.Item.Title), display.Clean(r.Board.Ref()), orDash(display.Clean(r.Marker)))
		}
		if err := tw.Flush(); err != nil {
			return err
		}
	}
	return nil
}

// todaySummary is the stable `today --json` schema: since, then the three
// groups in order (in_progress, up_next, done), each always present.
type todaySummary struct {
	Since  time.Time    `json:"since"`
	Groups []todayGroup `json:"groups"`
}

type todayGroup struct {
	ID    string      `json:"id"`
	Title string      `json:"title"`
	Count int         `json:"count"`
	Items []todayItem `json:"items"`
}

type todayItem struct {
	Key     string `json:"key"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Project string `json:"project"`
	State   string `json:"state"`
	Status  string `json:"status"`
	Marker  string `json:"marker"` // "merged", "done", or the Status name
	URL     string `json:"url"`
}

func writeTodayJSON(w io.Writer, s today.Summary) error {
	out := todaySummary{Since: s.Since, Groups: make([]todayGroup, 0, len(s.Groups))}
	for _, g := range s.Groups {
		items := make([]todayItem, 0, len(g.Rows))
		for _, r := range g.Rows {
			items = append(items, todayItem{
				Key: r.Item.Key(), Kind: string(r.Item.Kind), Title: r.Item.Title, Project: r.Board.Ref(),
				State: r.Item.StateLabel(), Status: r.Item.Status, Marker: r.Marker, URL: r.Item.URL,
			})
		}
		out.Groups = append(out.Groups, todayGroup{ID: string(g.ID), Title: g.Title, Count: len(items), Items: items})
	}
	return writeJSON(w, out)
}
