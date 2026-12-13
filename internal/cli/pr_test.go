package cli_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/fake"
)

func TestPRListJSONShowsPullRequestsAuthoredByOrAssignedToTheProfileUser(t *testing.T) {
	got := itemListJSON(t, "pr", "list", "--project", "acme/12", "--state", "all")

	want := []listedItem{
		{Key: "acme/web#21", Kind: "pull_request", Repo: "acme/web", Number: 21, Title: "Fix login redirect", State: "open",
			Project: "acme/12", Author: "alice-acme", Assignees: []string{"alice-acme"},
			Branches: []string{}, PullRequests: []string{}, URL: "https://github.com/acme/web/pull/21"},
		{Key: "acme/web#22", Kind: "pull_request", Repo: "acme/web", Number: 22, Title: "Dark mode toggle", State: "open",
			Status: "In Progress", Project: "acme/12", Author: "Alice-acme", Assignees: []string{},
			Branches: []string{"30-dark-mode"}, PullRequests: []string{}, Draft: true, URL: "https://github.com/acme/web/pull/22"},
		{Key: "acme/api#19", Kind: "pull_request", Repo: "acme/api", Number: 19, Title: "Cache search results", State: "merged",
			Status: "Done", Project: "acme/12", Author: "bob", Assignees: []string{"alice-acme"},
			Branches: []string{"19-cache"}, PullRequests: []string{}, ReviewDecision: "APPROVED", URL: "https://github.com/acme/api/pull/19"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("pull requests =\n%+v\nwant\n%+v", got, want)
	}
}

func TestPRListAllShowsEveryPullRequestInProjectOrder(t *testing.T) {
	got := itemListJSON(t, "pr", "list", "--project", "acme/12", "--all", "--state", "all")

	var keys []string
	for _, it := range got {
		keys = append(keys, it.Key)
	}
	if want := []string{"acme/web#21", "acme/web#22", "acme/api#19", "acme/api#7", "acme/web#23"}; !reflect.DeepEqual(keys, want) {
		t.Fatalf("keys = %v, want %v", keys, want)
	}
	if got[3].State != "closed" || got[4].ReviewDecision != "CHANGES_REQUESTED" {
		t.Errorf("pull requests not authored by or assigned to the user = %+v", got[3:])
	}
}

// pr list also lists the project's related pull requests, after its own
// and marked as not in the project; issue list and the mine scope work as
// for any pull request.
func TestPRListIncludesRelatedPullRequests(t *testing.T) {
	sys, gh := healthyMachine(t)
	gh.SetBoard("github.com", "tok-acme", fake.RelatedPullsBoard("alice-acme"))
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
	type listed struct {
		Key       string `json:"key"`
		InProject bool   `json:"inProject"`
	}
	list := func(args ...string) []listed {
		t.Helper()
		code, out, errOut := runApp(t, a, append(args, "--project", "acme/12", "--state", "all", "--json")...)
		if code != 0 {
			t.Fatalf("exit code %d, stderr %q", code, errOut)
		}
		var got []listed
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}

	mine := []listed{{"acme/web#21", true}, {"acme/web#22", true}, {"acme/api#19", true}, {"acme/web#40", false}}
	if got := list("pr", "list"); !reflect.DeepEqual(got, mine) {
		t.Errorf("mine = %+v, want %+v", got, mine)
	}
	if got := list("pr", "list", "--all"); len(got) != 7 || got[6] != (listed{"acme/api#41", false}) {
		t.Errorf("all = %+v, want the 5 project pull requests then acme/web#40 and acme/api#41", got)
	}
	for _, it := range list("issue", "list", "--all") {
		if !it.InProject || strings.HasSuffix(it.Key, "#40") {
			t.Errorf("issue list has %+v", it)
		}
	}
}

// Issues and pull requests share one JSON schema: every key is always
// present and no value is null except parent and subIssues, which are null
// when there is none, so scripts can rely on it.
func TestItemListJSONHasAStableSchema(t *testing.T) {
	want := []string{"key", "kind", "repo", "number", "title", "state", "status", "project", "inProject", "author",
		"assignees", "branches", "pullRequests", "draft", "reviewDecision", "labels", "checks", "conflict", "url", "parent", "subIssues"}
	for _, cmd := range []string{"issue", "pr"} {
		t.Run(cmd, func(t *testing.T) {
			sys, gh := healthyMachine(t)
			gh.SetBoard("github.com", "tok-acme", roadmapBoard())
			a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

			code, out, errOut := runApp(t, a, cmd, "list", "--project", "acme/12", "--all", "--state", "all", "--json")

			if code != 0 {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}
			for _, k := range want {
				if strings.Count(out, `"`+k+`":`) != strings.Count(out, `"key":`) {
					t.Errorf("key %q is not on every item:\n%s", k, out)
				}
			}
			nullable := strings.NewReplacer(`"parent": null`, "", `"subIssues": null`, "")
			if strings.Contains(nullable.Replace(out), "null") {
				t.Errorf("output has a null:\n%s", out)
			}
		})
	}
}

func TestPRListTableShowsKeyTitleStateReviewStatus(t *testing.T) {
	sys, gh := healthyMachine(t)
	gh.SetBoard("github.com", "tok-acme", roadmapBoard())
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, out, errOut := runApp(t, a, "pr", "list", "--project", "acme/12", "--state", "all")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	want := "KEY          TITLE                 STATE   REVIEW    STATUS\n" +
		"acme/web#21  Fix login redirect    open    -         -\n" +
		"acme/web#22  Dark mode toggle      draft   -         In Progress\n" +
		"acme/api#19  Cache search results  merged  approved  Done\n"
	if out != want {
		t.Fatalf("stdout =\n%s\nwant\n%s", out, want)
	}
}
