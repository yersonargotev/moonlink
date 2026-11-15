package cli_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/fake"
)

// tokenLookups are the `gh auth token` command lines sys ran, in order.
func tokenLookups(sys *fake.System) []string {
	out := []string{}
	for _, c := range sys.Commands() {
		if strings.HasPrefix(c.String(), "gh auth token ") {
			out = append(out, c.String())
		}
	}
	return out
}

// A list without --project loads four projects of two profiles and asks gh
// for each profile's token once.
func TestListWithoutProjectLooksUpEachProfilesTokenOnce(t *testing.T) {
	want := []string{
		"gh auth token -u alice --hostname github.com",
		"gh auth token -u alice-acme --hostname github.com",
	}
	for _, kind := range []string{"issue", "pr"} {
		sys, gh := acrossMachine(t)
		a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

		if code, _, errOut := runApp(t, a, kind, "list"); code != 0 {
			t.Fatalf("%s list: exit code %d, stderr %q", kind, code, errOut)
		}

		if got := tokenLookups(sys); !reflect.DeepEqual(got, want) {
			t.Errorf("%s list token lookups =\n%v\nwant\n%v", kind, got, want)
		}
	}
}

// today loads three pinned projects of two profiles and asks gh for each
// profile's token once, in pin order.
func TestTodayLooksUpEachProfilesTokenOnce(t *testing.T) {
	sys, gh := acrossMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", todayConfig(`  - owner: acme
    number: 3
    title: Platform
`))
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	if code, _, errOut := runApp(t, a, "today"); code != 0 {
		t.Fatalf("today: exit code %d, stderr %q", code, errOut)
	}

	want := []string{
		"gh auth token -u alice-acme --hostname github.com",
		"gh auth token -u alice --hostname github.com",
	}
	if got := tokenLookups(sys); !reflect.DeepEqual(got, want) {
		t.Errorf("today token lookups =\n%v\nwant\n%v", got, want)
	}
}

// issue list never prints a related pull request, so it does not read them,
// with or without --project. pr list prints them, so it reads them for
// every board it loads.
func TestOnlyPRListReadsRelatedPullRequests(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want int // board loads that read the related pull requests
	}{
		{[]string{"issue", "list"}, 0},
		{[]string{"issue", "list", "--project", "acme/12"}, 0},
		{[]string{"issue", "list", "--project", "acme/12", "--state", "all", "--all"}, 0},
		{[]string{"pr", "list"}, 4},
		{[]string{"pr", "list", "--project", "acme/12"}, 1},
	} {
		sys, gh := acrossMachine(t)
		a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

		if code, _, errOut := runApp(t, a, tc.args...); code != 0 {
			t.Fatalf("%v: exit code %d, stderr %q", tc.args, code, errOut)
		}

		if got := gh.RelatedReads(); got != tc.want {
			t.Errorf("%v read the related pull requests of %d boards, want %d", tc.args, got, tc.want)
		}
	}
}

// A token lookup that fails is not retried for the profile's other pinned
// projects. They fail with the same text, which is one warning, as before.
func TestTodayDoesNotRetryAFailedTokenLookup(t *testing.T) {
	sys, gh := acrossMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", todayConfig(`  - owner: acme
    number: 3
    title: Platform
`))
	sys.Respond("gh auth token -u alice-acme --hostname github.com", fake.Response{Err: errors.New("no oauth token found for alice-acme")})
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, _, errOut := runApp(t, a, "today")

	wantErr := "Warning: no oauth token found for alice-acme\n"
	if code != 1 || errOut != wantErr {
		t.Errorf("exit code %d, stderr %q, want 1 and %q", code, errOut, wantErr)
	}
	want := []string{
		"gh auth token -u alice-acme --hostname github.com",
		"gh auth token -u alice --hostname github.com",
	}
	if got := tokenLookups(sys); !reflect.DeepEqual(got, want) {
		t.Errorf("today token lookups =\n%v\nwant\n%v", got, want)
	}
}
