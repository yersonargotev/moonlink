package cli

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/display"
	"github.com/yersonargotev/moonlink/internal/today"
)

// newTodayCmd is `today [--all] [--json]`: the Today summary across pinned
// projects and the My work of every profile. A project or a My work search
// that fails is reported as a warning on stderr and exits 1 after printing
// the rest, like `project list`.
func newTodayCmd(a *app.App) *cobra.Command {
	var all, asJSON bool
	cmd := &cobra.Command{
		Use:   "today",
		Short: "Show your in-progress, up-next, and recently done items across pinned projects and My work",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load(a.System)
			if err != nil {
				return err
			}
			snap, failed := board.Refresh(cmd.Context(), a, cfg, board.Snapshot{}, board.ForToday)
			q := board.Query{All: allScope(cmd, cfg, all)}
			s := today.Build(cfg, snap, a.Clock.Now(), func(board.Board) board.Query { return q })
			if asJSON {
				err = writeTodayJSON(cmd.OutOrStdout(), s)
			} else {
				err = writeTodayTable(cmd.OutOrStdout(), s, len(cfg.Profiles) > 1)
			}
			if err != nil {
				return err
			}
			var warnings []error
			for _, p := range cfg.Pinned {
				if e := failed[p.Ref()]; e != nil {
					warnings = append(warnings, e)
				}
			}
			for _, p := range cfg.Profiles {
				if e := failed[board.MyWorkKey(p)]; e != nil {
					warnings = append(warnings, e)
				}
			}
			return warn(cmd, warnings)
		},
	}
	addAllFlag(cmd, &all)
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the summary as JSON")
	return cmd
}

// writeTodayTable prints every group under its heading as one table: the
// same columns in every group (key, title, profile, project, marker),
// aligned across groups. The profile column is shown only with several
// profiles, and the project and marker columns only when some row of the
// whole summary has one; within a shown column, "-" marks an empty cell.
func writeTodayTable(w io.Writer, s today.Summary, profiles bool) error {
	var project, marker bool
	for _, r := range s.Rows() {
		project = project || r.Board.Ref() != ""
		marker = marker || r.Marker != ""
	}
	// One tabwriter aligns the rows of every group; the headings, which
	// would end tabwriter's column blocks, are put back between them after.
	var buf bytes.Buffer
	tw := tabwriter.NewWriter(&buf, 0, 4, 2, ' ', 0)
	for _, g := range s.Groups {
		for _, r := range g.Rows {
			cells := []string{"  " + display.Clean(r.Item.Key()), display.Clean(r.Item.Title)}
			if profiles {
				cells = append(cells, display.Clean(r.Board.Profile.Name))
			}
			if project {
				cells = append(cells, orDash(display.Clean(r.Board.Ref())))
			}
			if marker {
				cells = append(cells, orDash(display.Clean(r.Marker)))
			}
			fmt.Fprintln(tw, strings.Join(cells, "\t"))
		}
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	lines := strings.SplitAfter(buf.String(), "\n")
	var out strings.Builder
	for i, g := range s.Groups {
		if i > 0 {
			out.WriteString("\n")
		}
		fmt.Fprintf(&out, "%s (%d)\n", g.Title, len(g.Rows))
		for _, l := range lines[:len(g.Rows)] {
			out.WriteString(l)
		}
		lines = lines[len(g.Rows):]
	}
	if n := s.Notice(); n != "" {
		fmt.Fprintf(&out, "\n%s\n", n)
	}
	_, err := io.WriteString(w, out.String())
	return err
}

// todaySummary is the stable `today --json` schema: since, the three
// groups in order (in_progress, up_next, done), each always present, and
// the open items left out for an unmapped Status (always an array).
type todaySummary struct {
	Since    time.Time       `json:"since"`
	Groups   []todayGroup    `json:"groups"`
	Unmapped []todayUnmapped `json:"unmapped"`
}

type todayUnmapped struct {
	Project string `json:"project"`
	Status  string `json:"status"` // "" for items with no Status
	Count   int    `json:"count"`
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
	Project string `json:"project"` // the pinned project's "<owner>/<number>", or "" for an item in no pinned project
	Profile string `json:"profile"` // the profile the item was read as
	State   string `json:"state"`
	Status  string `json:"status"`
	Marker  string `json:"marker"` // "merged", "done", "requested", or the Status name
	// Checks and Conflict are an open pull request's: passing, failing,
	// pending, or "" (none), and whether GitHub reports a Conflict.
	Checks   string `json:"checks"`
	Conflict bool   `json:"conflict"`
	URL      string `json:"url"`
}

func writeTodayJSON(w io.Writer, s today.Summary) error {
	out := todaySummary{Since: s.Since, Groups: make([]todayGroup, 0, len(s.Groups)), Unmapped: make([]todayUnmapped, 0, len(s.Unmapped))}
	for _, u := range s.Unmapped {
		out.Unmapped = append(out.Unmapped, todayUnmapped{Project: u.Board.Ref(), Status: u.Status, Count: u.Count})
	}
	for _, g := range s.Groups {
		items := make([]todayItem, 0, len(g.Rows))
		for _, r := range g.Rows {
			items = append(items, todayItem{
				Key: r.Item.Key(), Kind: string(r.Item.Kind), Title: r.Item.Title, Project: r.Board.Ref(), Profile: r.Board.Profile.Name,
				State: r.Item.StateLabel(), Status: r.Item.Status, Marker: r.Marker, URL: r.Item.URL,
				Checks: string(r.Item.Checks), Conflict: r.Item.Conflict,
			})
		}
		out.Groups = append(out.Groups, todayGroup{ID: string(g.ID), Title: g.Title, Count: len(items), Items: items})
	}
	return writeJSON(w, out)
}
