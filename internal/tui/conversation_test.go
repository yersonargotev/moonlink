package tui_test

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// startConversation is startBoardsGH with acme/web#18's conversation
// (fake.IssueConversation) scripted, and the list focused on acme/web#18,
// the first row.
func startConversation(t *testing.T) (*teatest.TestModel, *fake.System, *fake.GitHub) {
	t.Helper()
	tm, sys, gh := startBoardsGH(t)
	gh.SetConversation("github.com", "tok-alice", "acme/web", 18, fake.IssueConversation())
	press(tm, "\r")
	return tm, sys, gh
}

// openConversation focuses the highlighted item's detail, opens its
// conversation, and waits until text shows in it.
func openConversation(t *testing.T, tm *teatest.TestModel, text string) {
	t.Helper()
	press(tm, "\r\r")
	waitText(t, tm, text)
}

// oneComment is a conversation of it with a description and one comment
// by alice.
func oneComment(it app.Item, comment string) app.Conversation {
	return app.Conversation{Kind: it.Kind, Title: it.Title, URL: it.URL,
		Description: app.Message{Author: it.Author, CreatedAt: fake.Epoch.AddDate(0, 0, -2), Body: "About " + it.Title},
		Entries:     []app.Entry{{Message: app.Message{Author: "alice", CreatedAt: fake.Epoch.Add(-time.Hour), Body: comment}}}}
}

// enter on the focused detail opens the conversation over the whole width:
// the description, then the comments in order, each under its header,
// with the cursor on the description.
func TestEnterOnTheDetailOpensTheConversation(t *testing.T) {
	tm, _, _ := startConversation(t)
	openConversation(t, tm, "3 comments")

	quitAndGolden(t, tm)
}

// esc leaves the conversation for the detail pane, focused, with the item
// it was opened from still highlighted.
func TestEscReturnsToTheDetailWithTheSameItem(t *testing.T) {
	tm, _, gh := startConversation(t)
	gh.SetConversation("github.com", "tok-alice", "acme/api", 2, oneComment(roadmapBoard().Items[4], "Done."))
	press(tm, "j") // acme/api#2
	openConversation(t, tm, "Done.")
	press(tm, "\x1b")

	quitAndGolden(t, tm)
}

// j/k move the cursor between entries and scroll the one under it into
// view; the cursor stops at the last entry.
func TestJKMoveTheCursorBetweenEntries(t *testing.T) {
	for _, tc := range []struct{ name, keys string }{
		{"Down", "j"},
		{"DownToTheLastScrolls", "jjjj"},
		{"BackUp", "jjjjkkk"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm, _, _ := startConversation(t)
			openConversation(t, tm, "3 comments")
			press(tm, tc.keys)
			quitAndGolden(t, tm)
		})
	}
}

// pgdn and pgup scroll the conversation by a page, leaving the cursor.
func TestPageKeysScrollTheConversation(t *testing.T) {
	tm, _, _ := startConversation(t)
	openConversation(t, tm, "3 comments")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyPgDown})

	quitAndGolden(t, tm)
}

// The comments are rendered again at the new width when the terminal
// is resized.
func TestTheConversationRewrapsToTheWidth(t *testing.T) {
	tm, _, _ := startConversation(t)
	openConversation(t, tm, "3 comments")
	tm.Send(tea.WindowSizeMsg{Width: 70, Height: 24})

	quitAndGolden(t, tm)
}

// r loads the conversation again, showing comments written since.
func TestRReloadsTheConversation(t *testing.T) {
	tm, _, gh := startConversation(t)
	openConversation(t, tm, "3 comments")
	c := fake.IssueConversation()
	c.Entries = append(c.Entries, app.Entry{Message: app.Message{Author: "dave", CreatedAt: fake.Epoch, Body: "Merged the fix."}})
	gh.SetConversation("github.com", "tok-alice", "acme/web", 18, c)
	release := gh.HoldMutation("Conversation")
	press(tm, "r")
	waitText(t, tm, "Loading the conversation") // so the outcome below is drawn whole
	release()
	waitText(t, tm, "4 comments")

	press(tm, "jjjj")
	quitAndGolden(t, tm) // dave's comment, last
}

