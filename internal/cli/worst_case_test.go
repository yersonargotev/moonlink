package cli_test

import (
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// worstCaseClean is fake.WorstCaseTitle as text output draws it.
const worstCaseClean = "Tab here [31mred[0m bell rloab 👩\u200d💻 🇨🇴 ❤\ufe0f 日本語 e\u0301"

// worstCaseApp serves todayBoard and sideBoard with the first item's title
// replaced by fake.WorstCaseTitle.
func worstCaseApp(t *testing.T) *app.App {
	t.Helper()
	sys, gh := healthyMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", todayConfig(""))
	b := todayBoard()
	b.Items[0].Title = fake.WorstCaseTitle
	gh.SetBoard("github.com", "tok-acme", b)
	gh.SetBoard("github.com", "tok-alice", sideBoard())
	return fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
}

// requireClean fails unless out shows the sanitized title and no control
// or bidi character of the original.
func requireClean(t *testing.T, out string) {
	t.Helper()
	if !strings.Contains(out, worstCaseClean) {
		t.Errorf("output lacks the sanitized title %q:\n%s", worstCaseClean, out)
	}
	if i := strings.IndexAny(out, "\x1b\a\t\u202e"); i >= 0 {
		t.Errorf("output keeps a control character at byte %d: %q", i, out)
	}
}

func TestIssueListTextShowsTheSanitizedTitle(t *testing.T) {
	code, out, errOut := runApp(t, worstCaseApp(t), "issue", "list", "--project", "acme/12")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	requireClean(t, out)
}

func TestTodayTextShowsTheSanitizedTitle(t *testing.T) {
	code, out, errOut := runApp(t, worstCaseApp(t), "today")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	requireClean(t, out)
}

func TestJSONKeepsTheOriginalTitle(t *testing.T) {
	a := worstCaseApp(t)
	if got := runToday(t, a).Groups[0].Items[0].Title; got != fake.WorstCaseTitle {
		t.Errorf("today --json title = %q, want %q", got, fake.WorstCaseTitle)
	}
	for _, it := range itemsJSON(t, a, "issue", "list", "--project", "acme/12") {
		if it.Number == 18 && it.Title != fake.WorstCaseTitle {
			t.Errorf("issue list --json title = %q, want %q", it.Title, fake.WorstCaseTitle)
		}
	}
}
