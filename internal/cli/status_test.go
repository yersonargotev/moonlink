package cli_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

func TestIssueStatusSetsTheProjectStatusByNameAsTheOwningProfile(t *testing.T) {
	sys, gh := healthyMachine(t)
	gh.SetBoard("github.com", "tok-acme", roadmapBoard())
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, out, errOut := runApp(t, a, "issue", "status", "acme/web#18", "done", "--project", "acme/12")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	if want := "acme/web#18: In Progress → Done\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	want := []fake.StatusChange{{
		Auth:         app.Auth{Host: "github.com", Token: "tok-acme"},
		StatusChange: app.StatusChange{ProjectID: "PVT_12", ItemID: "PVTI_1", FieldID: "PVTSSF_1", OptionID: "o3"},
	}}
	if got := gh.StatusChanges(); !reflect.DeepEqual(got, want) {
		t.Fatalf("status changes = %+v, want %+v", got, want)
	}

	_, out, _ = runApp(t, a, "issue", "list", "--project", "acme/12")
	if !strings.Contains(out, "acme/web#18  Fix login  Done") {
		t.Errorf("issue list after the change:\n%s", out)
	}
}

func TestIssueStatusErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"unknown status", []string{"acme/web#18", "Shipped"}, `unknown status "Shipped" for acme/12; want one of: Todo, In Progress, Done`},
		{"item not in project", []string{"acme/web#99", "Done"}, "acme/web#99 is not in project acme/12"},
		{"bad item ref", []string{"acme/web", "Done"}, "want <owner>/<repo>#<number>"},
		{"missing project", []string{"acme/web#18", "Done", "--project", ""}, "want <owner>/<number>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sys, gh := healthyMachine(t)
			gh.SetBoard("github.com", "tok-acme", roadmapBoard())
			a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
			args := append([]string{"issue", "status"}, tc.args...)
			if !strings.Contains(strings.Join(tc.args, " "), "--project") {
				args = append(args, "--project", "acme/12")
			}

			code, _, errOut := runApp(t, a, args...)

			if code == 0 || !strings.Contains(errOut, tc.want) {
				t.Fatalf("exit %d, stderr %q, want failure mentioning %q", code, errOut, tc.want)
			}
			if got := gh.StatusChanges(); len(got) != 0 {
				t.Errorf("status changes = %+v, want none", got)
			}
		})
	}
}

func TestIssueStatusReportsAMutationFailure(t *testing.T) {
	sys, gh := healthyMachine(t)
	gh.SetBoard("github.com", "tok-acme", roadmapBoard())
	gh.FailStatusChanges(errors.New("Resource not accessible by integration"))
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, _, errOut := runApp(t, a, "issue", "status", "acme/web#18", "Done", "--project", "acme/12")

	if code == 0 || !strings.Contains(errOut, "Resource not accessible by integration") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
}

func TestPRStatusSetsAPullRequestItemsStatusByName(t *testing.T) {
	a, gh := roadmapApp(t)

	code, out, errOut := runApp(t, a, "pr", "status", "acme/web#22", "DONE", "--project", "acme/12")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	if want := "acme/web#22: In Progress → Done\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	want := []fake.StatusChange{{
		Auth:         app.Auth{Host: "github.com", Token: "tok-acme"},
		StatusChange: app.StatusChange{ProjectID: "PVT_12", ItemID: "PVTI_6", FieldID: "PVTSSF_1", OptionID: "o3"},
	}}
	if got := gh.StatusChanges(); !reflect.DeepEqual(got, want) {
		t.Fatalf("status changes = %+v, want %+v", got, want)
	}

	_, out, _ = runApp(t, a, "pr", "list", "--all", "--project", "acme/12")
	if !strings.Contains(out, "acme/web#22") || !strings.Contains(out, "Done") {
		t.Errorf("pr list after the change:\n%s", out)
	}
}

func TestPRStatusJSONIsTheListedItemWithItsNewStatus(t *testing.T) {
	a, _ := roadmapApp(t)

	code, out, errOut := runApp(t, a, "pr", "status", "acme/web#21", "in progress", "--project", "acme/12", "--json")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	got := decode[map[string]any](t, out)
	if got["key"] != "acme/web#21" || got["kind"] != "pull_request" || got["status"] != "In Progress" || got["project"] != "acme/12" {
		t.Errorf("--json key, kind, status, project = %v, %v, %v, %v; want acme/web#21, pull_request, In Progress, acme/12:\n%s",
			got["key"], got["kind"], got["status"], got["project"], out)
	}
}

func TestStatusErrorsForPullRequests(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"unknown status", []string{"pr", "status", "acme/web#21", "Shipped"}, `unknown status "Shipped" for acme/12; want one of: Todo, In Progress, Done`},
		{"related pull request", []string{"pr", "status", "acme/web#40", "Done"}, "acme/web#40 is a related pull request, not an item of project acme/12, so it has no Status"},
		{"pr status on an issue", []string{"pr", "status", "acme/web#18", "Done"}, "acme/web#18 is an issue, not a pull request: use `moonlink issue status`"},
		{"issue status on a pull request", []string{"issue", "status", "acme/web#21", "Done"}, "acme/web#21 is a pull request, not an issue: use `moonlink pr status`"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sys, gh := healthyMachine(t)
			gh.SetBoard("github.com", "tok-acme", fake.RelatedPullsBoard("alice-acme"))
			a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

			code, out, errOut := runApp(t, a, append(tc.args, "--project", "acme/12")...)

			if code == 0 || out != "" || !strings.Contains(errOut, tc.want) {
				t.Fatalf("exit %d, stdout %q, stderr %q, want failure mentioning %q", code, out, errOut, tc.want)
			}
			if got := gh.StatusChanges(); len(got) != 0 {
				t.Errorf("status changes = %+v, want none", got)
			}
		})
	}
}

func TestStatusHelpNamesTheKindInFull(t *testing.T) {
	for _, tc := range []struct{ group, want string }{
		{"issue", "print the issue with its new Status as JSON"},
		{"pr", "print the pull request with its new Status as JSON"},
	} {
		t.Run(tc.group, func(t *testing.T) {
			a, _ := createApp(t)

			code, out, errOut := runApp(t, a, tc.group, "status", "--help")

			if code != 0 || !strings.Contains(out, tc.want) {
				t.Fatalf("exit %d, stderr %q, stdout %q, want it to mention %q", code, errOut, out, tc.want)
			}
		})
	}
}
