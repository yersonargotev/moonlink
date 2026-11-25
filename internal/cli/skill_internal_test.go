package cli

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/yersonargotev/moonlink/internal/fake"
)

var (
	codeSpan    = regexp.MustCompile("`([^`]+)`")
	commandWord = regexp.MustCompile(`^[a-z]+$`)
)

// guideCommands returns the command path named by each code span of the
// agent guide: a span that starts with `moonlink` or with one of root's
// commands, read up to its first argument or flag.
func guideCommands(root *cobra.Command, guide string) [][]string {
	var paths [][]string
	for _, m := range codeSpan.FindAllStringSubmatch(guide, -1) {
		words := strings.Fields(m[1])
		if words[0] == "moonlink" {
			words = words[1:]
		} else if c, _, err := root.Find(words[:1]); err != nil || c == root {
			continue
		}
		var path []string
		for _, w := range words {
			if !commandWord.MatchString(w) {
				break
			}
			path = append(path, w)
		}
		if len(path) > 0 {
			paths = append(paths, path)
		}
	}
	return paths
}

func TestAgentGuideNamesOnlyExistingCommands(t *testing.T) {
	root := newRootCmd(fake.NewApp(t))
	paths := guideCommands(root, agentGuide)
	if len(paths) < 10 {
		t.Fatalf("found only %d commands in the agent guide; the extraction is broken", len(paths))
	}
	for _, path := range paths {
		// A pass-through command takes the rest as its arguments.
		if c, rest, err := root.Find(path); err != nil || len(rest) > 0 && !c.DisableFlagParsing {
			t.Errorf("the agent guide names `moonlink %s`, which is not a command", strings.Join(path, " "))
		}
	}
}

func TestGuideCommandsReadsCommandSpansOnly(t *testing.T) {
	root := newRootCmd(fake.NewApp(t))
	got := guideCommands(root, "Run `moonlink issue nope <x> --json`, then `issue status`, `--json`, `today`, `no profile`, and `acme/7`.")
	want := [][]string{{"issue", "nope"}, {"issue", "status"}, {"today"}}
	if !slices.EqualFunc(got, want, slices.Equal[[]string]) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
