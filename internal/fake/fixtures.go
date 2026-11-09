package fake

import (
	"strings"

	"github.com/moonlink-cli/moonlink/internal/app"
)

// RoadmapBoard is project acme/12 as seen by user, the test fixture shared
// by the CLI and TUI tests: issues assigned to user (one closed, one with
// the login cased differently), to someone else, and to nobody, plus pull
// requests covering each state: open (assigned), draft (authored), merged
// (assigned, approved), and two that are not user's (closed, and open with
// changes requested).
func RoadmapBoard(user string) app.Board {
	shout := strings.ToUpper(user[:1]) + user[1:] // the user's login, cased differently
	mine := []string{user}
	return app.Board{
		Project: app.Project{ID: "PVT_12", Owner: "acme", Number: 12, Title: "Roadmap", URL: "https://github.com/orgs/acme/projects/12"},
		Status: app.StatusField{ID: "PVTSSF_1", Options: []app.StatusOption{
			{ID: "o1", Name: "Todo"}, {ID: "o2", Name: "In Progress"}, {ID: "o3", Name: "Done"}}},
		Items: []app.Item{
			{ID: "PVTI_1", ContentID: "I_1", Kind: app.KindIssue, Repo: "acme/web", Number: 18, Title: "Fix login",
				URL: "https://github.com/acme/web/issues/18", State: app.StateOpen, Status: "In Progress", StatusOptionID: "o2",
				Author: "bob", Assignees: []string{shout, "carol"}, Branches: []string{"18-fix-login"},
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
				Author: shout, Branches: []string{"30-dark-mode"}},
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

// WorstCaseTitle is an item title that tries to break the screen: a tab,
// an escape sequence, a bell, a bidi override, a ZWJ emoji, a flag, a
// VS16 emoji, CJK, and a combining mark. The sandbox issue the
// verify-moonlink TUI feature uses carries the same kinds of characters.
const WorstCaseTitle = "Tab\there \x1b[31mred\x1b[0m bell\a rlo\u202eab 👩\u200d💻 🇨🇴 ❤\ufe0f 日本語 e\u0301"