// While the conversation loads, the spinner shows in the status line and
// the pane.
func TestTheConversationShowsTheSpinnerWhileItLoads(t *testing.T) {
	tm, _, gh := startConversation(t)
	release := gh.HoldMutation("Conversation acme/web#18")
	defer release()
	press(tm, "\r\r")
	waitText(t, tm, "Loading the conversation of acme/web#18")

	tm.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	view := finalView(t, tm)
	if !strings.Contains(view, "Loading the conversation of acme/web#18") || !strings.Contains(view, "┃ ⣾ Loading") {
		t.Errorf("want the spinner in the status line and the pane:\n%s", view)
	}
	// Until it loads, the footer offers only the keys that act.
	footer := view[strings.LastIndex(view, "\n")+1:]
	for _, idle := range []string{"j/k", "pgup/pgdn", "reload"} {
		if strings.Contains(footer, idle) {
			t.Errorf("footer %q offers %s while loading", footer, idle)
		}
	}
	if !strings.Contains(footer, "c comment") || !strings.Contains(footer, "esc back") {
		t.Errorf("footer %q, want c comment and esc back", footer)
	}
}

// A failed load is an error in the status line; the view stays open.
func TestALoadFailureIsShownInTheStatusLine(t *testing.T) {
	tm, _, gh := startConversation(t)
	gh.FailMutation("Conversation", errors.New("HTTP 502"))
	press(tm, "\r\r")
	waitText(t, tm, "Could not load: read the conversation")

	quitAndGolden(t, tm)
}

// o and y open and copy the item's link from the conversation.
func TestOAndYOpenAndCopyTheItemsLink(t *testing.T) {
	tm, sys, _ := startConversation(t)
	openConversation(t, tm, "3 comments")
	press(tm, "o")
	waitText(t, tm, "Opened")
	press(tm, "y")
	waitText(t, tm, "Copi") // the renderer redraws only what changed after "Opened"

	quitAndGolden(t, tm)
	want := []string{"https://github.com/acme/web/issues/18"}
	if got := sys.Opened(); !slices.Equal(got, want) {
		t.Errorf("opened %v, want %v", got, want)
	}
	if got := sys.Copied(); !slices.Equal(got, want) {
		t.Errorf("copied %v, want %v", got, want)
	}
}

// ? lists the conversation's keys.
func TestHelpListsTheConversationKeys(t *testing.T) {
	tm, _, _ := startConversation(t)
	openConversation(t, tm, "3 comments")
	press(tm, "?")

	quitAndGolden(t, tm)
}

