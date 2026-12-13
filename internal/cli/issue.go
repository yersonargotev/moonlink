package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/display"
	"github.com/yersonargotev/moonlink/internal/issue"
)

func newIssueCmd(a *app.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "issue",
		Short: "List and manage a project's issues",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newItemListCmd(a, app.KindIssue, "List the open issues assigned to you (or all with --all) in one project, or in every reachable one plus your My work without --project"))
	cmd.AddCommand(newViewCmd(a, app.KindIssue, "Print the conversation of an issue: its description, then its comments in the order they were written"), newAssignCmd(a, app.KindIssue, assign), newAssignCmd(a, app.KindIssue, unassign), newCommentCmd(a, app.KindIssue))
	cmd.AddCommand(newStatusCmd(a, app.KindIssue), newIssueCreateCmd(a), newIssueParentCmd(a))
	return cmd
}

// newIssueParentCmd is `issue parent <owner>/<repo>#<n>
// <owner>/<repo>#<parent> [--json]`: it makes an existing issue a sub-issue
// of a parent issue, in any repository, in a project or not.
func newIssueParentCmd(a *app.App) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "parent <owner>/<repo>#<number> <parent owner>/<repo>#<number>",
		Short: "Make an existing issue a sub-issue of a parent issue (never replaces a parent it already has)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(a.System)
			if err != nil {
				return err
			}
			res, err := issue.SetParent(cmd.Context(), a, cfg, args[0], args[1])
			if err != nil {
				return err
			}
			it := res.Item
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), listedByReference(res.Profile, it))
			}
			if !res.Changed {
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s is already a sub-issue of %s; nothing changed\n", display.Clean(it.Key()), display.Clean(it.Parent.Key()))
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s is now a sub-issue of %s\n", display.Clean(it.Key()), display.Clean(it.Parent.Key()))
			return err
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the issue with its parent as JSON (the list --json item schema, with no project or Status)")
	return cmd
}

// newStatusCmd is `<kind> status <owner>/<repo>#<n> <status> --project
// <owner>/<n>`, shared by issues and pull requests: it sets the project
// Status of an item of kind, matched by name case-insensitively.
func newStatusCmd(a *app.App, kind app.ItemKind) *cobra.Command {
	var ref string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "status <owner>/<repo>#<number> <status>",
		Short: "Set the project Status of " + kind.Noun() + " that is an item of the project (by name, case-insensitive)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(a.System)
			if err != nil {
				return err
			}
			b, err := board.Load(cmd.Context(), a, cfg, ref)
			if err != nil {
				return err
			}
			it, err := b.Item(args[0])
			if err != nil {
				return err
			}
			if err := checkKind(it.Key(), it.Kind, kind, "status"); err != nil {
				return err
			}
			opt, err := b.StatusOption(args[1])
			if err != nil {
				return err
			}
			if err := board.SetStatus(cmd.Context(), a, b, it, opt); err != nil {
				return fmt.Errorf("set status of %s to %s: %w", it.Key(), opt.Name, err)
			}
			if asJSON {
				changed := it
				changed.Status, changed.StatusOptionID = opt.Name, opt.ID
				return writeJSON(cmd.OutOrStdout(), toListed(b, changed))
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s: %s → %s\n", display.Clean(it.Key()), display.Clean(it.StatusLabel()), display.Clean(opt.Name))
			return err
		},
	}
	cmd.Flags().StringVar(&ref, "project", "", "project as <owner>/<number>")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the "+kind.Name()+" with its new Status as JSON (the list --json item schema)")
	_ = cmd.MarkFlagRequired("project")
	return cmd
}

