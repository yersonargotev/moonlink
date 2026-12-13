package cli_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// labelsApp serves fake.LabelsBoard as acme/12 for alice-acme, with the
// conversations of acme/web#18 and acme/web#21.
func labelsApp(t *testing.T) *app.App {
	t.Helper()
	sys, gh := healthyMachine(t)
	gh.SetBoard("github.com", "tok-acme", fake.LabelsBoard("alice-acme"))
	gh.SetConversation("github.com", "tok-acme", "acme/web", 18, fake.IssueConversation())
	gh.SetConversation("github.com", "tok-acme", "acme/web", 21, fake.PullRequestConversation())
	return fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
}

// issue list and pr list --json carry each item's Label names, in GitHub's
// order, related pull requests included; an empty array when none.
func TestListJSONCarriesLabelNames(t *testing.T) {
	for _, tc := range []struct {
		cmd  string
		want map[string]any
	}{
		{"issue", map[string]any{"acme/web#18": []any{"bug", "good first issue"}, "acme/api#5": []any{},
			"acme/web#30": []any{}, "acme/api#2": []any{}}},
		{"pr", map[string]any{"acme/web#21": []any{"bug"}, "acme/web#22": []any{}, "acme/api#19": []any{},
			"acme/api#7": []any{}, "acme/web#23": []any{}, "acme/web#40": []any{"security"}, "acme/api#41": []any{}}},
	} {
		t.Run(tc.cmd, func(t *testing.T) {
			got := map[string]any{}
			for _, it := range itemsJSONAs[rawItem](t, labelsApp(t), tc.cmd, "list", "--project", "acme/12", "--all", "--state", "all") {
				got[it["key"].(string)] = it["labels"]
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("labels = %v, want %v", got, tc.want)
			}
		})
	}
}

// The text tables keep their columns: no Labels.
func TestListTablesShowNoLabels(t *testing.T) {
	for _, cmd := range []string{"issue", "pr"} {
		code, out, errOut := runApp(t, labelsApp(t), cmd, "list", "--project", "acme/12", "--all")
		if code != 0 {
			t.Fatalf("%s list: exit %d, stderr %q", cmd, code, errOut)
		}
		if strings.Contains(out, "bug") || strings.Contains(out, "security") {
			t.Errorf("%s list table shows Labels:\n%s", cmd, out)
		}
	}
}

// view --json carries the item's Label names; an empty array when none.
func TestViewJSONCarriesLabelNames(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"issue", "view", "acme/web#18", "--json"}, []string{"bug", "good first issue"}},
		{[]string{"pr", "view", "acme/web#21", "--json"}, []string{"bug"}},
	} {
		code, out, errOut := runApp(t, labelsApp(t), tc.args...)
		if code != 0 {
			t.Fatalf("%v: exit %d, stderr %q", tc.args, code, errOut)
		}
		var got struct{ Labels []string }
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("%v: %v\n%s", tc.args, err, out)
		}
		if !reflect.DeepEqual(got.Labels, tc.want) {
			t.Errorf("%v labels = %v, want %v", tc.args, got.Labels, tc.want)
		}
	}
	sys, gh := healthyMachine(t)
	gh.SetConversation("github.com", "tok-acme", "acme/web", 30, app.Conversation{Kind: app.KindIssue, Title: "Dark mode"})
	code, out, _ := runApp(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)), "issue", "view", "acme/web#30", "--json")
	if code != 0 || !strings.Contains(out, `"labels": []`) {
		t.Errorf("an item without Labels: exit %d, want \"labels\": []:\n%s", code, out)
	}
}

// view's text header has no Labels line for an item without Labels (with
// Labels, see TestIssueViewOffATerminalPrintsPlainText).
func TestViewTextHeaderHasNoLabelsLineWithoutLabels(t *testing.T) {
	sys, gh := healthyMachine(t)
	gh.SetConversation("github.com", "tok-acme", "acme/web", 30, app.Conversation{Kind: app.KindIssue, Title: "Dark mode",
		URL: "https://github.com/acme/web/issues/30"})
	code, out, errOut := runApp(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)), "issue", "view", "acme/web#30")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if want := "acme/web#30 Dark mode\nhttps://github.com/acme/web/issues/30\n\n"; !strings.HasPrefix(out, want) {
		t.Errorf("stdout =\n%q\nwant it to start\n%q", out, want)
	}
}
