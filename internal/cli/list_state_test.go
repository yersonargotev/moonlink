package cli_test

import (
	"reflect"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// relatedApp is the work profile's acme/12 with related pull requests: one
// open and the user's, one merged and someone else's.
func relatedApp(t *testing.T) *app.App {
	t.Helper()
	sys, gh := healthyMachine(t)
	gh.SetBoard("github.com", "tok-acme", fake.RelatedPullsBoard("alice-acme"))
	return fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
}

func keys(items []listedItem) []string {
	out := []string{}
	for _, it := range items {
		out = append(out, it.Key)
	}
	return out
}

func TestListsShowOnlyOpenItemsByDefault(t *testing.T) {
	a := relatedApp(t)
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"issue", "list"}, []string{"acme/web#18"}},
		{[]string{"pr", "list"}, []string{"acme/web#21", "acme/web#22", "acme/web#40"}},
	} {
		if got := keys(itemsJSON(t, a, append(tc.args, "--project", "acme/12")...)); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%v = %v, want %v", tc.args, got, tc.want)
		}
	}
}

func TestListTablesFollowTheState(t *testing.T) {
	a := relatedApp(t)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"pr", "list", "--project", "acme/12"}, "" +
			"KEY          TITLE               STATE  REVIEW  STATUS\n" +
			"acme/web#21  Fix login redirect  open   -       -\n" +
			"acme/web#22  Dark mode toggle    draft  -       In Progress\n" +
			"acme/web#40  Fix login cookie    open   review  -\n"},
		{[]string{"pr", "list", "--project", "acme/12", "--state", "closed", "--all"}, "" +
			"KEY          TITLE                 STATE   REVIEW    STATUS\n" +
			"acme/api#19  Cache search results  merged  approved  Done\n" +
			"acme/api#7   Bump deps             closed  -         -\n" +
			"acme/api#41  Audit log writer      merged  -         -\n"},
		{[]string{"issue", "list", "--project", "acme/12", "--state", "closed"}, "" +
			"KEY         TITLE            STATUS\n" +
			"acme/api#2  Login audit log  Done\n"},
	} {
		if code, out, errOut := runApp(t, a, tc.args...); code != 0 || out != tc.want {
			t.Errorf("%v: exit %d, stderr %q, stdout =\n%s\nwant\n%s", tc.args, code, errOut, out, tc.want)
		}
	}
}

// A typo in --state fails instead of printing an empty list.
func TestListRejectsAnUnknownState(t *testing.T) {
	a := relatedApp(t)
	for _, args := range [][]string{
		{"issue", "list", "--state", "merged", "--project", "acme/12", "--json"},
		{"pr", "list", "--state", "merged"},
		{"issue", "list", "--state", ""},
	} {
		code, out, errOut := runApp(t, a, args...)

		if want := "Error: --state \"" + args[3] + "\": want one of: open, closed, all\n"; code != 1 || out != "" || errOut != want {
			t.Errorf("%v: exit %d, stdout %q, stderr %q; want 1, nothing, and %q", args, code, out, errOut, want)
		}
	}
}

// --state and --all are independent: each of the six combinations selects
// what its two flags say. closed covers merged pull requests, and related
// pull requests follow the state like project items.
func TestListStateCombinesWithScope(t *testing.T) {
	a := relatedApp(t)
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"issue", "list", "--state", "open"}, []string{"acme/web#18"}},
		{[]string{"issue", "list", "--state", "open", "--all"}, []string{"acme/web#18", "acme/api#5", "acme/web#30"}},
		{[]string{"issue", "list", "--state", "closed"}, []string{"acme/api#2"}},
		{[]string{"issue", "list", "--state", "closed", "--all"}, []string{"acme/api#2"}},
		{[]string{"issue", "list", "--state", "all"}, []string{"acme/web#18", "acme/api#2"}},
		{[]string{"issue", "list", "--state", "all", "--all"}, []string{"acme/web#18", "acme/api#5", "acme/web#30", "acme/api#2"}},
		{[]string{"pr", "list", "--state", "open"}, []string{"acme/web#21", "acme/web#22", "acme/web#40"}},
		{[]string{"pr", "list", "--state", "open", "--all"}, []string{"acme/web#21", "acme/web#22", "acme/web#23", "acme/web#40"}},
		{[]string{"pr", "list", "--state", "closed"}, []string{"acme/api#19"}},
		{[]string{"pr", "list", "--state", "closed", "--all"}, []string{"acme/api#19", "acme/api#7", "acme/api#41"}},
		{[]string{"pr", "list", "--state", "all"}, []string{"acme/web#21", "acme/web#22", "acme/api#19", "acme/web#40"}},
		{[]string{"pr", "list", "--state", "all", "--all"}, []string{
			"acme/web#21", "acme/web#22", "acme/api#19", "acme/api#7", "acme/web#23", "acme/web#40", "acme/api#41"}},
	} {
		if got := keys(itemsJSON(t, a, append(tc.args, "--project", "acme/12")...)); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%v = %v, want %v", tc.args, got, tc.want)
		}
	}
}
