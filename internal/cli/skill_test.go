package cli_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/fake"
)

// skillMachine is a machine with no skill installed. It returns the two
// skill directories: Claude Code's and ~/.agents'.
func skillMachine(t *testing.T) (sys *fake.System, claude, agents string) {
	t.Helper()
	sys = fake.NewSystem(t.TempDir())
	return sys, filepath.Join(sys.Home(), ".claude", "skills", "moonlink-cli"), filepath.Join(sys.Home(), ".agents", "skills", "moonlink-cli")
}

func runSkill(t *testing.T, sys *fake.System, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	return runAppIn(t, fake.NewApp(t, fake.WithSystem(sys)), "", append([]string{"skill"}, args...)...)
}

func skillStates(t *testing.T, sys *fake.System) map[string]string {
	t.Helper()
	code, out, errOut := runSkill(t, sys, "status", "--json")
	if code != 0 {
		t.Fatalf("status exit %d, stderr %q", code, errOut)
	}
	var r struct {
		Destinations []struct{ Agent, Path, State string }
	}
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("status --json: %v\n%s", err, out)
	}
	states := map[string]string{}
	for _, d := range r.Destinations {
		states[d.Path] = d.State
	}
	return states
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

func TestSkillSetupInstallsTheStubForEachAgent(t *testing.T) {
	sys, claude, agents := skillMachine(t)

	code, out, errOut := runSkill(t, sys, "setup")

	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if want := "Installed " + claude + "\nInstalled " + agents + "\n"; out != want {
		t.Fatalf("stdout = %q, want %q", out, want)
	}
	for _, dir := range []string{claude, agents} {
		stub := readFile(t, filepath.Join(dir, "SKILL.md"))
		for _, want := range []string{"name: moonlink-cli\n", "moonlink-stub:", "Run `moonlink skill show`"} {
			if !strings.Contains(stub, want) {
				t.Errorf("%s lacks %q:\n%s", dir, want, stub)
			}
		}
	}
	if got := skillStates(t, sys); got[claude] != "installed" || got[agents] != "installed" {
		t.Fatalf("states = %v, want both installed", got)
	}
}

func TestSkillSetupHonorsClaudeConfigDir(t *testing.T) {
	sys, claude, _ := skillMachine(t)
	custom := filepath.Join(sys.Home(), ".claude-personal")
	sys.SetEnv("CLAUDE_CONFIG_DIR", custom)

	if code, _, errOut := runSkill(t, sys, "setup"); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}

	if !exists(filepath.Join(custom, "skills", "moonlink-cli", "SKILL.md")) {
		t.Fatal("no stub under CLAUDE_CONFIG_DIR")
	}
	if exists(claude) {
		t.Fatal("setup also wrote under ~/.claude")
	}
}

func TestSkillSetupTwiceChangesNothing(t *testing.T) {
	sys, claude, agents := skillMachine(t)
	runSkill(t, sys, "setup")
	first := readFile(t, filepath.Join(claude, "SKILL.md"))

	code, out, errOut := runSkill(t, sys, "setup")

	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if want := "Already installed " + claude + "\nAlready installed " + agents + "\n"; out != want {
		t.Fatalf("stdout = %q, want %q", out, want)
	}
	if got := readFile(t, filepath.Join(claude, "SKILL.md")); got != first {
		t.Fatal("the second setup changed the stub")
	}
}

func TestSkillSetupReplacesAStubFromAnotherVersion(t *testing.T) {
	sys, claude, agents := skillMachine(t)
	runSkill(t, sys, "setup")
	current := readFile(t, filepath.Join(claude, "SKILL.md"))
	old := "---\nname: moonlink-cli\nmetadata:\n  moonlink-stub: \"0\"\n---\nRun `moonlink guide`.\n"
	sys.Seed(t, filepath.Join(claude, "SKILL.md"), old)
	if got := skillStates(t, sys)[claude]; got != "outdated" {
		t.Fatalf("state = %q, want outdated", got)
	}

	code, out, errOut := runSkill(t, sys, "setup")

	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if want := "Updated " + claude + "\nAlready installed " + agents + "\n"; out != want {
		t.Fatalf("stdout = %q, want %q", out, want)
	}
	if got := readFile(t, filepath.Join(claude, "SKILL.md")); got != current {
		t.Fatalf("stub not updated:\n%s", got)
	}
}

