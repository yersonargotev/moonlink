package cli_test

import (
	"reflect"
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
