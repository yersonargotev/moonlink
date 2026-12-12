package cli_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// myWorkApp is the two-profile machine with no pinned project, alice-acme's
// (work) and alice's (personal) My work scripted as search returns it.
func myWorkApp(t *testing.T, config string, personal, work []app.Item) *app.App {
	t.Helper()
	sys, gh := healthyMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", config)
	gh.SetMyWork("github.com", "tok-alice", personal...)
	gh.SetMyWork("github.com", "tok-acme", work...)
	return fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
}

// workSearch is what alice-acme's My work search returns, one item per
// derived-state rule. The fake clock is Monday 2026-01-05 09:00, so the cut
// is Friday 2026-01-02 00:00.
func workSearch() []app.Item {
	me := []string{"alice-acme"}
	return []app.Item{
		{Kind: app.KindPullRequest, Repo: "acme/web", Number: 30, Title: "Draft redirect", State: app.StateOpen, Draft: true, Author: "alice-acme"},
		{Kind: app.KindIssue, Repo: "acme/api", Number: 31, Title: "Has an open fix", State: app.StateOpen, Assignees: me,
			PullRequests: []app.PullRef{{Repo: "acme/api", Number: 40, State: app.StateOpen}}},
		{Kind: app.KindIssue, Repo: "acme/api", Number: 32, Title: "Fix was merged", State: app.StateOpen, Assignees: me,
			PullRequests: []app.PullRef{{Repo: "acme/api", Number: 41, State: app.StateMerged}}},
		{Kind: app.KindPullRequest, Repo: "lib/core", Number: 7, Title: "Review me", State: app.StateOpen, Author: "bob",
			ReviewRequests: me},
		{Kind: app.KindIssue, Repo: "acme/api", Number: 33, Title: "Closed Sunday", State: app.StateClosed, Assignees: me, ClosedAt: at(4, 15)},
		{Kind: app.KindPullRequest, Repo: "acme/web", Number: 34, Title: "Merged today", State: app.StateMerged, Author: "alice-acme",
			ClosedAt: at(5, 8), MergedAt: at(5, 8)},
		{Kind: app.KindPullRequest, Repo: "acme/web", Number: 35, Title: "Abandoned", State: app.StateClosed, Author: "alice-acme", ClosedAt: at(5, 7)},
		{Kind: app.KindIssue, Repo: "acme/api", Number: 36, Title: "Closed last week", State: app.StateClosed, Assignees: me, ClosedAt: at(1, 10)},
		{Kind: app.KindPullRequest, Repo: "lib/core", Number: 8, Title: "Reviewed and merged", State: app.StateMerged, Author: "bob",
			ReviewRequests: me, MergedAt: at(5, 8)},
	}
}

// With no project pinned, today lists the My work of every profile, each
// item placed by the state derived from the item itself.
func TestTodayWithoutPinnedProjectsGroupsMyWorkByDerivedState(t *testing.T) {
	personal := []app.Item{{Kind: app.KindIssue, Repo: "oss/tool", Number: 3, Title: "Third-party bug", State: app.StateOpen,
		Assignees: []string{"alice"}}}

	got := runToday(t, myWorkApp(t, twoProfilesConfig, personal, workSearch()))

	want := []string{
		"in_progress 2: acme/web#30 , acme/api#31 ",
		"up_next 3: oss/tool#3 , acme/api#32 , lib/core#7 requested",
		"done 2: acme/api#33 done, acme/web#34 merged",
	}
	if g := groupKeys(got); !reflect.DeepEqual(g, want) {
		t.Fatalf("groups =\n%q\nwant\n%q", g, want)
	}
}

