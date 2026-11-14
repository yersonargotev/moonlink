package cli_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/fake"
)

// todayConfig pins acme/12 (work profile, alice-acme) and alice-labs/1
// (personal profile, alice). extra is appended, e.g. a status_mapping.
func todayConfig(extra string) string {
	return twoProfilesConfig + `pinned:
  - owner: acme
    number: 12
    title: Roadmap
  - owner: alice-labs
    number: 1
    title: Side
` + extra
}

func at(day, hour int) time.Time { return time.Date(2026, time.January, day, hour, 0, 0, 0, time.UTC) }

// todayBoard is acme/12 for alice-acme, covering every Today rule. With the
// fake clock at Monday 2026-01-05 09:00, "since yesterday" is Sunday 00:00.
func todayBoard() app.Board {
	mine := []string{"alice-acme"}
	return app.Board{
		Project: app.Project{ID: "PVT_12", Owner: "acme", Number: 12, Title: "Roadmap"},
		Status: app.StatusField{ID: "PVTSSF_1", Options: []app.StatusOption{
			{ID: "o1", Name: "Todo"}, {ID: "o2", Name: "In Progress"}, {ID: "o3", Name: "Done"}}},
		Items: []app.Item{
			{ID: "PVTI_1", Kind: app.KindIssue, Repo: "acme/web", Number: 18, Title: "Fix login", State: app.StateOpen,
				Status: "In Progress", Assignees: mine, URL: "https://github.com/acme/web/issues/18"},
			{ID: "PVTI_2", Kind: app.KindIssue, Repo: "acme/api", Number: 5, Title: "Rate limit", State: app.StateOpen,
				Status: "todo", Assignees: mine, URL: "https://github.com/acme/api/issues/5"},
			{ID: "PVTI_3", Kind: app.KindPullRequest, Repo: "acme/web", Number: 21, Title: "Fix redirect", State: app.StateOpen,
				Status: "In review", Author: "alice-acme", URL: "https://github.com/acme/web/pull/21"},
			{ID: "PVTI_4", Kind: app.KindIssue, Repo: "acme/web", Number: 6, Title: "Not mine", State: app.StateOpen,
				Status: "Ready", Assignees: []string{"bob"}},
			{ID: "PVTI_5", Kind: app.KindIssue, Repo: "acme/api", Number: 2, Title: "Audit log", State: app.StateClosed,
				Status: "Done", Assignees: mine, ClosedAt: at(4, 15), URL: "https://github.com/acme/api/issues/2"},
			{ID: "PVTI_6", Kind: app.KindIssue, Repo: "acme/api", Number: 1, Title: "Closed Saturday", State: app.StateClosed,
				Status: "Done", Assignees: mine, ClosedAt: at(3, 23)},
			{ID: "PVTI_7", Kind: app.KindPullRequest, Repo: "acme/api", Number: 19, Title: "Cache search", State: app.StateMerged,
				Status: "Done", Author: "bob", Assignees: mine, ClosedAt: at(5, 8), MergedAt: at(5, 8), URL: "https://github.com/acme/api/pull/19"},
			{ID: "PVTI_8", Kind: app.KindPullRequest, Repo: "acme/api", Number: 7, Title: "Abandoned", State: app.StateClosed,
				Author: "alice-acme", ClosedAt: at(5, 7)},
			{ID: "PVTI_9", Kind: app.KindIssue, Repo: "acme/web", Number: 9, Title: "Someday", State: app.StateOpen,
				Status: "Backlog", Assignees: mine},
		},
	}
}

// sideBoard is alice-labs/1 for alice, with custom Status names that no
// default maps.
func sideBoard() app.Board {
	mine := []string{"alice"}
	return app.Board{
		Project: app.Project{ID: "PVT_1", Owner: "alice-labs", Number: 1, Title: "Side"},
		Status: app.StatusField{ID: "PVTSSF_9", Options: []app.StatusOption{
			{ID: "c1", Name: "Queued"}, {ID: "c2", Name: "Cooking"}, {ID: "c3", Name: "Shipped"}}},
		Items: []app.Item{
			{ID: "PVTI_21", Kind: app.KindIssue, Repo: "alice-labs/bot", Number: 3, Title: "Slash commands", State: app.StateOpen,
				Status: "Cooking", Assignees: mine, URL: "https://github.com/alice-labs/bot/issues/3"},
			{ID: "PVTI_22", Kind: app.KindIssue, Repo: "alice-labs/bot", Number: 4, Title: "Docs", State: app.StateOpen,
				Status: "Queued", Assignees: mine, URL: "https://github.com/alice-labs/bot/issues/4"},
		},
	}
}