// newIssueCreateCmd is `issue create [--project <owner>/<n>] --repo <r>
// --title <t> [--body] [--status] [--parent <owner>/<repo>#<n>] [--json]`.
// Without --project the issue is created in --repo only (board.CreateInRepo)
// and --status is refused. The parent is resolved before anything is
// created. A partial failure still prints the created issue, then fails
// with its URL.
func newIssueCreateCmd(a *app.App) *cobra.Command {
	var ref, parent string
	var n board.IssueDraft
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create an issue in a repository and assign it to you; with --project, in one of the project's repositories, added to the project",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			inProject := cmd.Flags().Changed("project")
			if !inProject && n.Status != "" {
				return fmt.Errorf("--status needs --project: only a project item has a Status")
			}
			cfg, err := config.Load(a.System)
			if err != nil {
				return err
			}
			var b board.Board
			if inProject {
				if b, err = board.Load(cmd.Context(), a, cfg, ref); err != nil {
					return err
				}
			}
			if cmd.Flags().Changed("parent") {
				p, err := issue.GetParent(cmd.Context(), a, cfg, parent)
				if err != nil {
					return err
				}
				n.Parent = &p
			}
			var it app.Item
			var listed func() listedItem
			if inProject {
				it, err = board.Create(cmd.Context(), a, b, n)
				listed = func() listedItem { return toListed(b, it) }
			} else {
				var prof config.Profile
				it, prof, err = board.CreateInRepo(cmd.Context(), a, cfg, n)
				listed = func() listedItem { return listedByReference(prof.Name, it) }
			}
			var partial *board.PartialError
			if err != nil && !errors.As(err, &partial) {
				return err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				if jerr := writeJSON(out, listed()); jerr != nil {
					return jerr
				}
			} else {
				fmt.Fprintln(out, "Created", it.Key(), it.URL)
				if it.Parent != nil {
					fmt.Fprintln(out, "Sub-issue of", it.Parent.Key())
				}
			}
			return err
		},
	}
	cmd.Flags().StringVar(&ref, "project", "", "project as <owner>/<number> to add the issue to; omit it to create the issue in --repo only")
	cmd.Flags().StringVar(&parent, "parent", "", "create it as a sub-issue of this issue, as <owner>/<repo>#<number> (any repository, in a project or not)")
	cmd.Flags().StringVar(&n.Repo, "repo", "", "repository as <owner>/<name>; with --project, one already in the project, or just its name")
	cmd.Flags().StringVar(&n.Title, "title", "", "issue title")
	cmd.Flags().StringVar(&n.Body, "body", "", "issue body (Markdown)")
	cmd.Flags().StringVar(&n.Status, "status", "", "initial project Status option name (needs --project)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the created issue as JSON (the list --json item schema)")
	for _, f := range []string{"repo", "title"} {
		_ = cmd.MarkFlagRequired(f)
	}
	return cmd
}

// newItemListCmd is `<kind> list [--project <owner>/<n>] [--state <state>]
// [--all] [--json]`, shared by the issue and pull request commands. It
// lists open items unless --state (see listStates) says otherwise. Without
// --project it lists across every project `project list` returns, then
// adds the My work of every profile (listRows): an owner that cannot be
// listed, a project that fails to load, and a My work search that fails
// are each a warning on stderr, and the command exits 1 after printing the
// rest.
func newItemListCmd(a *app.App, kind app.ItemKind, short string) *cobra.Command {
	var ref, state string
	var all, asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: short,
		Long: short + ".\n" +
			"Only open ones are listed unless --state says closed (for pull requests, closed or merged) or all.\n" +
			"Without --project, list across every project `moonlink project list` returns, each as its own profile's user,\n" +
			"then add My work: your items anywhere on GitHub, for every profile, that no listed project prints, with no project\n" +
			"(inProject false in --json). Closed My work items are the 100 most recent of each kind per profile.\n" +
			"A related pull request, which has no Status, is listed once, under the first project that selects it.\n" +
			"Owners that cannot be listed, projects that fail to load, and failed My work searches are reported on stderr\n" +
			"and the exit status is 1.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			selected, err := parseState(state)
			if err != nil {
				return err
			}
			cfg, err := config.Load(a.System)
			if err != nil {
				return err
			}
			// Only the pull request list prints related pull requests.
			related := app.WithoutRelated
			if kind == app.KindPullRequest {
				related = app.WithRelated
			}
			loader := board.NewLoader(a, related)
			var boards []board.Board
			var work []board.WorkItem
			var warnings []error
			q := board.Query{Kind: kind, All: allScope(cmd, cfg, all), State: selected}
			if cmd.Flags().Changed("project") {
				b, err := loader.Load(cmd.Context(), cfg, ref)
				if err != nil {
					return err
				}
				boards = []board.Board{b}
			} else {
				boards, warnings = loader.LoadReachable(cmd.Context(), cfg)
				var snap board.Snapshot
				for _, prof := range cfg.Profiles {
					w, err := loader.MyWork(cmd.Context(), prof, searchState[selected])
					if err != nil {
						warnings = append(warnings, err)
						continue
					}
					snap.MyWork = append(snap.MyWork, w)
				}
				work = snap.Work(func(board.Board) board.Query { return q })
			}
			rows := listRows(boards, work, q)
			if asJSON {
				err = writeItemsJSON(cmd.OutOrStdout(), rows)
			} else {
				err = writeItemsTable(cmd.OutOrStdout(), rows, q.Kind, !cmd.Flags().Changed("project"))
			}
			if err != nil {
				return err
			}
			return warn(cmd, warnings)
		},
	}
	cmd.Flags().StringVar(&ref, "project", "", "project as <owner>/<number>; omit it to list across every reachable project and My work")
	addAllFlag(cmd, &all)
	cmd.Flags().StringVar(&state, "state", listStates[0].name, "which items to list: "+stateNames()+"; closed covers merged pull requests")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print items as JSON")
	return cmd
}

