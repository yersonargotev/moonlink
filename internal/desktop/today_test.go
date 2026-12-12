package desktop_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/desktop"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// todayConfig pins acme/12 and alice/4 for alice, mapping alice/4's custom
// "Cooking" Status to in progress (the TUI's Today tests use the same).
const todayConfig = `profiles:
  - name: work
    user: alice
    organizations: [acme]
pinned:
  - owner: acme
    number: 12
    title: Roadmap
  - owner: alice
    number: 4
    title: Reading list
status_mapping:
  alice/4:
    Cooking: in_progress
`

func jan(day, hour int) time.Time { return time.Date(2026, time.January, day, hour, 0, 0, 0, time.UTC) }

// todayBoards are acme/12 and alice/4 for alice, as in the TUI's Today
// tests (internal/tui/today_test.go), with a Backlog item left unmapped.
func todayBoards() []app.Board {
	mine := []string{"alice"}
	opts := []app.StatusOption{{ID: "o1", Name: "Todo"}, {ID: "o2", Name: "In Progress"}, {ID: "o3", Name: "Done"}}
	return []app.Board{{
		Project: app.Project{ID: "PVT_12", Owner: "acme", Number: 12, Title: "Roadmap"},
		Status:  app.StatusField{ID: "PVTSSF_1", Options: opts},
		Items: []app.Item{
			{ID: "PVTI_1", Kind: app.KindIssue, Repo: "acme/web", Number: 18, Title: "Fix login", State: app.StateOpen,
				Status: "In Progress", StatusOptionID: "o2", Assignees: mine, URL: "https://github.com/acme/web/issues/18"},
			{ID: "PVTI_2", Kind: app.KindIssue, Repo: "acme/api", Number: 5, Title: "Rate limit search", State: app.StateOpen,
				Status: "Todo", StatusOptionID: "o1", Assignees: mine, URL: "https://github.com/acme/api/issues/5",
				Parent: &app.IssueRef{Repo: "acme/api", Number: 1}},
			{ID: "PVTI_3", Kind: app.KindIssue, Repo: "acme/web", Number: 30, Title: "Dark mode", State: app.StateOpen,
				Status: "Todo", Assignees: []string{"bob"}},
			{ID: "PVTI_5", Kind: app.KindIssue, Repo: "acme/api", Number: 2, Title: "Login audit log", State: app.StateClosed,
				Status: "Done", Assignees: mine, ClosedAt: jan(4, 15), URL: "https://github.com/acme/api/issues/2"},
			{ID: "PVTI_6", Kind: app.KindIssue, Repo: "acme/api", Number: 1, Title: "Closed last week", State: app.StateClosed,
				Status: "Done", Assignees: mine, ClosedAt: jan(1, 10)},
			{ID: "PVTI_7", Kind: app.KindPullRequest, Repo: "acme/api", Number: 19, Title: "Cache search results", State: app.StateMerged,
				Status: "Done", Author: "alice", MergedAt: jan(5, 8), URL: "https://github.com/acme/api/pull/19"},
			{ID: "PVTI_8", Kind: app.KindIssue, Repo: "acme/web", Number: 40, Title: "Someday", State: app.StateOpen,
				Status: "Backlog", Assignees: mine},
		},
	}, {
		Project: app.Project{ID: "PVT_4", Owner: "alice", Number: 4, Title: "Reading list"},
		Status:  app.StatusField{ID: "PVTSSF_4", Options: []app.StatusOption{{ID: "c1", Name: "Cooking"}, {ID: "c2", Name: "Read"}}},
		Items: []app.Item{
			{ID: "PVTI_41", Kind: app.KindIssue, Repo: "alice/notes", Number: 7, Title: "Read DDIA", State: app.StateOpen,
				Status: "Cooking", StatusOptionID: "c1", Assignees: mine, URL: "https://github.com/alice/notes/issues/7"},
		},
	}}
}

