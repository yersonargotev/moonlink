package fake

import (
	"strconv"
	"strings"
	"time"

	"github.com/yersonargotev/moonlink/internal/app"
)

// RoadmapBoard is project acme/12 as seen by user, the test fixture shared
// by the CLI and TUI tests: issues assigned to user (one closed, one with
// the login cased differently), to someone else, and to nobody, plus pull
// requests covering each state: open (assigned), draft (authored), merged
// (assigned, approved), and two that are not user's (closed, and open with
// changes requested).
func RoadmapBoard(user string) app.Board {
	recased := strings.ToUpper(user[:1]) + user[1:] // the user's login, cased differently
	mine := []string{user}
	return app.Board{
		Project: app.Project{ID: "PVT_12", Owner: "acme", Number: 12, Title: "Roadmap", URL: "https://github.com/orgs/acme/projects/12"},
		Status: app.StatusField{ID: "PVTSSF_1", Options: []app.StatusOption{
			{ID: "o1", Name: "Todo"}, {ID: "o2", Name: "In Progress"}, {ID: "o3", Name: "Done"}}},
		Items: []app.Item{
			{ID: "PVTI_1", ContentID: "I_1", Kind: app.KindIssue, Repo: "acme/web", Number: 18, Title: "Fix login",
				URL: "https://github.com/acme/web/issues/18", State: app.StateOpen, Status: "In Progress", StatusOptionID: "o2",
				Author: "bob", Assignees: []string{recased, "carol"}, Branches: []string{"18-fix-login"},
				PullRequests: []app.PullRef{{Repo: "acme/web", Number: 21, URL: "https://github.com/acme/web/pull/21"}}},
			{ID: "PVTI_2", ContentID: "I_2", Kind: app.KindIssue, Repo: "acme/api", Number: 5, Title: "Rate limit search",
				URL: "https://github.com/acme/api/issues/5", State: app.StateOpen, Status: "Todo", StatusOptionID: "o1",
				Author: user, Assignees: []string{"bob"}},
			{ID: "PVTI_3", ContentID: "PR_1", Kind: app.KindPullRequest, Repo: "acme/web", Number: 21, Title: "Fix login redirect",
				URL: "https://github.com/acme/web/pull/21", State: app.StateOpen, Author: user, Assignees: mine},
			{ID: "PVTI_4", ContentID: "I_3", Kind: app.KindIssue, Repo: "acme/web", Number: 30, Title: "Dark mode",
				URL: "https://github.com/acme/web/issues/30", State: app.StateOpen, Author: "carol"},
			{ID: "PVTI_5", ContentID: "I_4", Kind: app.KindIssue, Repo: "acme/api", Number: 2, Title: "Login audit log",
				URL: "https://github.com/acme/api/issues/2", State: app.StateClosed, Status: "Done", StatusOptionID: "o3",
				Author: "bob", Assignees: mine},
			{ID: "PVTI_6", ContentID: "PR_2", Kind: app.KindPullRequest, Repo: "acme/web", Number: 22, Title: "Dark mode toggle",
				URL: "https://github.com/acme/web/pull/22", State: app.StateOpen, Draft: true, Status: "In Progress", StatusOptionID: "o2",
				Author: recased, Branches: []string{"30-dark-mode"}},
			{ID: "PVTI_7", ContentID: "PR_3", Kind: app.KindPullRequest, Repo: "acme/api", Number: 19, Title: "Cache search results",
				URL: "https://github.com/acme/api/pull/19", State: app.StateMerged, ReviewDecision: "APPROVED", Status: "Done", StatusOptionID: "o3",
				Author: "bob", Assignees: mine, Branches: []string{"19-cache"}},
			{ID: "PVTI_8", ContentID: "PR_4", Kind: app.KindPullRequest, Repo: "acme/api", Number: 7, Title: "Bump deps",
				URL: "https://github.com/acme/api/pull/7", State: app.StateClosed, Author: "carol", Assignees: []string{"bob"}},
			{ID: "PVTI_9", ContentID: "PR_5", Kind: app.KindPullRequest, Repo: "acme/web", Number: 23, Title: "Rewrite auth",
				URL: "https://github.com/acme/web/pull/23", State: app.StateOpen, ReviewDecision: "CHANGES_REQUESTED", Author: "bob"},
		},
	}
}

