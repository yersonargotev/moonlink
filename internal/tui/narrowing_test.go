package tui_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// In the sidebar, y on a project repository copies the repository's URL
// at once, as y on a project copies the project's.
func TestYOnAProjectRepositoryCopiesItsURL(t *testing.T) {
	tm := startTree(t)
	press(tm, "jjy") // acme/web, not selected
	want := "https://github.com/acme/web"
	waitText(t, tm, "Copied "+want)
	if view := finalView(t, tm); !strings.Contains(view, "y copy repo link") {
		t.Errorf("footer should offer the repository's link:\n%s", view)
	}
}

// While narrowed to acme/web, the new issue form proposes acme/web, so
// creating an issue there takes no extra steps.
func TestNewIssueWhileNarrowedProposesTheNarrowedRepository(t *testing.T) {
	tm := startTree(t)
	press(tm, "jj\rn") // Roadmap › acme/web
	waitFor(t, tm, "‹ acme/web ›")
	press(tm, "\tCache tokens")
	ctrlS(tm)
	waitFor(t, tm, "Created acme/web#100")
	view := finalView(t, tm)
	if !strings.Contains(view, "Roadmap › acme/web") {
		t.Errorf("the narrowing should survive creating the issue:\n%s", view)
	}
}

// startTreeOn is startTree on gh and clock, for tests that change the
// board between refreshes.
func startTreeOn(t *testing.T, gh *fake.GitHub, clock *fake.Clock) *teatest.TestModel {
	t.Helper()
	tm := newModel(t, fake.NewApp(t, fake.WithSystem(pinnedSystem(t, pinnedConfig)),
		fake.WithGitHub(gh), fake.WithClock(clock)))
	waitText(t, tm, "Updated 09:00")
	return tm
}

// roadmapWithout is roadmapBoard without repo's items, plus an issue in
// acme/docs so the project still spans two project repositories.
func roadmapWithout(repo string) app.Board {
	b := roadmapBoard()
	b.Items = slices.DeleteFunc(b.Items, func(it app.Item) bool { return it.Repo == repo })
	b.Items = append(b.Items, app.Item{ID: "PVTI_90", Kind: app.KindIssue, Repo: "acme/docs", Number: 1,
		Title: "Write the guide", State: app.StateOpen, Assignees: []string{"alice"},
		URL: "https://github.com/acme/docs/issues/1"})
	return b
}

// Both a manual (r) and a background refresh keep the narrowing.
func TestTheNarrowingIsKeptAcrossRefreshes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		refresh func(*teatest.TestModel, *fake.Clock)
	}{
		{"Manual", func(tm *teatest.TestModel, _ *fake.Clock) { press(tm, "r") }},
		{"Background", func(_ *teatest.TestModel, c *fake.Clock) { c.Advance(5 * time.Minute) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clock, gh := fake.NewClock(fake.Epoch), treeGitHub()
			tm := startTreeOn(t, gh, clock)
			press(tm, "jj\rm") // Roadmap › acme/web, every issue
			waitFor(t, tm, "› acme/web")
			b := roadmapBoard()
			b.Items[0].Title = "Fix login on Safari" // acme/web#18
			gh.SetBoard("github.com", "tok-alice", b)
			clock.WaitTimers(t, 2) // the refresh timer and the startup spinner's last tick
			tc.refresh(tm, clock)
			waitText(t, tm, "on Safari")
			view := finalView(t, tm)
			if !strings.Contains(view, "Roadmap › acme/web") || strings.Contains(view, "Rate limit search") {
				t.Errorf("the refresh should keep the narrowing to acme/web:\n%s", view)
			}
		})
	}
}

// A refresh after which the narrowed repository has no items drops the
// narrowing: the lists show the whole project again and the cursor moves
// from the vanished repository to its project.
func TestTheNarrowingIsDroppedWhenItsRepositoryHasNoItems(t *testing.T) {
	gh := treeGitHub()
	tm := startTreeOn(t, gh, fake.NewClock(fake.Epoch))
	press(tm, "jj\rm") // Roadmap › acme/web, every issue
	waitFor(t, tm, "› acme/web")
	gh.SetBoard("github.com", "tok-alice", roadmapWithout("acme/web"))
	press(tm, "r")
	waitText(t, tm, "Write the guide")
	view := finalView(t, tm)
	if strings.Contains(view, "Roadmap ›") || !strings.Contains(view, "Rate limit search") {
		t.Errorf("the lists should show the whole project again:\n%s", view)
	}
	if !strings.Contains(view, "› ▾ Roadmap #12") || strings.Contains(view, " web ") {
		t.Errorf("cursor should be on the current project, without acme/web:\n%s", view)
	}
}

