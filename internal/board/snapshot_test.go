package board_test

import (
	"context"
	"testing"

	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// Refresh reads the pinned repositories for Everything, and leaves them
// out for Today.
func TestRefreshReadsPinnedRepositoriesOnlyForEverything(t *testing.T) {
	sys := fake.NewSystem(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", `profiles:
  - name: work
    user: alice
    organizations: [acme]
pinned:
  - owner: acme
    number: 12
pinned_repos:
  - owner: acme
    name: api
`)
	sys.Respond("gh auth token -u alice --hostname github.com", fake.Response{Stdout: []byte("tok-alice\n")})
	gh := fake.NewGitHub()
	gh.SetBoard("github.com", "tok-alice", fake.RoadmapBoard("alice"))
	gh.SetRepoItems("github.com", "tok-alice", "acme/api")
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
	cfg, err := config.Load(sys)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		sources board.Sources
		repos   int
	}{{board.Everything, 1}, {board.ForToday, 0}} {
		s, failed := board.Refresh(context.Background(), a, cfg, board.Snapshot{}, tc.sources)
		if failed != nil {
			t.Fatalf("sources %d: failed %v", tc.sources, failed)
		}
		if len(s.Boards) != 1 || len(s.Repos) != tc.repos {
			t.Errorf("sources %d: %d boards and %d repositories, want 1 and %d", tc.sources, len(s.Boards), len(s.Repos), tc.repos)
		}
	}
}