type todayJSON struct {
	Since  time.Time `json:"since"`
	Groups []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Count int    `json:"count"`
		Items []struct {
			Key     string `json:"key"`
			Kind    string `json:"kind"`
			Title   string `json:"title"`
			Project string `json:"project"`
			Status  string `json:"status"`
			Marker  string `json:"marker"`
			URL     string `json:"url"`
		} `json:"items"`
	} `json:"groups"`
}

func todayApp(t *testing.T, extraConfig string, opts ...fake.Option) *app.App {
	t.Helper()
	sys, gh := healthyMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", todayConfig(extraConfig))
	gh.SetBoard("github.com", "tok-acme", todayBoard())
	gh.SetBoard("github.com", "tok-alice", sideBoard())
	return fake.NewApp(t, append([]fake.Option{fake.WithSystem(sys), fake.WithGitHub(gh)}, opts...)...)
}

func runToday(t *testing.T, a *app.App, args ...string) todayJSON {
	t.Helper()
	code, out, errOut := runApp(t, a, append([]string{"today", "--json"}, args...)...)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	var got todayJSON
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, out)
	}
	return got
}

// groupKeys renders each group as "<id> <count>: <key> <marker>, ...".
func groupKeys(s todayJSON) []string {
	var out []string
	for _, g := range s.Groups {
		var rows []string
		for _, it := range g.Items {
			rows = append(rows, it.Key+" "+it.Marker)
		}
		out = append(out, g.ID+" "+itoa(g.Count)+": "+strings.Join(rows, ", "))
	}
	return out
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestTodayGroupsMyItemsAcrossPinnedProjectsByDefaultStatusNames(t *testing.T) {
	got := runToday(t, todayApp(t, ""))

	if want := at(4, 0); !got.Since.Equal(want) {
		t.Errorf("since = %v, want %v", got.Since, want)
	}
	want := []string{
		"in_progress 2: acme/web#18 In Progress, acme/web#21 In review",
		"up_next 1: acme/api#5 todo",
		"done 2: acme/api#2 done, acme/api#19 merged",
	}
	if g := groupKeys(got); !reflect.DeepEqual(g, want) {
		t.Fatalf("groups =\n%q\nwant\n%q", g, want)
	}
	if g := got.Groups[2]; g.Title != "Done since yesterday" || g.Items[1].Project != "acme/12" || g.Items[1].Kind != "pull_request" ||
		g.Items[1].Status != "Done" || g.Items[1].URL != "https://github.com/acme/api/pull/19" || g.Items[1].Title != "Cache search" {
		t.Errorf("done group = %+v", g)
	}
}

func TestTodayStatusMappingOverridesArePerProject(t *testing.T) {
	got := runToday(t, todayApp(t, `status_mapping:
  alice-labs/1:
    cooking: in_progress
    Queued: up_next
  acme/12:
    Backlog: up_next
    In review: up_next
`))

	want := []string{
		"in_progress 2: acme/web#18 In Progress, alice-labs/bot#3 Cooking",
		"up_next 4: acme/api#5 todo, acme/web#21 In review, acme/web#9 Backlog, alice-labs/bot#4 Queued",
		"done 2: acme/api#2 done, acme/api#19 merged",
	}
	if g := groupKeys(got); !reflect.DeepEqual(g, want) {
		t.Fatalf("groups =\n%q\nwant\n%q", g, want)
	}
}

func TestTodayDoneSinceYesterdayFollowsTheClock(t *testing.T) {
	clock := fake.NewClock(at(6, 9)) // Tuesday: since Monday 00:00
	got := runToday(t, todayApp(t, "", fake.WithClock(clock)))

	if g, want := groupKeys(got)[2], "done 1: acme/api#19 merged"; g != want {
		t.Fatalf("done = %q, want %q", g, want)
	}
}

// An open item whose Status maps to done counts as done since yesterday
// only when it was updated since then.
func TestTodayOpenItemsWithADoneStatusNeedARecentUpdate(t *testing.T) {
	a := todayApp(t, "")
	b := todayBoard()
	mine := []string{"alice-acme"}
	b.Items = append(b.Items,
		app.Item{ID: "PVTI_10", Kind: app.KindIssue, Repo: "acme/web", Number: 40, Title: "Moved to Done Sunday",
			State: app.StateOpen, Status: "Done", Assignees: mine, UpdatedAt: at(4, 10)},
		app.Item{ID: "PVTI_11", Kind: app.KindIssue, Repo: "acme/web", Number: 41, Title: "Done for a week",
			State: app.StateOpen, Status: "Done", Assignees: mine, UpdatedAt: at(3, 23)},
	)
	a.GitHub.(*fake.GitHub).SetBoard("github.com", "tok-acme", b)

	got := runToday(t, a)

	if g, want := groupKeys(got)[2], "done 3: acme/api#2 done, acme/api#19 merged, acme/web#40 Done"; g != want {
		t.Fatalf("done = %q, want %q", g, want)
	}
}

func TestTodayAllIncludesOtherPeoplesItems(t *testing.T) {
	got := runToday(t, todayApp(t, ""), "--all")

	if g, want := groupKeys(got)[1], "up_next 2: acme/api#5 todo, acme/web#6 Ready"; g != want {
		t.Fatalf("up next = %q, want %q", g, want)
	}
}

func TestTodayTablePrintsGroupsWithCounts(t *testing.T) {
	code, out, errOut := runApp(t, todayApp(t, ""), "today")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	want := "In progress (2)\n" +
		"  acme/web#18  Fix login     acme/12  In Progress\n" +
		"  acme/web#21  Fix redirect  acme/12  In review\n" +
		"\n" +
		"Up next (1)\n" +
		"  acme/api#5  Rate limit  acme/12  todo\n" +
		"\n" +
		"Done since yesterday (2)\n" +
		"  acme/api#2   Audit log     acme/12  done\n" +
		"  acme/api#19  Cache search  acme/12  merged\n"
	if out != want {
		t.Fatalf("stdout =\n%s\nwant\n%s", out, want)
	}
}

func TestTodayWarnsAboutAProjectThatFailsAndShowsTheRest(t *testing.T) {
	sys, gh := healthyMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", todayConfig(""))
	gh.SetBoard("github.com", "tok-acme", todayBoard())
	code, out, errOut := runApp(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)), "today", "--json")

	if code != 1 || !strings.Contains(errOut, "Warning:") || !strings.Contains(errOut, "alice-labs/1") {
		t.Fatalf("exit %d, stderr %q; want 1 with a warning about alice-labs/1", code, errOut)
	}
	var got todayJSON
	if err := json.Unmarshal([]byte(out), &got); err != nil || got.Groups[0].Count != 2 {
		t.Fatalf("stdout = %s (%v), want acme/12's items", out, err)
	}
}