// todayService is a refreshed service over todayBoards, and alice's My
// work search finding myWork, with its clock at now.
func todayService(t *testing.T, now time.Time, myWork ...app.Item) *desktop.Service {
	t.Helper()
	sys := fake.NewSystem(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", todayConfig)
	sys.Respond("gh --version", fake.Response{Stdout: []byte("gh version 2.103.3 (2026-10-20)\n")})
	sys.Respond("gh auth status --json hosts", fake.Response{Stdout: []byte(`{"hosts":{"github.com":[
		{"active":true,"host":"github.com","login":"alice","scopes":"project, read:org, repo","state":"success"}]}}`)})
	sys.Respond("gh auth token -u alice --hostname github.com", fake.Response{Stdout: []byte("tok-alice\n")})
	gh := fake.NewGitHub()
	for _, b := range todayBoards() {
		gh.SetBoard("github.com", "tok-alice", b)
	}
	gh.SetMyWork("github.com", "tok-alice", myWork...)
	s := desktop.New(fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh), fake.WithClock(fake.NewClock(now))))
	if _, err := s.Sidebar(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s
}

// shape is each group's title and its rows' references, in order.
func shape(l desktop.TodayList) [][]string {
	out := [][]string{}
	for _, g := range l.Groups {
		row := []string{g.Title}
		for _, r := range g.Rows {
			row = append(row, r.Ref)
		}
		out = append(out, row)
	}
	return out
}

// On Monday, the TUI's Today tab (TestTodayTabGroupsMyItemsAcrossPinnedProjects)
// shows: In progress acme/web#18, alice/notes#7; Up next acme/api#5; Done
// since Friday acme/api#2, acme/api#19; mine 5/6 counting bob's acme/web#30.
func TestTodayGroupsMyItemsAcrossPinnedProjectsAsTheTUIDoes(t *testing.T) {
	s := todayService(t, fake.Epoch) // Monday 2026-01-05 09:00

	got, err := s.Today(context.Background(), "acme/12", "", false)
	if err != nil {
		t.Fatal(err)
	}

	want := [][]string{
		{"In progress", "acme/web#18", "alice/notes#7"},
		{"Up next", "acme/api#5"},
		{"Done since Friday", "acme/api#2", "acme/api#19"},
	}
	if !reflect.DeepEqual(shape(got), want) {
		t.Fatalf("groups = %v, want %v", shape(got), want)
	}
	if got.Since != "Fri Jan 2" || got.Shown != 5 || got.Total != 6 || got.All {
		t.Errorf("since %q, shown %d/%d, all %v; want Fri Jan 2, 5/6, mine", got.Since, got.Shown, got.Total, got.All)
	}
	if got.Notice != "1 item hidden: Status not mapped (Backlog 1)" {
		t.Errorf("notice = %q", got.Notice)
	}
	ids := []string{}
	for _, g := range got.Groups {
		ids = append(ids, g.ID)
	}
	if want := []string{"in_progress", "up_next", "done"}; !reflect.DeepEqual(ids, want) {
		t.Errorf("group IDs = %v, want %v", ids, want)
	}
	rows := map[string]desktop.TodayRow{}
	for _, g := range got.Groups {
		for _, r := range g.Rows {
			rows[r.Ref] = r
		}
	}
	wantRows := []desktop.TodayRow{
		{Ref: "alice/notes#7", Kind: "issue", Repo: "alice/notes", Number: 7, Title: "Read DDIA", URL: "https://github.com/alice/notes/issues/7",
			State: "open", Project: "alice/4", Marker: "Cooking", Status: "Cooking", Assignees: []string{"alice"}},
		{Ref: "acme/api#5", Kind: "issue", Repo: "acme/api", Number: 5, Title: "Rate limit search", URL: "https://github.com/acme/api/issues/5",
			State: "open", Project: "acme/12", Marker: "Todo", Parent: "acme/api#1", Status: "Todo", Assignees: []string{"alice"}},
		{Ref: "acme/api#19", Kind: "pull_request", Repo: "acme/api", Number: 19, Title: "Cache search results", URL: "https://github.com/acme/api/pull/19",
			State: "merged", Project: "acme/12", Marker: "merged", Status: "Done", Assignees: []string{}},
	}
	for _, w := range wantRows {
		if !reflect.DeepEqual(rows[w.Ref], w) {
			t.Errorf("row = %+v\nwant  %+v", rows[w.Ref], w)
		}
	}
}