// An item both in a pinned project and in My work is shown once, as the
// project's item, placed by its project Status. An item of a project that is
// not pinned is placed by its derived state.
func TestTodayPlacesAPinnedProjectsItemByStatusAndOthersByDerivedState(t *testing.T) {
	me := []string{"alice-acme"}
	work := []app.Item{
		// acme/web#18 is In Progress on the pinned acme/12; search finds it too.
		{Kind: app.KindIssue, Repo: "acme/web", Number: 18, Title: "Fix login", State: app.StateOpen, Assignees: me},
		// acme/api#5 is Todo on acme/12, though an open pull request closes it.
		{Kind: app.KindIssue, Repo: "acme/api", Number: 5, Title: "Rate limit", State: app.StateOpen, Assignees: me,
			PullRequests: []app.PullRef{{Repo: "acme/api", Number: 50, State: app.StateOpen}}},
		// acme/web#9 is Backlog on acme/12: unmapped, so not in Today at all.
		{Kind: app.KindIssue, Repo: "Acme/Web", Number: 9, Title: "Someday", State: app.StateOpen, Assignees: me},
		// acme-oss/kit#4 is on a project that is not pinned.
		{Kind: app.KindIssue, Repo: "acme-oss/kit", Number: 4, Title: "Unpinned project", State: app.StateOpen, Assignees: me},
	}
	a := todayApp(t, "")
	a.GitHub.(*fake.GitHub).SetMyWork("github.com", "tok-acme", work...)

	got := runToday(t, a)

	want := []string{
		"in_progress 2: acme/web#18 In Progress, acme/web#21 In review",
		"up_next 2: acme/api#5 todo, acme-oss/kit#4 ",
		"done 3: acme/api#2 done, acme/api#1 done, acme/api#19 merged",
	}
	if g := groupKeys(got); !reflect.DeepEqual(g, want) {
		t.Fatalf("groups =\n%q\nwant\n%q", g, want)
	}
	if p := got.Groups[0].Items[0].Project; p != "acme/12" {
		t.Errorf("acme/web#18 project = %q, want acme/12", p)
	}
}

// An item of a pinned project that My work finds, but that the project's
// scope leaves out because the project is read as another profile, is
// still shown once: as the project's item, placed by its project Status.
func TestTodayPlacesAMyWorkItemItsPinnedProjectLeftOutByItsStatus(t *testing.T) {
	sys, gh := healthyMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", todayConfig(""))
	b := todayBoard()
	b.Items[3].Assignees = []string{"alice"} // acme/web#6, Ready on acme/12 (read as alice-acme), is alice's
	gh.SetBoard("github.com", "tok-acme", b)
	gh.SetBoard("github.com", "tok-alice", sideBoard())
	gh.SetMyWork("github.com", "tok-alice", app.Item{Kind: app.KindIssue, Repo: "acme/web", Number: 6, Title: "Not mine",
		State: app.StateOpen, Assignees: []string{"alice"}})
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	got := runToday(t, a)

	want := "up_next 2: acme/api#5 todo, acme/web#6 Ready"
	if g := groupKeys(got); g[1] != want {
		t.Fatalf("up next = %q, want %q", g[1], want)
	}
	if it := got.Groups[1].Items[1]; it.Project != "acme/12" {
		t.Errorf("acme/web#6 project = %q, want acme/12", it.Project)
	}
}

// Two profiles on one pull request: alice-acme authored it and alice's
// review is requested. It is shown once, In progress for the author; and a
// pull request whose review is requested from the second profile only
// carries the requested marker.
func TestTodayKeepsAnItemFoundByTwoProfilesOnceWithTheirRolesUnioned(t *testing.T) {
	shared := app.Item{Kind: app.KindPullRequest, Repo: "lib/core", Number: 12, Title: "Shared", State: app.StateOpen,
		Author: "alice-acme", ReviewRequests: []string{"alice"}}
	review := app.Item{Kind: app.KindPullRequest, Repo: "lib/core", Number: 13, Title: "Review for personal", State: app.StateOpen,
		Author: "bob", Assignees: []string{"alice-acme"}, ReviewRequests: []string{"alice"}}
	merged := app.Item{Kind: app.KindPullRequest, Repo: "lib/core", Number: 14, Title: "Merged", State: app.StateMerged,
		Author: "alice", ReviewRequests: []string{"alice-acme"}, MergedAt: at(5, 8)}
	reviewOnly := app.Item{Kind: app.KindPullRequest, Repo: "lib/core", Number: 15, Title: "Review only", State: app.StateOpen,
		Author: "bob", ReviewRequests: []string{"alice"}}

	got := runToday(t, myWorkApp(t, twoProfilesConfig, []app.Item{shared, review, merged, reviewOnly}, []app.Item{shared, review, merged}))

	want := []string{
		"in_progress 2: lib/core#12 , lib/core#13 ",
		"up_next 1: lib/core#15 requested",
		"done 1: lib/core#14 merged",
	}
	if g := groupKeys(got); !reflect.DeepEqual(g, want) {
		t.Fatalf("groups =\n%q\nwant\n%q", g, want)
	}
}

