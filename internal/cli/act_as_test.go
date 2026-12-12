package cli_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// reviewMe is oss/tool#4, a pull request in a repository outside every
// profile of twoProfilesConfig, whose review was requested from alice
// (the personal profile's user).
var reviewMe = app.Item{ContentID: "PR_44", Kind: app.KindPullRequest, Repo: "oss/tool", Number: 4, Title: "Speed up the lexer",
	URL: "https://github.com/oss/tool/pull/4", State: app.StateOpen, Author: "bob", ReviewRequests: []string{"alice"}}

// thirdParty is oss/tool#5, an issue in the same repository that is in
// nobody's My work.
var thirdParty = app.Item{ContentID: "I_45", Kind: app.KindIssue, Repo: "oss/tool", Number: 5, Title: "Crash on start",
	URL: "https://github.com/oss/tool/issues/5", State: app.StateOpen, Author: "bob"}

// outsideApp is the two-profile machine where personal's My work search
// finds reviewMe and the work profile can read thirdParty.
func outsideApp(t *testing.T) (*app.App, *fake.System, *fake.GitHub) {
	t.Helper()
	sys, gh := healthyMachine(t)
	gh.SetMyWork("github.com", "tok-alice", reviewMe)
	gh.SetIssue("github.com", "tok-acme", thirdParty)
	return fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)), sys, gh
}

func runOK(t *testing.T, a *app.App, args ...string) string {
	t.Helper()
	code, out, errOut := runApp(t, a, args...)
	if code != 0 {
		t.Fatalf("%s: exit code %d, stderr %q", strings.Join(args, " "), code, errOut)
	}
	return out
}

// With no profile owning the repository, assign and comment run as the
// profile whose My work search finds the item, with its token.
func TestAssignAndCommentOutsideEveryProfileActAsTheProfileWhoseMyWorkHasIt(t *testing.T) {
	a, _, gh := outsideApp(t)

	if out := runOK(t, a, "pr", "assign", "oss/tool#4"); out != "Assigned alice to oss/tool#4\n" {
		t.Errorf("assign stdout = %q", out)
	}
	runOK(t, a, "pr", "comment", "oss/tool#4", "--body", "Looks good")

	want := []string{"tok-alice AddAssignee PR_44 alice", `tok-alice AddComment PR_44 "Looks good"`}
	if got := gh.Mutations(); !slices.Equal(got, want) {
		t.Errorf("mutations = %q, want %q", got, want)
	}
}

// The cached My work answers first, without a search.
func TestAssignOutsideEveryProfileUsesTheCachedMyWork(t *testing.T) {
	a, sys, gh := outsideApp(t)
	cfg, err := config.Load(sys)
	if err != nil {
		t.Fatal(err)
	}
	work := cfg.Profiles[1]
	if err := board.SaveCache(sys, board.Snapshot{MyWork: []board.MyWork{{Board: board.Board{Profile: work, Board: app.Board{Items: []app.Item{thirdParty}}}}}}); err != nil {
		t.Fatal(err)
	}

	if out := runOK(t, a, "issue", "assign", "oss/tool#5"); out != "Assigned alice-acme to oss/tool#5\n" {
		t.Errorf("stdout = %q", out)
	}
	if got, want := gh.Mutations(), []string{"tok-acme AddAssignee I_45 alice-acme"}; !slices.Equal(got, want) {
		t.Errorf("mutations = %q, want %q", got, want)
	}
	if calls := gh.MyWorkCalls(); len(calls) != 0 {
		t.Errorf("searched My work %d times, want none", len(calls))
	}
}

// When no profile has the item in My work, assign and comment fail and ask
// for --profile, which then picks the profile to act as.
func TestAssignAndCommentOutsideEveryProfileAskForProfile(t *testing.T) {
	a, _, gh := outsideApp(t)

	for _, args := range [][]string{
		{"issue", "assign", "oss/tool#5"},
		{"issue", "comment", "oss/tool#5", "--body", "Same here"},
	} {
		code, _, errOut := runApp(t, a, args...)
		if code == 0 || !strings.Contains(errOut, `no profile includes "oss" and none has oss/tool#5 in My work; pass --profile <name>`) {
			t.Errorf("%s: exit %d, stderr %q", strings.Join(args, " "), code, errOut)
		}
	}
	if got := gh.Mutations(); len(got) != 0 {
		t.Fatalf("mutations = %q, want none", got)
	}

	runOK(t, a, "issue", "comment", "oss/tool#5", "--body", "Same here", "--profile", "work")
	if got, want := gh.Mutations(), []string{`tok-acme AddComment I_45 "Same here"`}; !slices.Equal(got, want) {
		t.Errorf("mutations = %q, want %q", got, want)
	}
}

func TestProfileFlagErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"UnknownProfile", []string{"issue", "assign", "oss/tool#5", "--profile", "nope"}, `no profile named "nope"`},
		{"UnknownProfileOnAnOwnedRepository", []string{"issue", "assign", "acme/web#30", "--profile", "nope"}, `no profile named "nope"`},
		{"OwnerHasAProfile", []string{"issue", "comment", "acme/web#30", "--body", "hi", "--profile", "personal"},
			`the owner "acme" is in profile work, which acts on its repositories; drop --profile`},
		// The owning profile acts whatever --profile names, so naming it
		// is refused too, as moonlink gh refuses it.
		{"OwnerHasThatProfile", []string{"issue", "assign", "acme/web#30", "--profile", "work"},
			`the owner "acme" is in profile work, which acts on its repositories; drop --profile`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _, gh := outsideApp(t)
			code, _, errOut := runApp(t, a, tc.args...)
			if code == 0 || !strings.Contains(errOut, tc.want) {
				t.Errorf("exit %d, stderr %q, want it to contain %q", code, errOut, tc.want)
			}
			if got := gh.Mutations(); len(got) != 0 {
				t.Errorf("mutations = %q, want none", got)
			}
		})
	}
}
