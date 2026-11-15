package cli_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/yersonargotev/moonlink/internal/fake"
)

// subIssuesJSON runs args plus --json against fake.SubIssuesBoard and
// decodes each listed item's key, parent, and subIssues as raw JSON, so a
// null is told apart from a missing key.
func subIssuesJSON(t *testing.T, args ...string) map[string][2]string {
	t.Helper()
	sys, gh := healthyMachine(t)
	gh.SetBoard("github.com", "tok-acme", fake.SubIssuesBoard("alice-acme"))
	code, out, errOut := runApp(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)), append(args, "--json")...)
	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	var items []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &items); err != nil {
		t.Fatalf("stdout is not a JSON array: %v\n%s", err, out)
	}
	got := map[string][2]string{}
	for _, it := range items {
		var key string
		_ = json.Unmarshal(it["key"], &key)
		got[key] = [2]string{compact(it["parent"]), compact(it["subIssues"])}
	}
	return got
}

// compact is raw JSON without insignificant space, or "" when raw is empty.
func compact(raw json.RawMessage) string {
	var b bytes.Buffer
	if json.Compact(&b, raw) != nil {
		return ""
	}
	return b.String()
}

func TestIssueListJSONIncludesParentAndSubIssueProgress(t *testing.T) {
	got := subIssuesJSON(t, "issue", "list", "--project", "acme/12", "--state", "all")

	want := map[string][2]string{
		"acme/web#18": {`null`, `{"completed":1,"total":3}`},
		"acme/api#5":  {`"acme/web#18"`, `null`}, // parent in another repository
		"acme/web#19": {`"acme/web#18"`, `{"completed":1,"total":1}`},
		"acme/web#20": {`"acme/web#19"`, `null`},
		"acme/web#30": {`"acme/design#1"`, `null`}, // parent outside the project
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parent and subIssues by key =\n%v\nwant\n%v", got, want)
	}
}

func TestPRListJSONHasNullParentAndSubIssues(t *testing.T) {
	got := subIssuesJSON(t, "pr", "list", "--project", "acme/12")

	if want := map[string][2]string{"acme/web#21": {`null`, `null`}}; !reflect.DeepEqual(got, want) {
		t.Errorf("parent and subIssues by key = %v, want %v", got, want)
	}
}