// RelatedPullsBoard is RoadmapBoard with related pull requests, which are
// not items of the project: acme/web#40, open and authored by user, and
// acme/api#41, merged and someone else's.
func RelatedPullsBoard(user string) app.Board {
	b := RoadmapBoard(user)
	b.Related = []app.Item{
		{ContentID: "PR_40", Kind: app.KindPullRequest, Repo: "acme/web", Number: 40, Title: "Fix login cookie",
			URL: "https://github.com/acme/web/pull/40", State: app.StateOpen, ReviewDecision: "REVIEW_REQUIRED",
			Author: user, Branches: []string{"18-fix-login"}},
		{ContentID: "PR_41", Kind: app.KindPullRequest, Repo: "acme/api", Number: 41, Title: "Audit log writer",
			URL: "https://github.com/acme/api/pull/41", State: app.StateMerged, Author: "bob"},
	}
	return b
}

// LabelsBoard is RelatedPullsBoard with Labels, in GitHub's order: the
// issue acme/web#18 has bug and good first issue, the pull request
// acme/web#21 has bug, and the related pull request acme/web#40 has
// security. The other items have none.
func LabelsBoard(user string) app.Board {
	b := RelatedPullsBoard(user)
	bug := app.Label{Name: "bug", Color: "d73a4a"}
	b.Items[0].Labels = []app.Label{bug, {Name: "good first issue", Color: "7057ff"}}
	b.Items[2].Labels = []app.Label{bug}
	b.Related[0].Labels = []app.Label{{Name: "security", Color: "ee0701"}}
	return b
}

// ChecksBoard is RelatedPullsBoard with Checks and Conflicts on its open
// pull requests: acme/web#21 (user's, now In Progress) is failing, the
// draft acme/web#22 is passing with a Conflict, bob's acme/web#23 is
// passing, and the related acme/web#40 is pending. The merged and closed
// pull requests have neither, as GitHub reads them.
func ChecksBoard(user string) app.Board {
	b := RelatedPullsBoard(user)
	b.Items[2].Checks, b.Items[2].Status, b.Items[2].StatusOptionID = app.ChecksFailing, "In Progress", "o2"
	b.Items[5].Checks, b.Items[5].Conflict = app.ChecksPassing, true
	b.Items[8].Checks = app.ChecksPassing
	b.Related[0].Checks = app.ChecksPending
	return b
}

// ReviewRequestsBoard is RoadmapBoard with pull requests other people
// wrote that carry review requests: in the project, acme/web#50 (for user,
// with the login cased differently, and carol; In Progress), acme/web#51
// (a draft, for user; Todo), acme/api#52 (for carol only), and acme/api#54
// (merged, with a request for user that nobody answered; Done); and the
// related acme/web#53 (for user).
func ReviewRequestsBoard(user string) app.Board {
	recased := strings.ToUpper(user[:1]) + user[1:] // the user's login, cased differently
	b := RoadmapBoard(user)
	b.Items = append(b.Items,
		app.Item{ID: "PVTI_50", ContentID: "PR_50", Kind: app.KindPullRequest, Repo: "acme/web", Number: 50, Title: "Rotate session keys",
			URL: "https://github.com/acme/web/pull/50", State: app.StateOpen, ReviewDecision: "REVIEW_REQUIRED", Status: "In Progress", StatusOptionID: "o2",
			Author: "bob", ReviewRequests: []string{recased, "carol"}},
		app.Item{ID: "PVTI_51", ContentID: "PR_51", Kind: app.KindPullRequest, Repo: "acme/web", Number: 51, Title: "Passkey prototype",
			URL: "https://github.com/acme/web/pull/51", State: app.StateOpen, Draft: true, Status: "Todo", StatusOptionID: "o1",
			Author: "carol", ReviewRequests: []string{user}},
		app.Item{ID: "PVTI_52", ContentID: "PR_52", Kind: app.KindPullRequest, Repo: "acme/api", Number: 52, Title: "Paginate search",
			URL: "https://github.com/acme/api/pull/52", State: app.StateOpen, ReviewDecision: "REVIEW_REQUIRED", Status: "In Progress", StatusOptionID: "o2",
			Author: "bob", ReviewRequests: []string{"carol"}},
		app.Item{ID: "PVTI_54", ContentID: "PR_54", Kind: app.KindPullRequest, Repo: "acme/api", Number: 54, Title: "Drop legacy tokens",
			URL: "https://github.com/acme/api/pull/54", State: app.StateMerged, ReviewDecision: "APPROVED", Status: "Done", StatusOptionID: "o3",
			Author: "bob", ReviewRequests: []string{user}})
	b.Related = []app.Item{
		{ContentID: "PR_53", Kind: app.KindPullRequest, Repo: "acme/web", Number: 53, Title: "Trim cookie size",
			URL: "https://github.com/acme/web/pull/53", State: app.StateOpen, Author: "bob", ReviewRequests: []string{user}},
	}
	return b
}