// The conversation opens the same way from the PRs and Today tabs and from
// a related pull request.
func TestTheConversationOpensFromEveryList(t *testing.T) {
	related := fake.RelatedPullsBoard("alice")
	for _, tc := range []struct {
		name, keys string
		item       app.Item
	}{
		{"PRs", "2", related.Items[2]},                // acme/web#21, the first of alice's pull requests
		{"Today", "3", related.Items[0]},              // acme/web#18, the first row of In Progress
		{"Related", "2/cookie\r", related.Related[0]}, // acme/web#40, not in the project
	} {
		t.Run(tc.name, func(t *testing.T) {
			sys := pinnedSystem(t, pinnedConfig)
			gh := boardsGitHub()
			gh.SetBoard("github.com", "tok-alice", related)
			gh.SetConversation("github.com", "tok-alice", tc.item.Repo, tc.item.Number, oneComment(tc.item, "Looks good"))
			tm := newModel(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
			waitText(t, tm, "Updated 09:00")
			press(tm, "\r"+tc.keys)
			openConversation(t, tm, "Looks good")

			tm.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
			view := finalView(t, tm)
			if !strings.Contains(view, "Conversation · "+tc.item.Key()+" "+tc.item.Title) || !strings.Contains(view, "About "+tc.item.Title) {
				t.Errorf("want %s's conversation:\n%s", tc.item.Key(), view)
			}
		})
	}
}

// startPRConversation is startBoardsGH with acme/web#21's conversation
// (fake.PullRequestConversation) scripted, on the PRs tab with acme/web#21,
// the first row, highlighted.
func startPRConversation(t *testing.T) *teatest.TestModel {
	t.Helper()
	tm, _, gh := startBoardsGH(t)
	gh.SetConversation("github.com", "tok-alice", "acme/web", 21, fake.PullRequestConversation())
	press(tm, "\r2")
	return tm
}

// A pull request's reviews are entries among its comments, in the order
// they were written, each header naming the verdict; a review without a
// body is its header alone.
func TestAPullRequestsConversationShowsItsReviews(t *testing.T) {
	tm := startPRConversation(t)
	openConversation(t, tm, "3 reviews")

	quitAndGolden(t, tm)
}

// Under the review that opened it, an open review thread shows its anchor,
// the end of its diff hunk, and its comments, alice's late reply among
// them; the resolved thread below it is one folded line. The cursor stops
// on threads: j from bob's review lands on the open one.
func TestReviewThreadsShowUnderTheReviewThatOpenedThem(t *testing.T) {
	tm := startPRConversation(t)
	openConversation(t, tm, "3 reviews")
	press(tm, "jj")

	quitAndGolden(t, tm)
}

// Resolved and outdated threads start folded; l/→ unfolds the thread
// under the cursor and h/← folds it again, and the footer offers
// whichever applies.
func TestLAndHUnfoldAndFoldTheReviewThreadUnderTheCursor(t *testing.T) {
	for _, tc := range []struct{ name, keys string }{
		{"ResolvedFolded", "jjj"},
		{"ResolvedUnfolded", "jjjl"},
		{"ResolvedFoldedAgain", "jjjlh"},
		{"OpenFolded", "jjh"},
		{"OutdatedUnfoldedWithTheArrow", "jjjjjjjj\x00"}, // past the hidden reply in the open thread
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm := startPRConversation(t)
			openConversation(t, tm, "3 reviews")
			for _, r := range tc.keys {
				if r == '\x00' {
					tm.Send(tea.KeyPressMsg{Code: tea.KeyRight})
					continue
				}
				press(tm, string(r))
			}
			quitAndGolden(t, tm)
		})
	}
}

// Each verdict has its own color: approved, changes requested, and the
// neutral commented are told apart at a glance.
func TestReviewVerdictsHaveDistinctColors(t *testing.T) {
	tm := startPRConversation(t)
	openConversation(t, tm, "3 reviews")
	tm.Send(tea.WindowSizeMsg{Width: 100, Height: 30}) // so that every verdict shows
	press(tm, "jjh")                                   // with the open thread folded
	tm.Type("q")
	view := tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second)).View().Content

	styleOf := map[string]string{}
	label := regexp.MustCompile(`(\x1b\[[0-9;:]*m)(approved|changes requested|commented)\b`)
	for _, m := range label.FindAllStringSubmatch(view, -1) {
		styleOf[m[2]] = m[1]
	}
	verdicts := []string{"approved", "changes requested", "commented"}
	for i, a := range verdicts {
		if styleOf[a] == "" {
			t.Fatalf("%s is not styled; styled verdicts %q", a, styleOf)
		}
		for _, b := range verdicts[i+1:] {
			if styleOf[a] == styleOf[b] {
				t.Errorf("%s and %s share the style %q", a, b, styleOf[a])
			}
		}
	}
}

// c in the conversation opens the comment composer over it.
func TestCInTheConversationOpensTheComposer(t *testing.T) {
	tm, _, _ := startConversation(t)
	openConversation(t, tm, "3 comments")
	press(tm, "cOn it\rq soon")

	ctrlCAndGolden(t, tm) // q is typed into the comment
}

// After the comment posts, the conversation reloads with it and the cursor
// lands on it, scrolled into view.
func TestACommentPostedFromTheConversationShowsUnderTheCursor(t *testing.T) {
	tm, _, gh := startConversation(t)
	b := roadmapBoard()
	b.Items[0].Comments = 3 // acme/web#18, so the fake answers issuecomment-4
	gh.SetBoard("github.com", "tok-alice", b)
	openConversation(t, tm, "3 comments")
	c := fake.IssueConversation()
	c.Entries = append(c.Entries, app.Entry{Message: app.Message{Author: "alice", Association: "OWNER", CreatedAt: fake.Epoch,
		Body: "On it", URL: "https://github.com/acme/web/issues/18#issuecomment-4"}})
	gh.SetConversation("github.com", "tok-alice", "acme/web", 18, c) // what the reload reads
	press(tm, "cOn it")
	ctrlS(tm)
	waitText(t, tm, "issuecomment-4")

	if got, want := gh.Mutations(), []string{`tok-alice AddComment I_1 "On it"`}; !slices.Equal(got, want) {
		t.Errorf("mutations = %q, want %q", got, want)
	}
	quitAndGolden(t, tm) // 4 comments, the cursor on alice's
}

