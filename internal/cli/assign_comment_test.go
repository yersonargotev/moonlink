package cli_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// roadmapApp wires healthyMachine with acme/12 visible to the work
// profile's token (tok-acme).
func roadmapApp(t *testing.T) (*app.App, *fake.GitHub) {
	t.Helper()
	sys, gh := healthyMachine(t)
	gh.SetBoard("github.com", "tok-acme", roadmapBoard())
	return fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)), gh
}

func assigneesOf(t *testing.T, gh *fake.GitHub, repo string, number int) []string {
	t.Helper()
	it, err := gh.Issue(context.Background(), app.Auth{Host: "github.com", Token: "tok-acme"}, repo, number)
	if err != nil {
		t.Fatal(err)
	}
	return it.Assignees
}

func TestIssueAssignAssignsTheOwningProfileUserWithItsToken(t *testing.T) {
	a, gh := roadmapApp(t)

	code, out, errOut := runApp(t, a, "issue", "assign", "acme/web#30")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	if want := "Assigned alice-acme to acme/web#30\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	if got, want := gh.Mutations(), []string{"tok-acme AddAssignee I_3 alice-acme"}; !slices.Equal(got, want) {
		t.Errorf("mutations = %q, want %q", got, want)
	}
	if got := assigneesOf(t, gh, "acme/web", 30); !slices.Equal(got, []string{"alice-acme"}) {
		t.Errorf("assignees = %q, want [alice-acme]", got)
	}
}

func TestIssueAssignWhenAlreadyAssignedIsANoOp(t *testing.T) {
	a, gh := roadmapApp(t)

	code, out, errOut := runApp(t, a, "issue", "assign", "acme/web#18") // assigned to Alice-acme

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	if want := "acme/web#18 is already assigned to alice-acme\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	if got := gh.Mutations(); len(got) != 0 {
		t.Errorf("mutations = %q, want none", got)
	}
}

func TestIssueAssignUserFlagAssignsSomeoneElse(t *testing.T) {
	a, gh := roadmapApp(t)

	code, out, errOut := runApp(t, a, "issue", "assign", "acme/api#5", "--user", "carol")

	if code != 0 || out != "Assigned carol to acme/api#5\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if got := assigneesOf(t, gh, "acme/api", 5); !slices.Equal(got, []string{"bob", "carol"}) {
		t.Errorf("assignees = %q, want [bob carol]", got)
	}
}

func TestIssueAssignAndCommentErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"assign bad ref", []string{"issue", "assign", "acme/web/18"}, "want <owner>/<repo>#<number>"},
		{"assign no profile", []string{"issue", "assign", "globex/web#1"}, `no profile includes "globex"`},
		{"assign not found", []string{"issue", "assign", "acme/web#99"}, "acme/web#99"},
		{"assign missing ref", []string{"issue", "assign"}, "accepts 1 arg"},
		{"comment no body", []string{"issue", "comment", "acme/web#18"}, "--body or --body-file"},
		{"comment blank body", []string{"issue", "comment", "acme/web#18", "--body", "  \n"}, "comment is empty"},
		{"comment both bodies", []string{"issue", "comment", "acme/web#18", "--body", "x", "--body-file", "-"}, "none of the others can be"},
		{"comment not found", []string{"issue", "comment", "acme/web#99", "--body", "x"}, "acme/web#99"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, gh := roadmapApp(t)

			code, _, errOut := runApp(t, a, tc.args...)

			if code == 0 || !strings.Contains(errOut, tc.want) {
				t.Fatalf("exit %d, stderr %q, want failure mentioning %q", code, errOut, tc.want)
			}
			if got := gh.Mutations(); len(got) != 0 {
				t.Errorf("mutations = %q, want none", got)
			}
		})
	}
}

func TestIssueCommentPostsTheBodyWithTheOwningProfileToken(t *testing.T) {
	a, gh := roadmapApp(t)

	code, out, errOut := runApp(t, a, "issue", "comment", "acme/web#18", "--body", "On it")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	if want := "Commented on acme/web#18: https://github.com/acme/web/issues/18#issuecomment-1\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	if got, want := gh.Mutations(), []string{`tok-acme AddComment I_1 "On it"`}; !slices.Equal(got, want) {
		t.Errorf("mutations = %q, want %q", got, want)
	}
}

func TestIssueCommentBodyFileDashReadsStdin(t *testing.T) {
	a, gh := roadmapApp(t)

	code, _, errOut := runAppIn(t, a, "First line\nSecond line\n", "issue", "comment", "acme/web#18", "--body-file", "-")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	if got, want := gh.Mutations(), []string{`tok-acme AddComment I_1 "First line\nSecond line\n"`}; !slices.Equal(got, want) {
		t.Errorf("mutations = %q, want %q", got, want)
	}
}
