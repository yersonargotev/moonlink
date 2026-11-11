package cli_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/fake"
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

// Off a terminal, the conversation prints as plain text: Markdown as
// written, each entry under a header line.
func TestIssueViewOffATerminalPrintsPlainText(t *testing.T) {
	code, out, errOut := runApp(t, conversationApp(t), "issue", "view", "acme/web#18")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	want := "acme/web#18 Fix login\n" +
		"https://github.com/acme/web/issues/18\n" +
		"\n" +
		"bob · member · 2025-12-28 09:00 UTC\n" +
		"## Steps\n\n1. Open `/login`\n2. Submit **valid** credentials\n\nThe page reloads instead of signing in, and the session cookie never reaches the browser, so every retry starts over.\n" +
		"\n" +
		"alice · owner · 2026-01-02 09:00 UTC · edited\n" +
		"Reproduced. The cookie is set on the wrong path:\n\n```go\nhttp.SetCookie(w, &http.Cookie{Path: \"/api\"})\n```\n" +
		"\n" +
		"ghost · 2026-01-05 04:00 UTC\n" +
		"Same here :+1:\n" +
		"\n" +
		"carol · contributor · 2026-01-05 08:40 UTC\n" +
		"Fix in acme/web#21.\n"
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