// esc in the composer returns to the conversation as it was, cursor
// included, without posting.
func TestEscInTheComposerReturnsToTheConversation(t *testing.T) {
	tm, _, gh := startConversation(t)
	openConversation(t, tm, "3 comments")
	press(tm, "jcdraft\x1b")
	waitText(t, tm, "Comment discarded")

	quitAndGolden(t, tm)
	if got := gh.Mutations(); len(got) != 0 {
		t.Errorf("mutations = %q, want none", got)
	}
}

// A failed post is an error in the status line; the composer keeps the
// text to retry, and the conversation is not reloaded.
func TestAFailedPostFromTheConversationIsShownInTheStatusLine(t *testing.T) {
	tm, _, gh := startConversation(t)
	openConversation(t, tm, "3 comments")
	gh.FailMutation("AddComment", errors.New("HTTP 502"))
	press(tm, "cOn it")
	ctrlS(tm)
	waitText(t, tm, "HTTP 502")

	ctrlCAndGolden(t, tm) // the composer with "On it", the error below
}

// A comment GitHub hid is one folded "hidden: <reason>" line; l/→ unfolds
// it, its header marked hidden, and h/← folds it again. A hidden reply in
// an unfolded review thread folds the same way.
func TestHiddenCommentsFoldToOneLine(t *testing.T) {
	for _, tc := range []struct{ name, keys string }{
		{"Folded", "jj"},
		{"Unfolded", "jjl"},
		{"FoldedAgain", "jjlh"},
		{"ThreadReplyFolded", "jjj"},
		{"ThreadReplyUnfolded", "jjjl"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var tm *teatest.TestModel
			if strings.HasPrefix(tc.name, "Thread") {
				tm = startPRConversation(t)
				openConversation(t, tm, "3 reviews")
			} else {
				tm, _, _ = startConversation(t)
				openConversation(t, tm, "3 comments")
			}
			press(tm, tc.keys)
			quitAndGolden(t, tm)
		})
	}
}

// A review GitHub hid folds with the review threads it opened: folded, it
// is one "hidden" line with no review thread under it, and j skips past
// them to the next entry; unfolded, its review threads show again, each
// with its own fold.
func TestAHiddenReviewFoldsItsReviewThreads(t *testing.T) {
	for _, tc := range []struct{ name, keys string }{
		{"Folded", "j"},
		{"FoldedNext", "jj"},
		{"Unfolded", "jl"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm, _, gh := startBoardsGH(t)
			c := fake.PullRequestConversation()
			c.Entries[0].Hidden, c.Entries[0].HiddenReason = true, "resolved"
			gh.SetConversation("github.com", "tok-alice", "acme/web", 21, c)
			press(tm, "\r2")
			openConversation(t, tm, "3 reviews")
			press(tm, tc.keys)
			quitAndGolden(t, tm)
		})
	}
}

// A message with reactions shows them under its body, each emoji with how
// many gave it.
func TestMessagesShowTheirReactions(t *testing.T) {
	for _, tc := range []struct{ name, keys, want string }{
		{"Description", "", "👍 3  🎉 1"},
		{"Comment", "j", "❤ 2"}, // ❤️ without its variation selector, for wcwidth terminals
	} {
		t.Run(tc.name, func(t *testing.T) {
			tm, _, _ := startConversation(t)
			openConversation(t, tm, "3 comments")
			press(tm, tc.keys)
			if view := finalView(t, tm); !strings.Contains(view, tc.want) {
				t.Errorf("want %q in the conversation:\n%s", tc.want, view)
			}
		})
	}
}