func TestTodayInTheWholeProjectsShowsEveryonesItems(t *testing.T) {
	got, err := todayService(t, fake.Epoch).Today(context.Background(), "acme/12", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if got.Shown != 6 || got.Total != 6 || !got.All {
		t.Errorf("shown %d/%d all %v, want 6/6 all", got.Shown, got.Total, got.All)
	}
}

// Done starts at the previous working day: Friday from Saturday to Monday,
// yesterday from Tuesday to Friday. acme/api#2 closed on Sunday the 4th and
// acme/api#19 merged on Monday the 5th; nothing is done after that.
func TestTodaysDoneStartsAtThePreviousWorkingDay(t *testing.T) {
	for _, c := range []struct {
		name  string
		now   time.Time
		since string
		done  []string
	}{
		{"Monday", jan(5, 9), "Fri Jan 2", []string{"Done since Friday", "acme/api#2", "acme/api#19"}},
		{"Saturday", jan(10, 9), "Fri Jan 9", []string{"Done since yesterday"}},
		{"Sunday", jan(11, 18), "Fri Jan 9", []string{"Done since Friday"}},
		{"Tuesday", jan(6, 9), "Mon Jan 5", []string{"Done since yesterday", "acme/api#19"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := todayService(t, c.now).Today(context.Background(), "acme/12", "", false)
			if err != nil {
				t.Fatal(err)
			}
			if got.Since != c.since {
				t.Errorf("since = %q, want %q", got.Since, c.since)
			}
			if done := shape(got)[2]; !reflect.DeepEqual(done, c.done) {
				t.Errorf("done = %v, want %v", done, c.done)
			}
		})
	}
}

// As in the TUI, narrowing to a project repository applies to the current
// project only; the other projects show whole.
func TestTodayNarrowsOnlyTheCurrentProject(t *testing.T) {
	s := todayService(t, fake.Epoch)

	got, err := s.Today(context.Background(), "acme/12", "acme/web", false)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"In progress", "acme/web#18", "alice/notes#7"}, {"Up next"}, {"Done since Friday"}}
	if !reflect.DeepEqual(shape(got), want) || got.Repo != "acme/web" {
		t.Errorf("groups = %v repo %q, want %v narrowed to acme/web", shape(got), got.Repo, want)
	}

	got, err = s.Today(context.Background(), "acme/12", "acme/gone", false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Repo != "" || got.Shown != 5 {
		t.Errorf("narrowed to a repository the project lacks: repo %q shown %d, want the narrowing dropped", got.Repo, got.Shown)
	}
}

// My work reaches Today through the shared data layer: an item in no pinned
// project is a row without a project, placed by its derived state, and an
// item of a pinned project that search finds too stays the project's row.
func TestTodayShowsMyWorkItemsWithoutAProject(t *testing.T) {
	s := todayService(t, fake.Epoch,
		app.Item{Kind: app.KindPullRequest, Repo: "oss/tool", Number: 8, Title: "Upstream fix", State: app.StateOpen,
			Author: "alice", URL: "https://github.com/oss/tool/pull/8"},
		app.Item{Kind: app.KindIssue, Repo: "acme/web", Number: 18, Title: "Fix login", State: app.StateOpen, Assignees: []string{"alice"}})

	got, err := s.Today(context.Background(), "acme/12", "", false)
	if err != nil {
		t.Fatal(err)
	}

	want := [][]string{
		{"In progress", "acme/web#18", "alice/notes#7", "oss/tool#8"},
		{"Up next", "acme/api#5"},
		{"Done since Friday", "acme/api#2", "acme/api#19"},
	}
	if !reflect.DeepEqual(shape(got), want) {
		t.Fatalf("groups = %v, want %v", shape(got), want)
	}
	wantRow := desktop.TodayRow{Ref: "oss/tool#8", Kind: "pull_request", Repo: "oss/tool", Number: 8, Title: "Upstream fix",
		URL: "https://github.com/oss/tool/pull/8", State: "open", Assignees: []string{}}
	if r := got.Groups[0].Rows[2]; !reflect.DeepEqual(r, wantRow) {
		t.Errorf("row = %+v\nwant  %+v", r, wantRow)
	}
	if got.Shown != 6 || got.Total != 7 {
		t.Errorf("shown %d/%d, want 6/7", got.Shown, got.Total)
	}
}
