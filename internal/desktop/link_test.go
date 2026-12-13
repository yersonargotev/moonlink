package desktop_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/desktop"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// linking is a loaded service whose acme/12 has acme/web linked, with
// acme's repositories scripted for the work profile.
func linking(t *testing.T) (*desktop.Service, *fake.GitHub) {
	t.Helper()
	a, _, gh := healthyMachine(t)
	b := fake.RoadmapBoard("alice-acme")
	b.Linked = []string{"acme/web"}
	gh.SetBoard("github.com", "tok-acme", b)
	gh.SetRepositories("github.com", "tok-acme", "acme", "acme/api", "acme/docs", "acme/web")
	s := desktop.New(a)
	if _, err := s.Sidebar(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s, gh
}

// creatable is where the new issue form of acme/12 can create an issue:
// its linked repositories and those of its items.
func creatable(t *testing.T, s *desktop.Service) []string {
	t.Helper()
	list, err := s.Issues(context.Background(), project("acme/12"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	return list.Repositories
}

func TestRepositoriesListsTheLinkedOnesFirstThenTheOwnersOthers(t *testing.T) {
	s, _ := linking(t)

	got, err := s.Repositories(context.Background(), "acme/12")
	if err != nil {
		t.Fatal(err)
	}

	want := []desktop.LinkRepo{{Repo: "acme/web", Linked: true}, {Repo: "acme/api"}, {Repo: "acme/docs"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Repositories = %+v, want %+v", got, want)
	}
}

func TestLinkShowsAtOnceAndLinksAsTheOwningProfile(t *testing.T) {
	s, gh := linking(t)
	release := gh.HoldMutation("LinkRepo")
	done := make(chan string, 1)
	go func() {
		msg, err := s.Link(context.Background(), "acme/12", "acme/docs", true)
		if err != nil {
			t.Error(err)
		}
		done <- msg
	}()

	waitFor(t, "the pending link", func() bool { return slices.Contains(creatable(t, s), "acme/docs") })
	release()

	if msg := <-done; msg != "Linked acme/docs to acme/12" {
		t.Errorf("outcome = %q", msg)
	}
	if got := gh.Mutations(); !slices.Equal(got, []string{"tok-acme LinkRepo PVT_12 acme/docs"}) {
		t.Errorf("mutations = %v", got)
	}
	repos, err := s.Repositories(context.Background(), "acme/12")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(repos, desktop.LinkRepo{Repo: "acme/docs", Linked: true}) {
		t.Errorf("Repositories = %+v, want acme/docs linked", repos)
	}
}

func TestUnlinkUnlinksAndAFailureIsReportedAndRolledBack(t *testing.T) {
	s, gh := linking(t)

	if msg, err := s.Link(context.Background(), "acme/12", "acme/web", false); err != nil || msg != "Unlinked acme/web from acme/12" {
		t.Errorf("unlink = %q, %v", msg, err)
	}
	if got := gh.Mutations(); !slices.Equal(got, []string{"tok-acme UnlinkRepo PVT_12 acme/web"}) {
		t.Errorf("mutations = %v", got)
	}

	gh.FailMutation("LinkRepo", errors.New("forbidden"))
	_, err := s.Link(context.Background(), "acme/12", "acme/web", true)
	if err == nil || !strings.HasPrefix(err.Error(), "could not link acme/web to acme/12: ") || !strings.Contains(err.Error(), "forbidden") {
		t.Errorf("err = %v, want one naming the repository, the project, and GitHub's error", err)
	}
	repos, err := s.Repositories(context.Background(), "acme/12")
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(repos, desktop.LinkRepo{Repo: "acme/web", Linked: true}) {
		t.Errorf("Repositories = %+v, want acme/web unlinked again", repos)
	}
}
