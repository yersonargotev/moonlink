package cli_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

func createApp(t *testing.T) (*app.App, *fake.GitHub) {
	t.Helper()
	sys, gh := healthyMachine(t)
	gh.SetBoard("github.com", "tok-acme", roadmapBoard())
	return fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)), gh
}

// lastItem reads acme/12 back as the work profile and returns its last item.
func lastItem(t *testing.T, gh *fake.GitHub) app.Item {
	t.Helper()
	b, err := gh.Board(context.Background(), app.Auth{Host: "github.com", Token: "tok-acme"}, "acme", 12, app.WithRelated)
	if err != nil {
		t.Fatal(err)
	}
	return b.Items[len(b.Items)-1]
}

// projectItem reads acme/12 back as the work profile and returns its item
// key.
func projectItem(t *testing.T, gh *fake.GitHub, key string) app.Item {
	t.Helper()
	b, err := gh.Board(context.Background(), app.Auth{Host: "github.com", Token: "tok-acme"}, "acme", 12, app.WithRelated)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range b.Items {
		if it.Key() == key {
			return it
		}
	}
	t.Fatalf("acme/12 has no item %s", key)
	return app.Item{}
}

func TestIssueCreateAddsTheIssueToTheProjectWithStatusAndAssignsMe(t *testing.T) {
	a, gh := createApp(t)

	code, out, errOut := runApp(t, a, "issue", "create", "--project", "acme/12", "--repo", "acme/api",
		"--title", "Cache tokens", "--body", "Avoid refetching.", "--status", "in progress", "--json")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	var got listedItem
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("stdout is not a JSON object: %v\n%s", err, out)
	}
	want := listedItem{Key: "acme/api#100", Kind: "issue", Repo: "acme/api", Number: 100, Title: "Cache tokens",
		State: "open", Status: "In Progress", Project: "acme/12", Assignees: []string{"alice-acme"},
		Branches: []string{}, PullRequests: []string{}, URL: "https://github.com/acme/api/issues/100"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("created =\n%+v\nwant\n%+v", got, want)
	}

	it := lastItem(t, gh)
	if it.Key() != "acme/api#100" || it.Status != "In Progress" || it.StatusOptionID != "o2" ||
		!reflect.DeepEqual(it.Assignees, []string{"alice-acme"}) {
		t.Errorf("project item = %+v, want acme/api#100 in In Progress assigned to alice-acme", it)
	}
	if body := gh.IssueBody("acme/api", 100); body != "Avoid refetching." {
		t.Errorf("issue body = %q", body)
	}
}

func TestIssueCreateWithoutStatusPrintsKeyAndURL(t *testing.T) {
	a, gh := createApp(t)

	code, out, errOut := runApp(t, a, "issue", "create", "--project", "acme/12", "--repo", "web", "--title", "Dark mode toggle")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	if want := "Created acme/web#100 https://github.com/acme/web/issues/100\n"; out != want {
		t.Fatalf("stdout = %q, want %q", out, want)
	}
	if it := lastItem(t, gh); it.Key() != "acme/web#100" || it.Status != "" {
		t.Errorf("project item = %+v, want acme/web#100 without status", it)
	}
}

func TestIssueCreateRejectsBadInputBeforeCreatingAnything(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"missing title", []string{"--repo", "acme/api"}, `required flag(s) "title" not set`},
		{"blank title", []string{"--repo", "acme/api", "--title", "  "}, "title is empty"},
		{"repo not in project", []string{"--repo", "acme/infra", "--title", "x"}, "acme/infra is not in acme/12; choose one of acme/api, acme/web"},
		{"unknown status", []string{"--repo", "acme/api", "--title", "x", "--status", "Blocked"}, `unknown status "Blocked" for acme/12; want one of: Todo, In Progress, Done`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, gh := createApp(t)

			code, _, errOut := runApp(t, a, append([]string{"issue", "create", "--project", "acme/12"}, tc.args...)...)

			if code == 0 || !strings.Contains(errOut, tc.want) {
				t.Fatalf("exit %d, stderr %q, want failure mentioning %q", code, errOut, tc.want)
			}
			if it, want := lastItem(t, gh), roadmapBoard().Items[len(roadmapBoard().Items)-1]; it.ID != want.ID {
				t.Errorf("project changed: last item %s, want %s", it.Key(), want.Key())
			}
		})
	}
}

func TestIssueCreateReportsAPartialFailureWithTheIssueURL(t *testing.T) {
	for _, tc := range []struct {
		name, failing, want string
		args                []string
	}{
		{"not added to project", "AddToProject", "created acme/api#100 (https://github.com/acme/api/issues/100) but could not add it to acme/12: boom", nil},
		{"status not set", "SetItemStatus", "created acme/api#100 (https://github.com/acme/api/issues/100) but could not set its status to Done: boom", []string{"--status", "Done"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, gh := createApp(t)
			if tc.failing == "SetItemStatus" {
				gh.FailStatusChanges(errors.New("boom"))
			} else {
				gh.FailMutation(tc.failing, errors.New("boom"))
			}

			code, out, errOut := runApp(t, a, append([]string{"issue", "create", "--project", "acme/12", "--repo", "acme/api", "--title", "x"}, tc.args...)...)

			if code == 0 || !strings.Contains(errOut, tc.want) {
				t.Fatalf("exit %d, stderr %q, want failure mentioning %q", code, errOut, tc.want)
			}
			if !strings.Contains(out, "acme/api#100") {
				t.Errorf("stdout = %q, want the created issue still printed", out)
			}
		})
	}
}