// searchState is the My work search for each --state.
var searchState = map[board.State]app.StateFilter{
	board.StateOpen:   app.OpenItems,
	board.StateClosed: app.ClosedItems,
	board.StateAny:    app.AllItems,
}

// listStates are the --state values and what each selects, the default
// first.
var listStates = []struct {
	name  string
	state board.State
}{
	{"open", board.StateOpen},
	{"closed", board.StateClosed},
	{"all", board.StateAny},
}

// stateNames are the --state values, as help and errors list them.
func stateNames() string {
	names := make([]string, len(listStates))
	for i, s := range listStates {
		names[i] = s.name
	}
	return strings.Join(names, ", ")
}

// parseState reads a --state value.
func parseState(s string) (board.State, error) {
	for _, known := range listStates {
		if s == known.name {
			return known.state, nil
		}
	}
	return "", fmt.Errorf("--state %q: want one of: %s", s, stateNames())
}

// listedRow is an item and the board it is listed under.
type listedRow struct {
	board board.Board
	item  app.Item
}

// listRows is what q selects from each board, in board order, then the
// My work items (work) that no board row lists, in work order: an item of a
// board that q leaves out there (one read as another profile, say) is
// still listed from My work. A related pull request has no Status, so
// across boards it is listed once, under the first board that selects it;
// an item of two projects is listed for each.
func listRows(boards []board.Board, work []board.WorkItem, q board.Query) []listedRow {
	var rows []listedRow
	listed := map[string]bool{}        // board.ItemKey of every listed row
	listedRelated := map[string]bool{} // board.ItemKey of every listed related pull request
	for _, b := range boards {
		for _, it := range b.Select(q) {
			k := board.ItemKey(b.Profile.Host, it)
			if !it.InProject() {
				if listedRelated[k] {
					continue
				}
				listedRelated[k] = true
			}
			listed[k] = true
			rows = append(rows, listedRow{b, it})
		}
	}
	for _, w := range work {
		if !listed[board.ItemKey(w.Board.Profile.Host, w.Item)] {
			rows = append(rows, listedRow{w.Board, w.Item})
		}
	}
	return rows
}

// writeItemsTable prints rows of kind, with a leading PROJECT column
// when withProject ("-" for an item in no project).
func writeItemsTable(w io.Writer, rows []listedRow, kind app.ItemKind, withProject bool) error {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	if withProject {
		fmt.Fprint(tw, "PROJECT\t")
	}
	if kind == app.KindPullRequest {
		fmt.Fprintln(tw, "KEY\tTITLE\tSTATE\tREVIEW\tSTATUS")
	} else {
		fmt.Fprintln(tw, "KEY\tTITLE\tSTATUS")
	}
	for _, r := range rows {
		b, it := r.board, r.item
		if withProject {
			fmt.Fprintf(tw, "%s\t", orDash(display.Clean(b.Ref())))
		}
		if kind == app.KindPullRequest {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", display.Clean(it.Key()), display.Clean(it.Title), it.StateLabel(), orDash(b.ReviewLabel(it)), orDash(display.Clean(it.Status)))
		} else {
			fmt.Fprintf(tw, "%s\t%s\t%s\n", display.Clean(it.Key()), display.Clean(it.Title), display.Clean(it.Status))
		}
	}
	return tw.Flush()
}

