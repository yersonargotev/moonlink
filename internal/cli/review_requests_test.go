package cli_test

import (
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// reviewApp serves fake.ReviewRequestsBoard as acme/12 for alice-acme,
// pinned so Today reads it.
func reviewApp(t *testing.T) *app.App {
	t.Helper()
	sys, gh := healthyMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", twoProfilesConfig+"pinned:\n  - owner: acme\n    number: 12\n    title: Roadmap\n")
	gh.SetBoard("github.com", "tok-acme", fake.ReviewRequestsBoard("alice-acme"))
	return fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
}

// rawItem is a listed item with every key as printed.
type rawItem = map[string]any

// A pull request someone else wrote is the user's when it has a review
// request for them (logins compared without regard to case), draft or not,
// in the project or related; a request for someone else does not make it
// theirs, and neither does a request nobody answered on a pull request that
// is no longer open (acme/api#54).
func TestPRListMineIncludesPullRequestsWithAReviewRequestForTheUser(t *testing.T) {
	got := map[string]any{}
	var keys []string
	for _, it := range itemsJSONAs[rawItem](t, reviewApp(t), "pr", "list", "--project", "acme/12", "--state", "all") {
		keys = append(keys, it["key"].(string))
		got[it["key"].(string)] = it["reviewRequests"]
	}

	if want := []string{"acme/web#21", "acme/web#22", "acme/api#19", "acme/web#50", "acme/web#51", "acme/web#53"}; !reflect.DeepEqual(keys, want) {
		t.Fatalf("keys = %v, want %v", keys, want)
	}
	want := map[string]any{
		"acme/web#21": []any{}, "acme/web#22": []any{}, "acme/api#19": []any{},
		"acme/web#50": []any{"Alice-acme", "carol"}, "acme/web#51": []any{"alice-acme"}, "acme/web#53": []any{"alice-acme"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("reviewRequests = %v, want %v", got, want)
	}
}

// Every item of the list schema carries reviewRequests, an empty array for
// issues and for pull requests with none, so the key is never missing or
// null. `issue status --json` and `issue create --json` share the schema.
func TestReviewRequestsIsAlwaysPresentInTheItemSchema(t *testing.T) {
	check := func(args []string, items ...rawItem) {
		t.Helper()
		if len(items) == 0 {
			t.Errorf("%v printed no items", args)
		}
		for _, it := range items {
			logins, ok := it["reviewRequests"].([]any)
			if !ok {
				t.Errorf("%v: %v has reviewRequests %#v, want an array", args, it["key"], it["reviewRequests"])
			}
			if it["kind"] == "issue" && len(logins) != 0 {
				t.Errorf("%v: issue %v has reviewRequests %v", args, it["key"], logins)
			}
		}
	}
	for _, args := range [][]string{
		{"issue", "list", "--project", "acme/12", "--all", "--state", "all"},
		{"pr", "list", "--project", "acme/12", "--all", "--state", "all"},
	} {
		check(args, itemsJSONAs[rawItem](t, reviewApp(t), args...)...)
	}
	for _, args := range [][]string{ // these print the one item they wrote
		{"issue", "status", "acme/web#18", "Done", "--project", "acme/12", "--json"},
		{"issue", "create", "--project", "acme/12", "--repo", "acme/web", "--title", "Audit sessions", "--json"},
	} {
		code, out, errOut := runApp(t, reviewApp(t), args...)
		if code != 0 {
			t.Fatalf("%v: exit code %d, stderr %q", args, code, errOut)
		}
		check(args, decode[rawItem](t, out))
	}
}

// The REVIEW column reads "requested" when a review request is for the
// profile's user, and the review decision otherwise; reviewDecision in
// JSON is unchanged.
func TestPRListTableMarksReviewRequestsForTheUser(t *testing.T) {
	code, out, errOut := runApp(t, reviewApp(t), "pr", "list", "--project", "acme/12", "--all", "--state", "all")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	review := map[string]string{} // key → its REVIEW cell
	for _, line := range strings.Split(strings.TrimSpace(out), "\n")[1:] {
		cells := regexp.MustCompile(` {2,}`).Split(line, -1)
		review[cells[0]] = cells[3]
	}
	want := map[string]string{
		"acme/web#21": "-", "acme/web#22": "-", "acme/api#19": "approved", "acme/api#7": "-", "acme/web#23": "changes",
		"acme/web#50": "requested", "acme/web#51": "requested", "acme/api#52": "review", "acme/web#53": "requested",
		"acme/api#54": "approved", // merged: its unanswered review request no longer reads "requested"
	}
	if !reflect.DeepEqual(review, want) {
		t.Errorf("REVIEW column = %v, want %v\n%s", review, want, out)
	}
	for _, it := range itemsJSONAs[rawItem](t, reviewApp(t), "pr", "list", "--project", "acme/12", "--state", "all") {
		if it["key"] == "acme/web#50" && it["reviewDecision"] != "REVIEW_REQUIRED" {
			t.Errorf("acme/web#50 reviewDecision = %v, want REVIEW_REQUIRED", it["reviewDecision"])
		}
	}
}

// Today holds the open pull requests with a review request for the user in
// the group their project Status maps to, marked "requested".
func TestTodayMarksPullRequestsWithAReviewRequestForTheUser(t *testing.T) {
	a := reviewApp(t)

	got := groupKeys(runToday(t, a))

	want := []string{
		"in_progress 3: acme/web#18 In Progress, acme/web#22 In Progress, acme/web#50 requested",
		"up_next 1: acme/web#51 requested",
		"done 0: ",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("groups =\n%v\nwant\n%v", got, want)
	}
	_, table, _ := runApp(t, a, "today")
	for _, row := range []string{"acme/web#50  Rotate session keys  work  acme/12  requested", "acme/web#51  Passkey prototype    work  acme/12  requested"} {
		if !strings.Contains(table, row) {
			t.Errorf("today table lacks %q:\n%s", row, table)
		}
	}
}