func TestSkillSetupRefusesASkillItDidNotInstall(t *testing.T) {
	sys, claude, agents := skillMachine(t)
	foreign := "---\nname: moonlink-cli\n---\nMy own notes.\n"
	sys.Seed(t, filepath.Join(claude, "SKILL.md"), foreign)

	code, out, errOut := runSkill(t, sys, "setup")

	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if !strings.Contains(errOut, "Conflict "+claude) {
		t.Fatalf("stderr = %q, want the conflict", errOut)
	}
	if want := "Installed " + agents + "\n"; out != want {
		t.Fatalf("stdout = %q, want %q", out, want)
	}
	if got := readFile(t, filepath.Join(claude, "SKILL.md")); got != foreign {
		t.Fatalf("setup changed the foreign skill:\n%s", got)
	}
	if got := skillStates(t, sys); got[claude] != "conflict" || got[agents] != "installed" {
		t.Fatalf("states = %v, want conflict and installed", got)
	}
}

func TestSkillSetupRefusesADirectoryWithoutASkillFile(t *testing.T) {
	sys, claude, _ := skillMachine(t)
	sys.Seed(t, filepath.Join(claude, "notes.md"), "mine\n")

	code, _, errOut := runSkill(t, sys, "setup")

	if code != 1 || !strings.Contains(errOut, "Conflict "+claude) {
		t.Fatalf("exit %d, stderr %q, want the conflict", code, errOut)
	}
	if exists(filepath.Join(claude, "SKILL.md")) {
		t.Fatal("setup wrote into a directory it did not create")
	}
}

func TestSkillRemoveDeletesOnlyMoonLinksStub(t *testing.T) {
	sys, claude, agents := skillMachine(t)
	runSkill(t, sys, "setup")
	foreign := "---\nname: moonlink-cli\n---\nMy own notes.\n"
	sys.Seed(t, filepath.Join(agents, "SKILL.md"), foreign)

	code, out, errOut := runSkill(t, sys, "remove")

	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if want := "Removed " + claude + "\nLeft " + agents + ": MoonLink did not install what is there\n"; out != want {
		t.Fatalf("stdout = %q, want %q", out, want)
	}
	if exists(claude) {
		t.Fatal("the stub's directory is still there")
	}
	if got := readFile(t, filepath.Join(agents, "SKILL.md")); got != foreign {
		t.Fatalf("remove changed the foreign skill:\n%s", got)
	}
	if got := skillStates(t, sys); got[claude] != "missing" || got[agents] != "conflict" {
		t.Fatalf("states = %v, want missing and conflict", got)
	}
}

func TestSkillRemoveKeepsFilesTheUserAddedBesideTheStub(t *testing.T) {
	sys, claude, _ := skillMachine(t)
	runSkill(t, sys, "setup")
	sys.Seed(t, filepath.Join(claude, "notes.md"), "mine\n")

	if code, _, errOut := runSkill(t, sys, "remove"); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}

	if exists(filepath.Join(claude, "SKILL.md")) {
		t.Fatal("the stub is still there")
	}
	if got := readFile(t, filepath.Join(claude, "notes.md")); got != "mine\n" {
		t.Fatalf("notes.md = %q", got)
	}
}

func TestSkillRemoveWithNothingInstalled(t *testing.T) {
	sys, claude, agents := skillMachine(t)

	code, out, _ := runSkill(t, sys, "remove")

	if want := "Not installed " + claude + "\nNot installed " + agents + "\n"; code != 0 || out != want {
		t.Fatalf("exit %d, stdout = %q, want %q", code, out, want)
	}
}

func TestSkillStatusTable(t *testing.T) {
	sys, claude, agents := skillMachine(t)
	sys.Seed(t, filepath.Join(agents, "SKILL.md"), "mine\n")

	code, out, _ := runSkill(t, sys, "status")

	want := "claude  missing    " + claude + "\nagents  conflict   " + agents + "\n"
	if code != 0 || out != want {
		t.Fatalf("exit %d, stdout = %q, want %q", code, out, want)
	}
}
