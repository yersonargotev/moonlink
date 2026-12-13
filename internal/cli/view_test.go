package cli_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// conversationApp is roadmapApp with acme/web#18's conversation
// (fake.IssueConversation) visible to the work profile's token.
func conversationApp(t *testing.T) *app.App {
	t.Helper()
	a, gh := roadmapApp(t)
	gh.SetConversation("github.com", "tok-acme", "acme/web", 18, fake.IssueConversation())
	return a
}

type viewedMessage struct {
	Kind        string `json:"kind,omitempty"`
	State       string `json:"state,omitempty"`
	ID          string `json:"id"`
	Author      string `json:"author"`
	Association string `json:"association"`
	CreatedAt   string `json:"createdAt"`
	Edited      bool   `json:"edited"`
	Body        string `json:"body"`
	URL         string `json:"url"`
}

type viewedConversation struct {
	Key         string          `json:"key"`
	Kind        string          `json:"kind"`
	Title       string          `json:"title"`
	URL         string          `json:"url"`
	Description viewedMessage   `json:"description"`
	Entries     []viewedMessage `json:"entries"`
}

func TestIssueViewJSONPrintsTheDescriptionThenTheCommentsInOrder(t *testing.T) {
	code, out, errOut := runApp(t, conversationApp(t), "issue", "view", "acme/web#18", "--json")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	var got viewedConversation
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("stdout is not a JSON object: %v\n%s", err, out)
	}
	want := viewedConversation{
		Key: "acme/web#18", Kind: "issue", Title: "Fix login", URL: "https://github.com/acme/web/issues/18",
		Description: viewedMessage{ID: "I_1", Author: "bob", Association: "MEMBER", CreatedAt: "2025-12-28T09:00:00Z",
			Body: "## Steps\n\n1. Open `/login`\n2. Submit **valid** credentials\n\nThe page reloads instead of signing in, and the session cookie never reaches the browser, so every retry starts over.",
			URL:  "https://github.com/acme/web/issues/18"},
		Entries: []viewedMessage{
			{Kind: "comment", ID: "IC_1", Author: "alice", Association: "OWNER", CreatedAt: "2026-01-02T09:00:00Z", Edited: true,
				Body: "Reproduced. The cookie is set on the wrong path:\n\n```go\nhttp.SetCookie(w, &http.Cookie{Path: \"/api\"})\n```",
				URL:  "https://github.com/acme/web/issues/18#issuecomment-1"},
			{Kind: "comment", ID: "IC_2", Author: "ghost", Association: "NONE", CreatedAt: "2026-01-05T04:00:00Z",
				Body: "Same here :+1:", URL: "https://github.com/acme/web/issues/18#issuecomment-2"},
			{Kind: "comment", ID: "IC_3", Author: "carol", Association: "CONTRIBUTOR", CreatedAt: "2026-01-05T08:40:00Z",
				Body: "Fix in acme/web#21.", URL: "https://github.com/acme/web/issues/18#issuecomment-3"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("conversation =\n%+v\nwant\n%+v", got, want)
	}
}

// --json gives every message its hidden state, the reason GitHub hid it,
// and its reactions by count: on the description, comments, reviews, and
// review thread comments.
func TestViewJSONIncludesHiddenStateAndReactions(t *testing.T) {
	type message struct {
		ID           string `json:"id"`
		Hidden       bool   `json:"hidden"`
		HiddenReason string `json:"hiddenReason"`
		Reactions    []struct {
			Content string `json:"content"`
			Count   int    `json:"count"`
		} `json:"reactions"`
		ReviewThreads []struct {
			Comments []message `json:"comments"`
		} `json:"reviewThreads"`
	}
	var issue, pr struct {
		Description message   `json:"description"`
		Entries     []message `json:"entries"`
	}
	for _, run := range []struct {
		app  *app.App
		args []string
		into any
	}{
		{conversationApp(t), []string{"issue", "view", "acme/web#18", "--json"}, &issue},
		{prConversationApp(t), []string{"pr", "view", "acme/web#21", "--json"}, &pr},
	} {
		code, out, errOut := runApp(t, run.app, run.args...)
		if code != 0 {
			t.Fatalf("%v: exit code %d, stderr %q", run.args, code, errOut)
		}
		if err := json.Unmarshal([]byte(out), run.into); err != nil {
			t.Fatalf("stdout is not a JSON object: %v\n%s", err, out)
		}
	}
	summary := func(m message) string {
		s := fmt.Sprintf("%s hidden=%v %q", m.ID, m.Hidden, m.HiddenReason)
		for _, r := range m.Reactions {
			s += fmt.Sprintf(" %s:%d", r.Content, r.Count)
		}
		return s
	}
	got := []string{summary(issue.Description), summary(issue.Entries[0]), summary(issue.Entries[1]),
		summary(pr.Entries[0]), summary(pr.Entries[0].ReviewThreads[0].Comments[1])}
	want := []string{
		`I_1 hidden=false "" THUMBS_UP:3 HOORAY:1`,
		`IC_1 hidden=false "" HEART:2`,
		`IC_2 hidden=true "off-topic"`,
		`PRR_1 hidden=false "" THUMBS_UP:2 EYES:1`,
		`PRRC_6 hidden=true "spam"`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("messages =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Off a terminal, the conversation prints as plain text: Markdown as
// written, each entry under a header line, and its reactions under the
// body. A hidden comment prints in full, its header saying why GitHub hid
// it.
func TestIssueViewOffATerminalPrintsPlainText(t *testing.T) {
	code, out, errOut := runApp(t, conversationApp(t), "issue", "view", "acme/web#18")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	want := "acme/web#18 Fix login\n" +
		"https://github.com/acme/web/issues/18\n" +
		"Labels: bug, good first issue\n" +
		"\n" +
		"bob · member · 2025-12-28 09:00 UTC\n" +
		"## Steps\n\n1. Open `/login`\n2. Submit **valid** credentials\n\nThe page reloads instead of signing in, and the session cookie never reaches the browser, so every retry starts over.\n" +
		"👍 3  🎉 1\n" +
		"\n" +
		"alice · owner · 2026-01-02 09:00 UTC · edited\n" +
		"Reproduced. The cookie is set on the wrong path:\n\n```go\nhttp.SetCookie(w, &http.Cookie{Path: \"/api\"})\n```\n" +
		"❤️ 2\n" +
		"\n" +
		"ghost · 2026-01-05 04:00 UTC · hidden: off-topic\n" +
		"Same here :+1:\n" +
		"\n" +
		"carol · contributor · 2026-01-05 08:40 UTC\n" +
		"Fix in acme/web#21.\n"
	if out != want {
		t.Errorf("stdout =\n%s\nwant\n%s", out, want)
	}
}

// prConversationApp is roadmapApp with acme/web#21's conversation
// (fake.PullRequestConversation) visible to the work profile's token.
func prConversationApp(t *testing.T) *app.App {
	t.Helper()
	a, gh := roadmapApp(t)
	gh.SetConversation("github.com", "tok-acme", "acme/web", 21, fake.PullRequestConversation())
	return a
}

// pr view --json prints the reviews among the comments, in order, each
// with its verdict.
func TestPRViewJSONIncludesTheReviews(t *testing.T) {
	code, out, errOut := runApp(t, prConversationApp(t), "pr", "view", "acme/web#21", "--json")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	var got viewedConversation
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("stdout is not a JSON object: %v\n%s", err, out)
	}
	const url = "https://github.com/acme/web/pull/21"
	want := viewedConversation{
		Key: "acme/web#21", Kind: "pull_request", Title: "Fix login redirect", URL: url,
		Description: viewedMessage{ID: "PR_1", Author: "alice", Association: "MEMBER", CreatedAt: "2026-01-01T09:00:00Z",
			Body: "Sets the session cookie on `/` so the redirect after sign-in keeps it.\n\nFixes acme/web#18.", URL: url},
		Entries: []viewedMessage{
			{Kind: "review", State: "CHANGES_REQUESTED", ID: "PRR_1", Author: "bob", Association: "MEMBER", CreatedAt: "2026-01-02T09:00:00Z",
				Body: "The fix works, but please add a test:\n\n- sign in\n- follow the redirect", URL: url + "#pullrequestreview-1"},
			{Kind: "comment", ID: "IC_21", Author: "carol", Association: "CONTRIBUTOR", CreatedAt: "2026-01-03T09:00:00Z",
				Body: "Tried it locally, signs in fine.", URL: url + "#issuecomment-21"},
			{Kind: "review", State: "APPROVED", ID: "PRR_2", Author: "bob", Association: "MEMBER", CreatedAt: "2026-01-05T06:00:00Z",
				URL: url + "#pullrequestreview-2"},
			{Kind: "review", State: "COMMENTED", ID: "PRR_3", Author: "dave", Association: "NONE", CreatedAt: "2026-01-05T08:00:00Z",
				Edited: true, Body: "Nit: `next` could be `redirectTo`.", URL: url + "#pullrequestreview-3"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("conversation =\n%+v\nwant\n%+v", got, want)
	}
}

// pr view --json gives each review the review threads it opened: anchor,
// diff side, resolved and outdated flags, diff hunk, and every comment.
func TestPRViewJSONIncludesTheReviewThreadsOfEachReview(t *testing.T) {
	code, out, errOut := runApp(t, prConversationApp(t), "pr", "view", "acme/web#21", "--json")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	type reviewThread struct {
		ID        string          `json:"id"`
		Path      string          `json:"path"`
		Line      int             `json:"line"`
		StartLine int             `json:"startLine"`
		DiffSide  string          `json:"diffSide"`
		Resolved  bool            `json:"resolved"`
		Outdated  bool            `json:"outdated"`
		DiffHunk  string          `json:"diffHunk"`
		Comments  []viewedMessage `json:"comments"`
	}
	var got struct {
		Entries []struct {
			ID            string         `json:"id"`
			ReviewThreads []reviewThread `json:"reviewThreads"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("stdout is not a JSON object: %v\n%s", err, out)
	}
	reviewThreads := map[string][]reviewThread{}
	for _, e := range got.Entries {
		reviewThreads[e.ID] = e.ReviewThreads
	}
	const url = "https://github.com/acme/web/pull/21"
	bobs := reviewThreads["PRR_1"]
	if len(bobs) != 2 || len(reviewThreads["PRR_3"]) != 1 || reviewThreads["IC_21"] != nil || reviewThreads["PRR_2"] != nil {
		t.Fatalf("review threads by entry = %+v, want 2 under PRR_1, 1 under PRR_3, none elsewhere", reviewThreads)
	}
	wantOpen := reviewThread{ID: "PRRT_1", Path: "auth/session.go", Line: 42, DiffSide: "RIGHT",
		DiffHunk: "@@ -38,6 +38,6 @@ func setSession(w http.ResponseWriter, s Session) {\n" +
			"     http.SetCookie(w, &http.Cookie{\n         Name:  \"session\",\n-        Path:  \"/api\",\n+        Path:  \"/\",",
		Comments: []viewedMessage{
			{ID: "PRRC_1", Author: "bob", Association: "MEMBER", CreatedAt: "2026-01-02T09:00:00Z",
				Body: "This drops the cookie's `Secure` flag.", URL: url + "#discussion_r1"},
			{ID: "PRRC_6", Author: "eve", Association: "NONE", CreatedAt: "2026-01-03T09:00:00Z",
				Body: "Cheap cookies at example.com!", URL: url + "#discussion_r6"},
			{ID: "PRRC_4", Author: "alice", Association: "MEMBER", CreatedAt: "2026-01-05T08:30:00Z",
				Body: "Restored it in the last commit.", URL: url + "#discussion_r4"},
		}}
	if !reflect.DeepEqual(bobs[0], wantOpen) {
		t.Errorf("open thread =\n%+v\nwant\n%+v", bobs[0], wantOpen)
	}
	if r := bobs[1]; !r.Resolved || r.Outdated || r.StartLine != 10 || r.Line != 14 || len(r.Comments) != 2 {
		t.Errorf("resolved review thread = %+v, want resolved, lines 10-14, 2 comments", r)
	}
	if o := reviewThreads["PRR_3"][0]; !o.Outdated || o.Resolved || o.Line != 7 {
		t.Errorf("outdated review thread = %+v, want outdated at line 7", o)
	}
}

// Off a terminal, each review's header names its verdict; a review
// without a body is its header alone. Under a review, each review thread
// it opened prints in full, resolved and outdated ones too: its anchor,
// its diff hunk, and its comments, a late reply among them.
func TestPRViewOffATerminalPrintsTheReviewsAndTheirReviewThreadsInFull(t *testing.T) {
	code, out, errOut := runApp(t, prConversationApp(t), "pr", "view", "acme/web#21")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	want := "acme/web#21 Fix login redirect\n" +
		"https://github.com/acme/web/pull/21\n" +
		"Labels: bug\n" +
		"\n" +
		"alice · member · 2026-01-01 09:00 UTC\n" +
		"Sets the session cookie on `/` so the redirect after sign-in keeps it.\n\nFixes acme/web#18.\n" +
		"\n" +
		"bob · changes requested · member · 2026-01-02 09:00 UTC\n" +
		"The fix works, but please add a test:\n\n- sign in\n- follow the redirect\n" +
		"👍 2  👀 1\n" +
		"\n" +
		"  auth/session.go:42\n" +
		"  @@ -38,6 +38,6 @@ func setSession(w http.ResponseWriter, s Session) {\n" +
		"       http.SetCookie(w, &http.Cookie{\n" +
		"           Name:  \"session\",\n" +
		"  -        Path:  \"/api\",\n" +
		"  +        Path:  \"/\",\n" +
		"\n" +
		"  bob · member · 2026-01-02 09:00 UTC\n" +
		"  This drops the cookie's `Secure` flag.\n" +
		"\n" +
		"  eve · 2026-01-03 09:00 UTC · hidden: spam\n" +
		"  Cheap cookies at example.com!\n" +
		"\n" +
		"  alice · member · 2026-01-05 08:30 UTC\n" +
		"  Restored it in the last commit.\n" +
		"\n" +
		"  auth/session_test.go:10-14 · resolved\n" +
		"  @@ -0,0 +1,14 @@\n" +
		"  +package auth\n" +
		"  +\n" +
		"  +func TestSetSession(t *testing.T) {\n" +
		"  +    // ...\n" +
		"  +}\n" +
		"\n" +
		"  bob · member · 2026-01-02 09:00 UTC\n" +
		"  Cover the redirect here too.\n" +
		"\n" +
		"  alice · member · 2026-01-03 09:00 UTC\n" +
		"  Done.\n" +
		"\n" +
		"carol · contributor · 2026-01-03 09:00 UTC\n" +
		"Tried it locally, signs in fine.\n" +
		"\n" +
		"bob · approved · member · 2026-01-05 06:00 UTC\n" +
		"\n" +
		"dave · commented · 2026-01-05 08:00 UTC · edited\n" +
		"Nit: `next` could be `redirectTo`.\n" +
		"\n" +
		"  auth/redirect.go:7 · outdated\n" +
		"  @@ -5,3 +5,3 @@\n" +
		"   func redirect(w http.ResponseWriter, r *http.Request) {\n" +
		"  -    next := r.URL.Query().Get(\"next\")\n" +
		"  +    next := r.FormValue(\"next\")\n" +
		"\n" +
		"  dave · 2026-01-05 08:00 UTC\n" +
		"  `next` is user input; validate it.\n"
	if out != want {
		t.Errorf("stdout =\n%s\nwant\n%s", out, want)
	}
}

func TestIssueViewReportsAnUnreadableConversation(t *testing.T) {
	code, _, errOut := runApp(t, conversationApp(t), "issue", "view", "acme/web#99")

	if code == 0 || !strings.Contains(errOut, "acme/web#99") {
		t.Fatalf("exit code %d, stderr %q, want an error naming the item", code, errOut)
	}
}

func TestIssueViewRejectsAnInvalidReference(t *testing.T) {
	code, _, errOut := runApp(t, conversationApp(t), "issue", "view", "acme/web")

	if code == 0 || !strings.Contains(errOut, "want <owner>/<repo>#<number>") {
		t.Fatalf("exit code %d, stderr %q, want the reference format", code, errOut)
	}
}

func TestPRViewRejectsAnIssue(t *testing.T) {
	code, out, errOut := runApp(t, conversationApp(t), "pr", "view", "acme/web#18")

	if code == 0 || out != "" || !strings.Contains(errOut, "acme/web#18 is an issue, not a pull request") {
		t.Fatalf("exit code %d, stdout %q, stderr %q, want the kind mismatch", code, out, errOut)
	}
}

func TestIssueViewRejectsAPullRequest(t *testing.T) {
	code, out, errOut := runApp(t, prConversationApp(t), "issue", "view", "acme/web#21", "--json")

	if code == 0 || out != "" || !strings.Contains(errOut, "acme/web#21 is a pull request, not an issue") {
		t.Fatalf("exit code %d, stdout %q, stderr %q, want the kind mismatch", code, out, errOut)
	}
}