// My work is the mine scope: a pull request whose review was requested only
// from one of the user's teams, and an issue the user only opened, are left
// out even though search finds them.
func TestTodayMyWorkLeavesOutTeamReviewRequestsAndIssuesTheUserOnlyOpened(t *testing.T) {
	work := []app.Item{
		{Kind: app.KindPullRequest, Repo: "acme/web", Number: 60, Title: "Team review", State: app.StateOpen, Author: "bob"},
		{Kind: app.KindIssue, Repo: "acme/web", Number: 61, Title: "I only opened it", State: app.StateOpen, Author: "alice-acme"},
		{Kind: app.KindIssue, Repo: "acme/web", Number: 62, Title: "Closed, opened by me", State: app.StateClosed, Author: "alice-acme",
			ClosedAt: at(5, 8)},
	}

	got := runToday(t, myWorkApp(t, twoProfilesConfig, nil, work))

	if n := got.Groups[0].Count + got.Groups[1].Count + got.Groups[2].Count; n != 0 {
		t.Fatalf("groups = %q, want none", groupKeys(got))
	}
}

// today --json names the profile every item was read as; a My work item has
// no project and is not in a project.
func TestTodayJSONNamesEachItemsProfile(t *testing.T) {
	a := todayApp(t, "")
	a.GitHub.(*fake.GitHub).SetMyWork("github.com", "tok-alice", app.Item{Kind: app.KindIssue, Repo: "oss/tool", Number: 3,
		Title: "Third-party bug", State: app.StateOpen, Assignees: []string{"alice"}, URL: "https://github.com/oss/tool/issues/3"})

	code, out, errOut := runApp(t, a, "today", "--json")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	for _, want := range []string{
		`"key": "acme/web#18",
          "kind": "issue",
          "title": "Fix login",
          "project": "acme/12",
          "profile": "work",`,
		`"key": "oss/tool#3",
          "kind": "issue",
          "title": "Third-party bug",
          "project": "",
          "profile": "personal",`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks\n%s\n%s", want, out)
		}
	}
}

// With only My work items, no row has a project or a marker, so the table
// leaves both columns out instead of printing "-" filler.
func TestTodayTableWithOnlyMyWorkHasNoProjectOrMarkerColumn(t *testing.T) {
	personal := []app.Item{{Kind: app.KindIssue, Repo: "oss/tool", Number: 3, Title: "Third-party bug", State: app.StateOpen,
		Assignees: []string{"alice"}}}
	work := workSearch()[:3] // acme/web#30 (draft, in progress), acme/api#31 (in progress), acme/api#32 (up next)
	work = append(work[:1], work[2])
	code, out, errOut := runApp(t, myWorkApp(t, twoProfilesConfig, personal, work), "today")

	want := "In progress (1)\n" +
		"  acme/web#30  Draft redirect   work\n" +
		"\n" +
		"Up next (2)\n" +
		"  oss/tool#3   Third-party bug  personal\n" +
		"  acme/api#32  Fix was merged   work\n" +
		"\n" +
		"Done since Friday (0)\n"
	if code != 0 || out != want {
		t.Fatalf("exit %d, stderr %q, stdout =\n%s\nwant\n%s", code, errOut, out, want)
	}
}

// A profile whose My work search fails is a warning; the rest still shows.
func TestTodayWarnsAboutAMyWorkSearchThatFails(t *testing.T) {
	personal := []app.Item{{Kind: app.KindIssue, Repo: "oss/tool", Number: 3, Title: "Third-party bug", State: app.StateOpen,
		Assignees: []string{"alice"}}}
	a := myWorkApp(t, twoProfilesConfig, personal, nil)
	a.GitHub.(*fake.GitHub).FailMyWork("github.com", "tok-acme", errors.New("secondary rate limit"))

	code, out, errOut := runApp(t, a, "today")

	if want := "Warning: search my work (profile work): secondary rate limit\n"; code != 1 || errOut != want {
		t.Errorf("exit %d, stderr %q; want 1 and %q", code, errOut, want)
	}
	if !strings.Contains(out, "oss/tool#3") {
		t.Errorf("stdout =\n%s\nwant oss/tool#3", out)
	}
}