// SubIssuesBoard is project acme/12 as seen by user, with sub-issues across
// repositories: acme/web#18 is the parent of acme/api#5 (a cross-repository
// sub-issue), of acme/web#19, and of acme/web#99, which is not in the
// project, so its progress counts 1 of 3 closed; acme/web#19 is in turn the
// parent of acme/web#20 (three levels); acme/web#30's parent acme/design#1
// is outside the project. Every item is assigned to user, and the pull
// request acme/web#21 has neither a parent nor sub-issues.
func SubIssuesBoard(user string) app.Board {
	mine := []string{user}
	issue := func(id, repo string, n int, title string, state app.ItemState) app.Item {
		return app.Item{ID: "PVTI_" + id, ContentID: "I_" + id, Kind: app.KindIssue, Repo: repo, Number: n, Title: title,
			URL: "https://github.com/" + repo + "/issues/" + strconv.Itoa(n), State: state, Author: "bob", Assignees: mine}
	}
	epic := issue("18", "acme/web", 18, "Login revamp", app.StateOpen)
	epic.SubIssues = app.SubIssueProgress{Completed: 1, Total: 3}
	limit := issue("5", "acme/api", 5, "Rate limit login", app.StateOpen)
	limit.Parent = &app.IssueRef{Repo: "acme/web", Number: 18}
	form := issue("19", "acme/web", 19, "Login form", app.StateClosed)
	form.Parent, form.SubIssues = &app.IssueRef{Repo: "acme/web", Number: 18}, app.SubIssueProgress{Completed: 1, Total: 1}
	validation := issue("20", "acme/web", 20, "Validate the login form", app.StateClosed)
	validation.Parent = &app.IssueRef{Repo: "acme/web", Number: 19}
	dark := issue("30", "acme/web", 30, "Dark mode", app.StateOpen)
	dark.Parent = &app.IssueRef{Repo: "acme/design", Number: 1}
	return app.Board{
		Project: app.Project{ID: "PVT_12", Owner: "acme", Number: 12, Title: "Roadmap", URL: "https://github.com/orgs/acme/projects/12"},
		Items: []app.Item{epic, limit, form, validation, dark,
			{ID: "PVTI_21", ContentID: "PR_21", Kind: app.KindPullRequest, Repo: "acme/web", Number: 21, Title: "Login form",
				URL: "https://github.com/acme/web/pull/21", State: app.StateOpen, Author: user, Assignees: mine}},
	}
}

// SubIssueTreeBoard is SubIssuesBoard with two more breakdowns: acme/web#50,
// assigned to someone else, is the parent of acme/web#51, assigned to user
// (so the mine scope hides the parent); and acme/api#60 heads a chain of
// sub-issues eight levels deep (GitHub's limit), acme/api#61 to #67, each
// the only sub-issue of the one before, with titles too long for a narrow
// list. acme/web#51 and acme/api#60 are In Progress, so Today lists a
// sub-issue and a root.
func SubIssueTreeBoard(user string) app.Board {
	b := SubIssuesBoard(user)
	issue := func(repo string, n int, title string, assignee string) app.Item {
		id := strconv.Itoa(n)
		return app.Item{ID: "PVTI_" + id, ContentID: "I_" + id, Kind: app.KindIssue, Repo: repo, Number: n, Title: title,
			URL: "https://github.com/" + repo + "/issues/" + id, State: app.StateOpen, Author: "bob", Assignees: []string{assignee}}
	}
	timeout := issue("acme/web", 50, "Session timeout", "bob")
	timeout.SubIssues = app.SubIssueProgress{Total: 1}
	warn := issue("acme/web", 51, "Warn before the session times out", user)
	warn.Parent = &app.IssueRef{Repo: "acme/web", Number: 50}
	warn.Status = "In Progress"
	b.Items = append(b.Items, timeout, warn)
	for level := 1; level <= 8; level++ {
		it := issue("acme/api", 59+level, "Level "+strconv.Itoa(level)+" of a breakdown nested as deep as GitHub allows", user)
		if level > 1 {
			it.Parent = &app.IssueRef{Repo: "acme/api", Number: 58 + level}
		} else {
			it.Status = "In Progress"
		}
		if level < 8 {
			it.SubIssues = app.SubIssueProgress{Total: 1}
		}
		b.Items = append(b.Items, it)
	}
	return b
}

