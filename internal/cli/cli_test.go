package cli_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/cli"
	"github.com/yersonargotev/moonlink/internal/fake"
)

func run(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	code = cli.Run(context.Background(), fake.NewApp(t), args, strings.NewReader(""), &out, &errb)
	return code, out.String(), errb.String()
}

func TestVersionPrintsVersionString(t *testing.T) {
	code, out, errOut := run(t, "version")
	if code != 0 {
		t.Fatalf("exit code %d, stderr: %q", code, errOut)
	}
	if out != "moonlink dev\n" {
		t.Fatalf("stdout = %q, want %q", out, "moonlink dev\n")
	}
}

func TestVersionFlagPrintsWhatVersionPrints(t *testing.T) {
	code, want, errOut := run(t, "version")
	if code != 0 {
		t.Fatalf("moonlink version: exit code %d, stderr: %q", code, errOut)
	}
	code, got, errOut := run(t, "--version")
	if code != 0 {
		t.Fatalf("moonlink --version: exit code %d, stderr: %q", code, errOut)
	}
	if got != want {
		t.Fatalf("moonlink --version = %q, want %q (what moonlink version prints)", got, want)
	}
}

func TestUnknownCommandExitsNonZero(t *testing.T) {
	code, _, errOut := run(t, "nope")
	if code == 0 {
		t.Fatal("exit code 0, want non-zero")
	}
	if !strings.Contains(errOut, `unknown command "nope"`) {
		t.Fatalf("stderr = %q, want unknown command message", errOut)
	}
}

// The guide describes the labels field of the lists and view.
func TestAgentGuideDescribesLabels(t *testing.T) {
	_, out, _ := run(t, "skill", "show")
	reads, _, _ := strings.Cut(out[strings.Index(out, "## Reads"):], "\n## Writes")
	for _, want := range []string{"`labels`", "in GitHub's order", "`[]` when it has none"} {
		if !strings.Contains(reads, want) {
			t.Errorf("Reads does not say %q", want)
		}
	}
}

// The guide describes the checks and conflict fields of pr list, today,
// and view.
func TestAgentGuideDescribesChecksAndConflict(t *testing.T) {
	_, out, _ := run(t, "skill", "show")
	reads, _, _ := strings.Cut(out[strings.Index(out, "## Reads"):], "\n## Writes")
	for _, want := range []string{"`checks`", "`conflict`", "`passing`", "`failing`", "`pending`", "`today --json`",
		"open pull requests", "`UNKNOWN`"} {
		if !strings.Contains(reads, want) {
			t.Errorf("Reads does not say %q", want)
		}
	}
}

func TestSkillShowPrintsTheAgentGuide(t *testing.T) {
	code, out, errOut := run(t, "skill", "show")
	if code != 0 {
		t.Fatalf("exit code %d, stderr: %q", code, errOut)
	}
	if !strings.HasPrefix(out, "# MoonLink agent guide\n") {
		t.Fatalf("stdout does not start with the guide title: %q", out[:min(len(out), 80)])
	}
	if errOut != "" {
		t.Fatalf("stderr = %q, want empty", errOut)
	}
}

// The guide's Start here tells agents to decide from apiOk, not the exit
// status, and to leave doctor's fixes to the person.
func TestAgentGuideTellsAgentsToReadAPIOKAndLeaveDoctorFixesToThePerson(t *testing.T) {
	_, out, _ := run(t, "skill", "show")
	start, _, _ := strings.Cut(out[strings.Index(out, "## Start here"):], "\n## References")
	for _, want := range []string{
		"Read `apiOk`",
		"not the exit status",
		"`area` `git`",
		"for the person to run: show them, never run them",
		"`gh auth switch`",
	} {
		if !strings.Contains(start, want) {
			t.Errorf("Start here does not say %q:\n%s", want, start)
		}
	}
	if strings.Contains(start, "read which check it was") {
		t.Errorf("Start here still asks the agent to judge each failing check:\n%s", start)
	}
}
