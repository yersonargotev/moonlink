package cli_test

import (
	"reflect"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// workListed is what a My work test reads of a listed item.
type workListed struct {
	Key       string `json:"key"`
	Project   string `json:"project"`
	Status    string `json:"status"`
	Profile   string `json:"profile"`
	InProject bool   `json:"inProject"`
}

// listMyWorkApp is acrossMachine with the My work of both profiles
// scripted as search returns it.
func listMyWorkApp(t *testing.T, personal, work []app.Item) *app.App {
	t.Helper()
	sys, gh := acrossMachine(t)
	gh.SetMyWork("github.com", "tok-alice", personal...)
	gh.SetMyWork("github.com", "tok-acme", work...)
	return fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
}

// Without --project, issue list adds the My work items of every profile
// that no listed project has, after the project items, each read as the
// profile whose search found it, with no project and no Status.
func TestIssueListWithoutProjectAddsMyWork(t *testing.T) {
	personal := []app.Item{
		{Kind: app.KindIssue, Repo: "oss/tool", Number: 3, Title: "Third-party bug", State: app.StateOpen, Assignees: []string{"alice"}},
	}
	work := []app.Item{
		// acme/web#18 is also an item of acme/12: listed once, as the project's.
		{Kind: app.KindIssue, Repo: "acme/web", Number: 18, Title: "Fix login", State: app.StateOpen, Assignees: []string{"alice-acme"}},
		{Kind: app.KindIssue, Repo: "acme/api", Number: 60, Title: "No project", State: app.StateOpen, Assignees: []string{"alice-acme"}},
		// A pull request is not an issue.
		{Kind: app.KindPullRequest, Repo: "acme/api", Number: 61, Title: "Mine", State: app.StateOpen, Author: "alice-acme"},
	}

	got := itemsJSONAs[workListed](t, listMyWorkApp(t, personal, work), "issue", "list")

	want := []workListed{
		{Key: "alice-labs/bot#3", Project: "alice-labs/1", Status: "Cooking", Profile: "personal", InProject: true},
		{Key: "alice-labs/bot#4", Project: "alice-labs/1", Status: "Queued", Profile: "personal", InProject: true},
		{Key: "acme/web#18", Project: "acme/12", Status: "In Progress", Profile: "work", InProject: true},
		{Key: "oss/tool#3", Profile: "personal"},
		{Key: "acme/api#60", Profile: "work"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("issue list =\n%+v\nwant\n%+v", got, want)
	}
}
