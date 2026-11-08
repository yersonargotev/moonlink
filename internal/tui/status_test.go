package tui_test

import (
	"bytes"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/fake"
)

// startStatus starts the TUI like startBoards, with acme/12 loaded and the
// list focused, and returns the fake GitHub to script and inspect mutations.
func startStatus(t *testing.T, script func(*fake.GitHub)) (*teatest.TestModel, *fake.GitHub) {
	t.Helper()
	sys := fake.NewSystem(t.TempDir())
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", pinnedConfig)
	sys.Respond("gh auth token -u alice --hostname github.com", fake.Response{Stdout: []byte("tok-alice\n")})
	gh := fake.NewGitHub()
	gh.SetBoard("github.com", "tok-alice", roadmapBoard())
	if script != nil {
		script(gh)
	}
	tm := startApp(t, fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)))
	press(tm, "\r\t")
	waitLoaded(t, tm)
	return tm, gh
}

func waitFor(t *testing.T, tm *teatest.TestModel, text string) {
	t.Helper()
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool { return bytes.Contains(b, []byte(text)) },
		teatest.WithDuration(2*time.Second))
}

func TestSOpensAPickerOfTheProjectsStatusOptionsAtTheCurrentOne(t *testing.T) {
	tm, _ := startStatus(t, nil)
	press(tm, "s")
	ctrlCAndGolden(t, tm)
}

func TestChoosingAStatusUpdatesTheProjectItemAndTheList(t *testing.T) {
	tm, gh := startStatus(t, nil)
	press(tm, "sj\r")
	waitFor(t, tm, "Set acme/web#18 to Done")

	want := []fake.StatusChange{{
		Auth:         app.Auth{Host: "github.com", Token: "tok-alice"},
		StatusChange: app.StatusChange{ProjectID: "PVT_12", ItemID: "PVTI_1", FieldID: "PVTSSF_1", OptionID: "o3"},
	}}
	if got := gh.StatusChanges(); !reflect.DeepEqual(got, want) {
		t.Fatalf("status changes = %+v, want %+v", got, want)
	}
	quitAndGolden(t, tm)
}

func TestTheListShowsTheNewStatusBeforeGitHubAnswers(t *testing.T) {
	var release func()
	tm, _ := startStatus(t, func(gh *fake.GitHub) { release = gh.HoldStatusChanges() })
	press(tm, "sj\r")
	waitFor(t, tm, "Setting acme/web#18 to Done")
	defer release()
	ctrlCAndGolden(t, tm)
}

func TestAFailedStatusChangeRevertsAndShowsTheError(t *testing.T) {
	tm, _ := startStatus(t, func(gh *fake.GitHub) {
		gh.FailStatusChanges(errors.New("Resource not accessible by integration"))
	})
	press(tm, "skk\r")
	waitFor(t, tm, "not accessible")
	quitAndGolden(t, tm)
}

func TestEscClosesTheStatusPickerWithoutChanges(t *testing.T) {
	tm, gh := startStatus(t, nil)
	press(tm, "sj\x1b")
	quitAndGolden(t, tm)
	if got := gh.StatusChanges(); len(got) != 0 {
		t.Errorf("status changes = %+v, want none", got)
	}
}
