package cli_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/fake"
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
	if !strings.Contains(out, "acme/web#18  Fix login        Done") {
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
