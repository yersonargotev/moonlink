package cli_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// checksApp serves fake.ChecksBoard as acme/12 for alice-acme, pinned
// with alice-labs/1 for today.
func checksApp(t *testing.T) *app.App {
	t.Helper()
	sys, gh := healthyMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", todayConfig(""))
	gh.SetBoard("github.com", "tok-acme", fake.ChecksBoard("alice-acme"))
	gh.SetBoard("github.com", "tok-alice", sideBoard())
	return fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
}

// checksOf is an item's checks and conflict as the JSON has them.
type checksOf struct {
	Checks   any
	Conflict any
}

// pr list and issue list --json carry each item's checks (passing,
// failing, pending, or "") and conflict, apart: a pull request with a
// Conflict keeps its checks. Merged and closed pull requests, and issues,
// have "" and false.
func TestListJSONCarriesChecksAndConflict(t *testing.T) {
	for _, tc := range []struct {
		cmd  string
		want map[string]checksOf
	}{
		{"pr", map[string]checksOf{
			"acme/web#21": {"failing", false}, "acme/web#22": {"passing", true}, "acme/web#23": {"passing", false},
			"acme/web#40": {"pending", false}, "acme/api#19": {"", false}, "acme/api#7": {"", false}, "acme/api#41": {"", false}}},
		{"issue", map[string]checksOf{
			"acme/web#18": {"", false}, "acme/api#5": {"", false}, "acme/web#30": {"", false}, "acme/api#2": {"", false}}},
	} {
		t.Run(tc.cmd, func(t *testing.T) {
			got := map[string]checksOf{}
			for _, it := range itemsJSONAs[rawItem](t, checksApp(t), tc.cmd, "list", "--project", "acme/12", "--all", "--state", "all") {
				got[it["key"].(string)] = checksOf{it["checks"], it["conflict"]}
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("checks and conflict = %v, want %v", got, tc.want)
			}
		})
	}
}

// The pr list text table keeps its columns: no checks.
func TestPRListTableShowsNoChecks(t *testing.T) {
	code, out, errOut := runApp(t, checksApp(t), "pr", "list", "--project", "acme/12", "--all", "--state", "all")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	for _, word := range []string{"failing", "passing", "pending", "conflict", "CHECKS"} {
		if strings.Contains(out, word) {
			t.Errorf("pr list table shows %q:\n%s", word, out)
		}
	}
}

// today --json carries checks and conflict on every item: a pull
// request's, and "" and false for an issue.
func TestTodayJSONCarriesChecksAndConflict(t *testing.T) {
	code, out, errOut := runApp(t, checksApp(t), "today", "--json")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	var got struct {
		Groups []struct {
			Items []map[string]any
		}
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, out)
	}
	byKey := map[string]checksOf{}
	for _, g := range got.Groups {
		for _, it := range g.Items {
			byKey[it["key"].(string)] = checksOf{it["checks"], it["conflict"]}
		}
	}
	for key, want := range map[string]checksOf{
		"acme/web#21": {"failing", false}, "acme/web#22": {"passing", true}, "acme/web#18": {"", false},
	} {
		if byKey[key] != want {
			t.Errorf("%s: checks and conflict = %v, want %v\n%s", key, byKey[key], want, out)
		}
	}
}

// The today text table keeps its columns: no checks.
func TestTodayTableShowsNoChecks(t *testing.T) {
	code, out, errOut := runApp(t, checksApp(t), "today")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, "acme/web#21") || strings.Contains(out, "failing") || strings.Contains(out, "conflict") {
		t.Errorf("today table shows checks, or lacks acme/web#21:\n%s", out)
	}
}

// view carries an open pull request's Checks and Conflict: in --json as
// checks and conflict, and in the text as Checks and Conflict lines under
// the URL. A merged pull request and an issue have "" and false, and no
// such lines.
func TestViewCarriesChecksAndConflictOfAnOpenPullRequest(t *testing.T) {
	for _, tc := range []struct {
		name, cmd string
		conv      app.Conversation
		want      checksOf
		lines     string // after the URL line
	}{
		{"Open", "pr", app.Conversation{Kind: app.KindPullRequest, State: app.StateOpen, Checks: app.ChecksFailing},
			checksOf{"failing", false}, "Checks: failing\nConflict: no\n"},
		{"DraftWithAConflict", "pr", app.Conversation{Kind: app.KindPullRequest, State: app.StateOpen, Draft: true, Conflict: true},
			checksOf{"", true}, "Checks: —\nConflict: yes\n"},
		{"Merged", "pr", app.Conversation{Kind: app.KindPullRequest, State: app.StateMerged}, checksOf{"", false}, "\n"},
		{"Issue", "issue", app.Conversation{Kind: app.KindIssue, State: app.StateOpen}, checksOf{"", false}, "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conv := tc.conv
			conv.Title, conv.URL = "Fix login", "https://github.com/acme/web/pull/21"
			sys, gh := healthyMachine(t)
			gh.SetConversation("github.com", "tok-acme", "acme/web", 21, conv)
			a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

			code, out, errOut := runApp(t, a, tc.cmd, "view", "acme/web#21", "--json")
			if code != 0 {
				t.Fatalf("--json: exit %d, stderr %q", code, errOut)
			}
			var got map[string]any
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			if g := (checksOf{got["checks"], got["conflict"]}); g != tc.want {
				t.Errorf("--json checks and conflict = %v, want %v", g, tc.want)
			}

			code, out, errOut = runApp(t, a, tc.cmd, "view", "acme/web#21")
			if code != 0 {
				t.Fatalf("text: exit %d, stderr %q", code, errOut)
			}
			if want := "acme/web#21 Fix login\nhttps://github.com/acme/web/pull/21\n" + tc.lines; !strings.HasPrefix(out, want) {
				t.Errorf("stdout =\n%q\nwant it to start\n%q", out, want)
			}
		})
	}
}