// listedItem is the stable `<kind> list --json` schema, shared by issues
// and pull requests. Every key is always present; slices are never null.
type listedItem struct {
	Key            string   `json:"key"`
	Kind           string   `json:"kind"`
	Repo           string   `json:"repo"`
	Number         int      `json:"number"`
	Title          string   `json:"title"`
	State          string   `json:"state"`
	Status         string   `json:"status"`
	Project        string   `json:"project"`
	Profile        string   `json:"profile"`   // the profile the item was read as, named as `project list --json` names it
	InProject      bool     `json:"inProject"` // false for a related pull request, which has no Status
	Author         string   `json:"author"`
	Assignees      []string `json:"assignees"`
	Branches       []string `json:"branches"`
	PullRequests   []string `json:"pullRequests"`
	Draft          bool     `json:"draft"`          // pull requests only
	ReviewDecision string   `json:"reviewDecision"` // pull requests: APPROVED, CHANGES_REQUESTED, REVIEW_REQUIRED, or ""
	ReviewRequests []string `json:"reviewRequests"` // pull requests: logins of the users whose review is requested
	Labels         []string `json:"labels"`         // Label names, in GitHub's order
	Checks         string   `json:"checks"`         // open pull requests: passing, failing, pending, or "" (none)
	Conflict       bool     `json:"conflict"`       // open pull requests: GitHub reports a Conflict
	URL            string   `json:"url"`
	// Parent is the parent issue's item reference, possibly in another
	// repository or outside the project; null when there is none.
	Parent *string `json:"parent"`
	// SubIssues is the sub-issue progress as GitHub reports it, counting
	// sub-issues outside the project; null for pull requests and issues
	// without sub-issues.
	SubIssues *listedProgress `json:"subIssues"`
}

type listedProgress struct {
	Completed int `json:"completed"`
	Total     int `json:"total"`
}

// writeItemsJSON prints rows as one array.
func writeItemsJSON(w io.Writer, rows []listedRow) error {
	list := []listedItem{}
	for _, r := range rows {
		list = append(list, toListed(r.board, r.item))
	}
	return writeJSON(w, list)
}

// toListed is it as read in project b.
func toListed(b board.Board, it app.Item) listedItem {
	l := listedByReference(b.Profile.Name, it)
	l.Project = b.Ref()
	return l
}

// listedByReference is it as read by its item reference as profile,
// outside any project, so with no project and, since only a project item
// has one, no Status.
func listedByReference(profile string, it app.Item) listedItem {
	prs := make([]string, 0, len(it.PullRequests))
	for _, p := range it.PullRequests {
		prs = append(prs, p.Key())
	}
	l := listedItem{
		Key: it.Key(), Kind: string(it.Kind), Repo: it.Repo, Number: it.Number, Title: it.Title,
		State: string(it.State), Status: it.Status, Profile: profile, InProject: it.InProject(), Author: it.Author,
		Assignees: nonNil(it.Assignees), Branches: nonNil(it.Branches), PullRequests: prs,
		Draft: it.Draft, ReviewDecision: it.ReviewDecision, URL: it.URL,
		ReviewRequests: nonNil(it.ReviewRequests), Labels: nonNil(it.Labels.Names()),
		Checks: string(it.Checks), Conflict: it.Conflict,
	}
	if it.Parent != nil {
		key := it.Parent.Key()
		l.Parent = &key
	}
	if p := it.SubIssues; p.Total > 0 {
		l.SubIssues = &listedProgress{Completed: p.Completed, Total: p.Total}
	}
	return l
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// addAllFlag adds --all, which overrides the config's default_scope either
// way (--all or --all=false).
func addAllFlag(cmd *cobra.Command, all *bool) {
	cmd.Flags().BoolVar(all, "all", false, "include items not assigned to you (default from the config's default_scope; --all=false shows only yours)")
}

// allScope is --all when given, else the config's default scope.
func allScope(cmd *cobra.Command, cfg config.Config, all bool) bool {
	if cmd.Flags().Changed("all") {
		return all
	}
	return cfg.AllByDefault()
}
