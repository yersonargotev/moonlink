package desktop_test

import (
	"context"
	"errors"
	"testing"

	"github.com/yersonargotev/moonlink/internal/desktop"
	"github.com/yersonargotev/moonlink/internal/fake"
)

var ghVersion = fake.Response{Stdout: []byte("gh version 2.103.3 (2026-10-20)\n")}

func TestResolveGHUsesTheLoginShellPATHFirst(t *testing.T) {
	sys := fake.NewSystem(t)
	sys.SetEnv("SHELL", "/bin/bash")
	sys.Respond("/bin/bash -l -c command -v gh", fake.Response{Stdout: []byte("Welcome back!\n/Users/alice/.local/bin/gh\n")})
	sys.Respond("/Users/alice/.local/bin/gh --version", ghVersion)
	sys.Respond("/opt/homebrew/bin/gh --version", ghVersion)

	if got := desktop.ResolveGH(context.Background(), sys); got != "/Users/alice/.local/bin/gh" {
		t.Errorf("ResolveGH = %q, want the login shell's gh", got)
	}
}

func TestResolveGHFallsBackToHomebrew(t *testing.T) {
	notFound := fake.Response{Err: errors.New("no such file or directory")}
	cases := []struct {
		name    string
		arrange func(sys *fake.System)
		want    string
	}{
		{"Apple silicon", func(sys *fake.System) {
			sys.Respond("/opt/homebrew/bin/gh --version", ghVersion)
			sys.Respond("/usr/local/bin/gh --version", ghVersion)
		}, "/opt/homebrew/bin/gh"},
		{"Intel", func(sys *fake.System) {
			sys.Respond("/opt/homebrew/bin/gh --version", notFound)
			sys.Respond("/usr/local/bin/gh --version", ghVersion)
		}, "/usr/local/bin/gh"},
		{"nowhere", func(sys *fake.System) {
			sys.Respond("/opt/homebrew/bin/gh --version", notFound)
			sys.Respond("/usr/local/bin/gh --version", notFound)
		}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sys := fake.NewSystem(t) // no SHELL: the macOS default, zsh
			sys.Respond("/bin/zsh -l -c command -v gh", fake.Response{Err: errors.New("exit status 1")})
			c.arrange(sys)

			if got := desktop.ResolveGH(context.Background(), sys); got != c.want {
				t.Errorf("ResolveGH = %q, want %q", got, c.want)
			}
		})
	}
}

func TestResolveGHSkipsALoginShellGHThatDoesNotRun(t *testing.T) {
	sys := fake.NewSystem(t)
	sys.Respond("/bin/zsh -l -c command -v gh", fake.Response{Stdout: []byte("/stale/bin/gh\n")})
	sys.Respond("/stale/bin/gh --version", fake.Response{Err: errors.New("no such file or directory")})
	sys.Respond("/opt/homebrew/bin/gh --version", ghVersion)

	if got := desktop.ResolveGH(context.Background(), sys); got != "/opt/homebrew/bin/gh" {
		t.Errorf("ResolveGH = %q, want Homebrew's gh", got)
	}
}

func TestResolveGHHonorsMOONLINK_GH(t *testing.T) {
	sys := fake.NewSystem(t)
	sys.SetEnv("MOONLINK_GH", "/tmp/shim/gh")

	if got := desktop.ResolveGH(context.Background(), sys); got != "/tmp/shim/gh" {
		t.Errorf("ResolveGH = %q, want MOONLINK_GH", got)
	}
	if cmds := sys.Commands(); len(cmds) != 0 {
		t.Errorf("ran %v, want nothing", cmds)
	}
}
