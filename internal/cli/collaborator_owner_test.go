package cli_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// storefront is vtex-sites/exito.store#7, an issue of an owner the work
// profile's account is only a collaborator of (collaboratorConfig).
var storefront = app.Item{ContentID: "I_77", Kind: app.KindIssue, Repo: "vtex-sites/exito.store", Number: 7, Title: "Broken checkout",
	URL: "https://github.com/vtex-sites/exito.store/issues/7", State: app.StateOpen, Author: "bob"}

// collaboratorApp is healthyMachine with collaboratorConfig, where the work
// profile's token reads storefront.
func collaboratorApp(t *testing.T) (*app.App, *fake.System, *fake.GitHub) {
	t.Helper()
	sys, gh := healthyMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", collaboratorConfig)
	gh.SetIssue("github.com", "tok-acme", storefront)
	return fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh)), sys, gh
}

// Item commands on a collaborator owner's repository run as its profile,
// with no --profile and no pin.
func TestItemCommandsOnACollaboratorOwnerRunAsItsProfile(t *testing.T) {
	a, _, gh := collaboratorApp(t)

	runOK(t, a, "issue", "assign", "vtex-sites/exito.store#7")
	runOK(t, a, "issue", "comment", "vtex-sites/exito.store#7", "--body", "On it")

	want := []string{"tok-acme AddAssignee I_77 alice-acme", `tok-acme AddComment I_77 "On it"`}
	if got := gh.Mutations(); !slices.Equal(got, want) {
		t.Errorf("mutations = %q, want %q", got, want)
	}
}

// A collaborator owner has no projects to discover and no SSO to check:
// project list does not ask for its projects, and doctor runs no per-org
// check on it.
func TestCollaboratorOwnerIsNeitherDiscoveredNorSSOChecked(t *testing.T) {
	sys, gh := projectsMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", collaboratorConfig)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	code, _, errOut := runApp(t, a, "project", "list")
	if code != 0 || strings.Contains(errOut, "vtex-sites") {
		t.Errorf("project list: exit %d, stderr %q; want no warning about vtex-sites", code, errOut)
	}

	a, _, _ = collaboratorApp(t)
	_, r := doctorJSON(t, a)
	for _, p := range r.Profiles {
		for _, c := range p.Checks {
			if c.Org == "vtex-sites" {
				t.Errorf("doctor ran %s on vtex-sites for profile %s; want no per-org check", c.ID, p.Name)
			}
		}
	}
}

// setup routes a collaborator owner's SSH remotes through the profile's
// alias and signs its commits, as it does for the profile's organizations.
func TestSetupRoutesAndSignsACollaboratorOwner(t *testing.T) {
	m, a := newSetupMachine(t)
	m.sys.Seed(t, m.sys.ConfigDir()+"/moonlink/config.yaml", collaboratorConfig)

	code, out, errOut := runAppIn(t, a, "", "setup", "--profile", "work", "--yes")

	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	got := readFile(t, filepath.Join(m.sys.Home(), ".gitconfig"))
	for _, want := range []string{
		"[url \"git@github.com-work:vtex-sites/\"]\n\tinsteadOf = git@github.com:vtex-sites/\n",
		"[includeIf \"hasconfig:remote.*.url:git@github.com:vtex-sites/**\"]\n\tpath = ~/.config/moonlink/git/work.gitconfig\n",
		"[includeIf \"hasconfig:remote.*.url:https://github.com/vtex-sites/**\"]\n\tpath = ~/.config/moonlink/git/work.gitconfig\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("~/.gitconfig lacks %q:\n%s", want, got)
		}
	}
}
