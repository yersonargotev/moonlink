package cli_test

import (
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/fake"
)

func TestRepoPinAndUnpinPersistToConfigIdempotentlyKeepingComments(t *testing.T) {
	sys, gh := healthyMachine(t)
	sys.Seed(t, sys.ConfigDir()+"/moonlink/config.yaml", "# my profiles\n"+twoProfilesConfig)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))

	steps := []struct {
		args       []string
		wantOut    string
		wantConfig string
	}{
		{[]string{"repo", "pin", "acme/web"}, "Pinned acme/web (profile work)\n", "# my profiles\n" + twoProfilesConfig + `pinned_repos:
  - owner: acme
    name: web
`},
		{[]string{"repo", "pin", "alice/dotfiles"}, "Pinned alice/dotfiles (profile personal)\n", "# my profiles\n" + twoProfilesConfig + `pinned_repos:
  - owner: acme
    name: web
  - owner: alice
    name: dotfiles
`},
		{[]string{"repo", "pin", "ACME/Web"}, "acme/web is already pinned\n", ""},
		{[]string{"repo", "unpin", "acme/web"}, "Unpinned acme/web\n", "# my profiles\n" + twoProfilesConfig + `pinned_repos:
  - owner: alice
    name: dotfiles
`},
		{[]string{"repo", "unpin", "acme/web"}, "acme/web is not pinned\n", ""},
	}
	prev := readConfig(t, sys)
	for _, s := range steps {
		code, out, errOut := runApp(t, a, s.args...)
		if code != 0 {
			t.Fatalf("%v: exit code %d, stderr %q", s.args, code, errOut)
		}
		if out != s.wantOut {
			t.Errorf("%v: stdout = %q, want %q", s.args, out, s.wantOut)
		}
		want := s.wantConfig
		if want == "" {
			want = prev // no-op: file unchanged
		}
		if got := readConfig(t, sys); got != want {
			t.Errorf("%v: config =\n%s\nwant\n%s", s.args, got, want)
		}
		prev = readConfig(t, sys)
	}
}

func TestRepoPinOutsideEveryProfileNeedsAndSavesProfile(t *testing.T) {
	sys, gh := healthyMachine(t)
	a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
	before := readConfig(t, sys)

	code, _, errOut := runApp(t, a, "repo", "pin", "golang/go")
	if code == 0 || !strings.Contains(errOut, `no profile includes "golang"`) || !strings.Contains(errOut, "--profile") {
		t.Fatalf("code=%d stderr=%q, want non-zero naming --profile", code, errOut)
	}
	if readConfig(t, sys) != before {
		t.Fatal("config changed")
	}

	code, out, errOut := runApp(t, a, "repo", "pin", "golang/go", "--profile", "personal")
	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	if want := "Pinned golang/go (profile personal)\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	want := before + `pinned_repos:
  - owner: golang
    name: go
    profile: personal
`
	if got := readConfig(t, sys); got != want {
		t.Errorf("config =\n%s\nwant\n%s", got, want)
	}
}

func TestRepoPinRejectsBadInput(t *testing.T) {
	for _, tc := range []struct {
		args    []string
		wantErr string
	}{
		{[]string{"acme"}, `invalid repository "acme": want <owner>/<name>`},
		{[]string{"golang/go", "--profile", "nobody"}, `no profile named "nobody"`},
		{[]string{"acme/web", "--profile", "personal"}, "acme/web is read as profile work"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			sys, gh := healthyMachine(t)
			a := fake.NewApp(t, fake.WithSystem(sys), fake.WithGitHub(gh))
			before := readConfig(t, sys)

			code, _, errOut := runApp(t, a, append([]string{"repo", "pin"}, tc.args...)...)

			if code == 0 || !strings.Contains(errOut, tc.wantErr) {
				t.Errorf("code=%d stderr=%q, want non-zero and %q", code, errOut, tc.wantErr)
			}
			if readConfig(t, sys) != before {
				t.Error("config changed")
			}
		})
	}
}