// A refresh after which the narrowed repository is the project's only
// project repository drops the narrowing, which no longer has a node in
// the sidebar: the whole project is current again.
func TestTheNarrowingIsDroppedWhenItsRepositoryIsTheOnlyOne(t *testing.T) {
	gh := treeGitHub()
	tm := startTreeOn(t, gh, fake.NewClock(fake.Epoch))
	press(tm, "jj\rm") // Roadmap › acme/web, every issue
	waitFor(t, tm, "› acme/web")
	b := roadmapBoard()
	b.Items = slices.DeleteFunc(b.Items, func(it app.Item) bool { return it.Repo == "acme/api" })
	b.Items[0].Title = "Fix login on Safari" // acme/web#18
	gh.SetBoard("github.com", "tok-alice", b)
	press(tm, "r")
	waitText(t, tm, "on Safari")
	view := finalView(t, tm)
	if strings.Contains(view, "Roadmap ›") {
		t.Errorf("the narrowing should be dropped:\n%s", view)
	}
	if !strings.Contains(view, "›   Roadmap #12") || strings.Contains(view, " web ") {
		t.Errorf("cursor should be on the current project, without children:\n%s", view)
	}
}

// Repositories compare case-insensitively, as on GitHub: a refresh that
// spells the narrowed repository differently keeps the narrowing, the
// cursor, and the narrowing mark on its sidebar node.
func TestTheNarrowingFollowsARepositorySpelledInAnotherCase(t *testing.T) {
	gh := treeGitHub()
	tm := startTreeOn(t, gh, fake.NewClock(fake.Epoch))
	press(tm, "jj\rm") // Roadmap › acme/web, every issue
	waitFor(t, tm, "› acme/web")
	b := roadmapBoard()
	for i := range b.Items {
		if b.Items[i].Repo == "acme/web" {
			b.Items[i].Repo = "acme/Web"
		}
	}
	b.Items[0].Title = "Fix login on Safari" // acme/Web#18
	gh.SetBoard("github.com", "tok-alice", b)
	press(tm, "r")
	waitText(t, tm, "on Safari")
	view := finalView(t, tm)
	if !strings.Contains(view, "Roadmap › acme/web") || strings.Contains(view, "Rate limit search") {
		t.Errorf("the refresh should keep the narrowing:\n%s", view)
	}
	if !strings.Contains(view, "› └── Web ") {
		t.Errorf("the cursor and the narrowing mark should stay on the repository:\n%s", view)
	}
}

// Narrowing a project to a repository narrows only that project's Today
// rows: another pinned project's rows stay.
func TestTodayNarrowingLeavesOtherProjectsRowsAlone(t *testing.T) {
	gh := treeGitHub()
	gh.SetBoard("github.com", "tok-alice", app.Board{
		Project: app.Project{ID: "PVT_4", Owner: "alice", Number: 4, Title: "Reading list"},
		Items: []app.Item{{ID: "PVTI_41", Kind: app.KindIssue, Repo: "alice/notes", Number: 1, Title: "Read SICP",
			State: app.StateOpen, Status: "In Progress", Assignees: []string{"alice"}}},
	})
	tm := startTreeOn(t, gh, fake.NewClock(fake.Epoch))
	press(tm, "jj\r3m") // Roadmap › acme/web, Today, every item
	view := finalView(t, tm)
	if !strings.Contains(view, "Read SICP") {
		t.Errorf("Today should keep the other project's rows:\n%s", view)
	}
	if !strings.Contains(view, "Fix login") || strings.Contains(view, "Rate limit search") {
		t.Errorf("Today should narrow Roadmap's rows to acme/web:\n%s", view)
	}
}