// WorstCaseTitle is an item title that tries to break the screen: a tab,
// an escape sequence, a bell, a bidi override, a ZWJ emoji, a flag, a
// VS16 emoji, CJK, and a combining mark. The sandbox issue the
// verify-moonlink TUI feature uses carries the same kinds of characters.
const WorstCaseTitle = "Tab\there \x1b[31mred\x1b[0m bell\a rlo\u202eab 👩\u200d💻 🇨🇴 ❤\ufe0f 日本語 e\u0301"

// PullRequestConversation is the conversation of RoadmapBoard's
// acme/web#21 ("Fix login redirect"), as of Epoch: alice's description,
// then, in the order they were written, bob's review requesting changes, a
// comment by carol, bob's approval without a body, and dave's edited
// "commented" review. Pending and empty "commented" reviews are not
// entries, so there are none here. Bob's review opened an open review
// thread on auth/session.go:42, which alice answered last of all (after a
// reply by eve, hidden as spam), and a resolved one on a range of the
// test; dave's opened a review thread since outdated.
// Bob's review has reactions (👍 2  👀 1).
func PullRequestConversation() app.Conversation {
	const url = "https://github.com/acme/web/pull/21"
	comment := func(id, author, association string, at time.Time, body string) app.Message {
		return app.Message{ID: "PRRC_" + id, Author: author, Association: app.Association(association), CreatedAt: at,
			Body: body, URL: url + "#discussion_r" + id}
	}
	spam := comment("6", "eve", "NONE", Epoch.AddDate(0, 0, -2), "Cheap cookies at example.com!")
	spam.Hidden, spam.HiddenReason = true, "spam"
	bobs := []app.ReviewThread{
		{ID: "PRRT_1", Path: "auth/session.go", Line: 42, Side: "RIGHT",
			DiffHunk: "@@ -38,6 +38,6 @@ func setSession(w http.ResponseWriter, s Session) {\n" +
				"     http.SetCookie(w, &http.Cookie{\n         Name:  \"session\",\n-        Path:  \"/api\",\n+        Path:  \"/\",",
			Comments: []app.Message{
				comment("1", "bob", "MEMBER", Epoch.AddDate(0, 0, -3), "This drops the cookie's `Secure` flag."),
				spam,
				comment("4", "alice", "MEMBER", Epoch.Add(-30*time.Minute), "Restored it in the last commit."),
			}},
		{ID: "PRRT_2", Path: "auth/session_test.go", StartLine: 10, Line: 14, Side: "RIGHT", Resolved: true,
			DiffHunk: "@@ -0,0 +1,14 @@\n+package auth\n+\n+func TestSetSession(t *testing.T) {\n+    // ...\n+}",
			Comments: []app.Message{
				comment("2", "bob", "MEMBER", Epoch.AddDate(0, 0, -3), "Cover the redirect here too."),
				comment("3", "alice", "MEMBER", Epoch.AddDate(0, 0, -2), "Done."),
			}},
	}
	daves := []app.ReviewThread{
		{ID: "PRRT_3", Path: "auth/redirect.go", Line: 7, Side: "RIGHT", Outdated: true,
			DiffHunk: "@@ -5,3 +5,3 @@\n func redirect(w http.ResponseWriter, r *http.Request) {\n-    next := r.URL.Query().Get(\"next\")\n+    next := r.FormValue(\"next\")",
			Comments: []app.Message{comment("5", "dave", "NONE", Epoch.Add(-time.Hour), "`next` is user input; validate it.")}},
	}
	return app.Conversation{
		Kind: app.KindPullRequest, Title: "Fix login redirect", URL: url, Labels: []app.Label{{Name: "bug", Color: "d73a4a"}},
		Description: app.Message{ID: "PR_1", Author: "alice", Association: "MEMBER", CreatedAt: Epoch.AddDate(0, 0, -4),
			Body: "Sets the session cookie on `/` so the redirect after sign-in keeps it.\n\nFixes acme/web#18.", URL: url},
		Entries: []app.Entry{
			{Message: app.Message{ID: "PRR_1", Author: "bob", Association: "MEMBER", CreatedAt: Epoch.AddDate(0, 0, -3),
				Body: "The fix works, but please add a test:\n\n- sign in\n- follow the redirect", URL: url + "#pullrequestreview-1",
				Reactions: []app.Reaction{{Content: "THUMBS_UP", Count: 2}, {Content: "EYES", Count: 1}}},
				Review: &app.Review{State: app.ReviewChangesRequested, ReviewThreads: bobs}},
			{Message: app.Message{ID: "IC_21", Author: "carol", Association: "CONTRIBUTOR", CreatedAt: Epoch.AddDate(0, 0, -2),
				Body: "Tried it locally, signs in fine.", URL: url + "#issuecomment-21"}},
			{Message: app.Message{ID: "PRR_2", Author: "bob", Association: "MEMBER", CreatedAt: Epoch.Add(-3 * time.Hour),
				URL: url + "#pullrequestreview-2"},
				Review: &app.Review{State: app.ReviewApproved}},
			{Message: app.Message{ID: "PRR_3", Author: "dave", Association: "NONE", CreatedAt: Epoch.Add(-time.Hour), Edited: true,
				Body: "Nit: `next` could be `redirectTo`.", URL: url + "#pullrequestreview-3"},
				Review: &app.Review{State: app.ReviewCommented, ReviewThreads: daves}},
		},
	}
}