func TestInvalidStatusMappingGroupIsAConfigError(t *testing.T) {
	code, _, errOut := runApp(t, todayApp(t, "status_mapping:\n  acme/12:\n    Doing: later\n"), "today")

	if code == 0 || !strings.Contains(errOut, `"later"`) || !strings.Contains(errOut, "in_progress, up_next, done") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
}

func TestTodayWarnsOncePerProfileAboutAMissingScope(t *testing.T) {
	sys, gh := healthyMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", todayConfig("  - owner: alice\n    number: 4\n    title: Reading list\n"))
	gh.SetBoard("github.com", "tok-acme", todayBoard())
	gh.FailBoard("github.com", "tok-alice", "alice-labs", 1, missingProjectScope())
	gh.FailBoard("github.com", "tok-alice", "alice", 4, missingProjectScope())

	code, out, errOut := runApp(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)), "today", "--json")

	if code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	if want := "Warning: profile personal: token lacks the read:project scope; run \"moonlink doctor\" for the fix\n"; errOut != want {
		t.Errorf("stderr =\n%s\nwant\n%s", errOut, want)
	}
	var got todayJSON
	if err := json.Unmarshal([]byte(out), &got); err != nil || got.Groups[0].Count != 2 {
		t.Fatalf("stdout = %s (%v), want acme/12's items", out, err)
	}
}
