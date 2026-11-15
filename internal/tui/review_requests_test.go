package tui_test

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/yersonargotev/moonlink/internal/fake"
)

// startReviews starts the TUI on fake.ReviewRequestsBoard, on the PRs tab
// with the list focused.
func startReviews(t *testing.T, sys *fake.System) *teatest.TestModel {
	t.Helper()
	gh := boardsGitHub()
	gh.SetBoard("github.com", "tok-alice", fake.ReviewRequestsBoard("alice"))
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Updated 09:00")
	press(tm, "\r2")
	return tm
}

// The PRs tab counts a pull request with a review request for the user as
// theirs, draft or not and related or not, and its review label reads
// "requested" in the list and the detail. A request for someone else
// neither makes the pull request theirs nor changes its label, and neither
// does a request nobody answered on a merged pull request (acme/api#54).
func TestThePRsTabMarksPullRequestsWithAReviewRequestForMe(t *testing.T) {
	t.Run("Mine", func(t *testing.T) {
		tm := startReviews(t, pinnedSystem(t, pinnedConfig))
		press(tm, "jjj") // acme/web#50, after the three pull requests alice wrote or is assigned
		view := finalView(t, tm)
		requireLines(t, view, "[mine 6/10]",
			"› #50  Rotate session keys   acme/web  open    requested",
			"#51  Passkey prototype     acme/web  draft   requested",
			"#53  Trim cookie size      acme/web  open    requested",
			"acme/web#50 · open · requested · In Progress · 0 comments")
		for _, title := range []string{"Paginate search", "Drop legacy tokens"} {
			if strings.Contains(view, title) {
				t.Errorf("%q has no open review request for the user, but shows in the mine scope:\n%s", title, view)
			}
		}
	})
	t.Run("All", func(t *testing.T) {
		tm := startReviews(t, pinnedSystem(t, pinnedConfig))
		press(tm, "m")
		requireLines(t, finalView(t, tm), "[all 10/10]",
			"#52  Paginate search       acme/api  open    review ",
			"#54  Drop legacy tokens    acme/api  merged  approved ")
	})
}

// The review column is as wide as "requested", its widest label: the label
// is never cut, shorter labels are padded to it, and narrower terminals
// take the room from the Repo column (hidden) and the Status column
// (shrunk) instead.
func TestThePRsTabFitsTheRequestedReviewLabelAtEachWidth(t *testing.T) {
	for _, tc := range []struct {
		name  string
		width int
		rows  []string
	}{
		{"Wide", 100, []string{
			"#19  Cache search results  acme/api  merged  approved   Done",
			"#50  Rotate session keys   acme/web  open    requested  In Progre…",
			"#52  Paginate search       acme/api  open    review     In Progre…"}},
		{"RepoHidden", 64, []string{
			"#19  Cache search results   merged  approved   Done",
			"#50  Rotate session keys    open    requested  In Progress",
			"#52  Paginate search        open    review     In Progress"}},
		{"StatusShrunk", 60, []string{
			"#19  Cache search results  merged  approved   Done",
			"#50  Rotate session keys   open    requested  In Prog…",
			"#52  Paginate search       open    review     In Prog…"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm := startReviews(t, pinnedSystem(t, pinnedConfig))
			tm.Send(tea.WindowSizeMsg{Width: tc.width, Height: 24})
			press(tm, "m")
			requireLines(t, finalView(t, tm), tc.rows...)
		})
	}
}

// Today lists the open pull requests with a review request for the user in
// the group of their project Status, marked "requested".
func TestTodayMarksPullRequestsWithAReviewRequestForMe(t *testing.T) {
	tm := startReviews(t, pinnedSystem(t, pinnedConfig))
	press(tm, "3")
	waitText(t, tm, "Today · since")
	requireLines(t, finalView(t, tm), "In progress (3)", "acme/web#50  Rotate session keys                       requested",
		"Up next (1)", "acme/web#51  Passkey prototype                         requested")
}

// A cache written before review requests were kept still loads, with none:
// bob's pull request shows, and is not alice's.
func TestACacheWithoutReviewRequestsStillLoads(t *testing.T) {
	sys := pinnedSystem(t, pinnedConfig)
	sys.Seed(t, sys.CacheDir()+"/moonlink/snapshot.json", `{"version":1,"boards":[{
  "project":{"id":"PVT_12","owner":"acme","number":12,"title":"Roadmap","url":"","closed":false},
  "status":{"id":"","options":null},
  "items":[{"id":"PVTI_50","contentId":"PR_50","kind":"pull_request","repo":"acme/web","number":50,"title":"Rotate session keys",
    "url":"","state":"open","draft":false,"reviewDecision":"","status":"","statusOptionId":"","author":"bob","assignees":null,
    "comments":0,"branches":null,"pullRequests":null,"closedAt":"0001-01-01T00:00:00Z","mergedAt":"0001-01-01T00:00:00Z",
    "updatedAt":"0001-01-01T00:00:00Z","subIssues":{"completed":0,"total":0}}],
  "profile":{"name":"work","host":"github.com","user":"alice","organizations":["acme"]}}]}`)
	gh := fake.NewGitHub()
	t.Cleanup(gh.HoldBoards())
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Roadmap")
	press(tm, "\r2")
	waitText(t, tm, "[mine 0/1]")
	press(tm, "m")
	view := finalView(t, tm)
	requireLines(t, view, "[all 1/1]", "#50  Rotate session keys")
	if strings.Contains(view, "requested") {
		t.Errorf("a cache without review requests shows one:\n%s", view)
	}
}

// The cached snapshot carries review requests, so the next launch shows
// the same pull requests before GitHub answers.
func TestTheCachedSnapshotKeepsReviewRequests(t *testing.T) {
	sys := pinnedSystem(t, pinnedConfig)
	first := startReviews(t, sys) // its startup refresh writes the cache
	first.Type("q")
	first.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))

	gh := fake.NewGitHub()
	t.Cleanup(gh.HoldBoards())
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	waitText(t, tm, "Fix login")
	press(tm, "2")
	requireLines(t, finalView(t, tm), "[mine 6/10]", "#50  Rotate session keys", "requested")
}