// IssueConversation is the conversation of RoadmapBoard's acme/web#18
// ("Fix login"), as of Epoch: a Markdown description by bob, then three
// comments in the order they were written, one of them edited and one by a
// deleted account, which GitHub hid as off-topic. The description (👍 3
// 🎉 1) and alice's comment (❤️ 2) have reactions.
func IssueConversation() app.Conversation {
	return app.Conversation{
		Kind: app.KindIssue, Title: "Fix login", URL: "https://github.com/acme/web/issues/18",
		Labels: []app.Label{{Name: "bug", Color: "d73a4a"}, {Name: "good first issue", Color: "7057ff"}},
		Description: app.Message{ID: "I_1", Author: "bob", Association: "MEMBER", CreatedAt: Epoch.AddDate(0, 0, -8),
			Body:      "## Steps\n\n1. Open `/login`\n2. Submit **valid** credentials\n\nThe page reloads instead of signing in, and the session cookie never reaches the browser, so every retry starts over.",
			URL:       "https://github.com/acme/web/issues/18",
			Reactions: []app.Reaction{{Content: "THUMBS_UP", Count: 3}, {Content: "HOORAY", Count: 1}}},
		Entries: []app.Entry{
			{Message: app.Message{ID: "IC_1", Author: "alice", Association: "OWNER", CreatedAt: Epoch.AddDate(0, 0, -3),
				Edited: true, Body: "Reproduced. The cookie is set on the wrong path:\n\n```go\nhttp.SetCookie(w, &http.Cookie{Path: \"/api\"})\n```",
				URL: "https://github.com/acme/web/issues/18#issuecomment-1", Reactions: []app.Reaction{{Content: "HEART", Count: 2}}}},
			{Message: app.Message{ID: "IC_2", Author: "ghost", Association: "NONE", CreatedAt: Epoch.Add(-5 * time.Hour),
				Body: "Same here :+1:", URL: "https://github.com/acme/web/issues/18#issuecomment-2", Hidden: true, HiddenReason: "off-topic"}},
			{Message: app.Message{ID: "IC_3", Author: "carol", Association: "CONTRIBUTOR", CreatedAt: Epoch.Add(-20 * time.Minute),
				Body: "Fix in acme/web#21.", URL: "https://github.com/acme/web/issues/18#issuecomment-3"}},
		},
	}
}
