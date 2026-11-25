package cli

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/gh"
)

var errNoGH = notInstalled(gh.ErrNotInstalled)

// notInstalled points a missing tool at moonlink setup.
func notInstalled(err error) error { return fmt.Errorf("%w; run moonlink setup to install it", err) }

// passedThrough is the outcome of a tool run attached to the terminal:
// missing when it is not on PATH, and its own exit status when it failed,
// which it has already reported.
func passedThrough(err, missing error) error {
	var status interface{ ExitCode() int }
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return missing
	case errors.As(err, &status):
		return exitCode(status.ExitCode())
	}
	return err
}

func newGHCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "gh <gh arguments>",
		Short: "Run gh as the profile that owns the repository, without switching accounts",
		Long: `Run gh with GH_HOST and GH_TOKEN (GH_ENTERPRISE_TOKEN on GitHub Enterprise
Server) set, for that gh process only, to the first profile on the host that
owns the repository: the owner of -R/--repo or GH_REPO when given, otherwise of
the origin remote of the current directory, with an SSH host alias resolved by
ssh -G. An owner in no profile is an error, never the active account, and an
exported GH_TOKEN is replaced. The active gh account does not change. Every
argument goes to gh unchanged, and the exit status is gh's.`,
		Example: `  moonlink gh pr create --fill
  moonlink gh pr checks 12
  moonlink gh issue list -R acme/web`,
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(a.System)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			host, owner, err := targetRepo(ctx, a.System, cfg, args)
			if err != nil {
				return err
			}
			prof, ok := cfg.ProfileOn(host, owner)
			if !ok {
				return fmt.Errorf("no profile includes %q on %s; add it to a profile's organizations in %s", owner, host, config.Path(a.System))
			}
			auth, err := gh.Auth(ctx, a.System, prof)
			if errors.Is(err, exec.ErrNotFound) {
				return errNoGH
			}
			if err != nil {
				return err
			}
			if v := gh.TokenVar(host); a.System.Getenv(v) != "" && a.System.Getenv(v) != auth.Token {
				fmt.Fprintf(cmd.ErrOrStderr(), "Warning: %s is replaced by the token of profile %s (%s) for %s\n", v, prof.Name, prof.User, owner)
			}
			_, err = a.System.Exec(ctx, app.Command{Name: "gh", Args: args, Env: gh.Env(host, auth.Token), Interactive: true})
			return passedThrough(err, errNoGH)
		},
	}
}

// targetRepo is the host and owner of the repository gh acts on: the one
// -R/--repo or GH_REPO names, as gh reads them, or else origin's.
func targetRepo(ctx context.Context, sys app.System, cfg config.Config, args []string) (host, owner string, err error) {
	repo, ok := repoFlag(args)
	if !ok {
		repo = sys.Getenv("GH_REPO")
	}
	if repo == "" {
		return originRepo(ctx, sys, cfg)
	}
	// gh takes [HOST/]OWNER/REPO or a URL.
	if u, err := url.Parse(repo); err == nil && u.Host != "" {
		repo = u.Host + u.Path
	}
	parts := strings.Split(strings.Trim(repo, "/"), "/")
	switch len(parts) {
	case 2:
		host = sys.Getenv("GH_HOST")
		if host == "" {
			host = config.DefaultHost
		}
		return host, parts[0], nil
	case 3:
		return parts[0], parts[1], nil
	}
	return "", "", fmt.Errorf("repository %q: want [HOST/]OWNER/REPO", repo)
}

// repoFlag is the value of gh's -R/--repo in args, before any "--".
func repoFlag(args []string) (string, bool) {
	for i, arg := range args {
		switch {
		case arg == "--":
			return "", false
		case arg == "-R" || arg == "--repo":
			if i+1 < len(args) {
				return args[i+1], true
			}
		case strings.HasPrefix(arg, "--repo="):
			return strings.TrimPrefix(arg, "--repo="), true
		case strings.HasPrefix(arg, "-R"):
			return strings.TrimPrefix(strings.TrimPrefix(arg, "-R"), "="), true
		}
	}
	return "", false
}

// originRepo is the host and owner of the origin remote of the current
// directory. An SSH host that no profile uses is taken for an alias and
// resolved with ssh -G, as gh does.
func originRepo(ctx context.Context, sys app.System, cfg config.Config) (host, owner string, err error) {
	out, err := sys.Exec(ctx, app.Command{Name: "git", Args: []string{"remote", "get-url", "origin"}})
	if err != nil {
		return "", "", fmt.Errorf("no origin remote here (%w); run it in a clone or pass -R <owner>/<repo>", err)
	}
	remote := strings.TrimSpace(string(out))
	host, path, ssh, ok := splitRemote(remote)
	owner, _, _ = strings.Cut(strings.TrimPrefix(path, "/"), "/")
	if !ok || owner == "" {
		return "", "", fmt.Errorf("origin remote %q names no GitHub repository; pass -R <owner>/<repo>", remote)
	}
	if ssh && !slices.ContainsFunc(cfg.Profiles, func(p config.Profile) bool { return strings.EqualFold(p.Host, host) }) {
		host = sshHostName(ctx, sys, host)
	}
	return host, owner, nil
}

// splitRemote splits a git remote URL, in URL or scp-like form
// ([user@]host:path), into its host and path, and reports whether git
// reaches it over SSH.
func splitRemote(remote string) (host, path string, ssh, ok bool) {
	if !strings.Contains(remote, "://") {
		hostPart, path, found := strings.Cut(remote, ":")
		if !found {
			return "", "", false, false
		}
		_, host, _ = strings.Cut(hostPart, "@")
		if host == "" {
			host = hostPart
		}
		return host, path, true, host != ""
	}
	u, err := url.Parse(remote)
	if err != nil || u.Hostname() == "" {
		return "", "", false, false
	}
	return u.Hostname(), u.Path, u.Scheme == "ssh", true
}

// sshHostName is the host ssh connects to for alias, from ssh -G, or alias
// itself when ssh cannot say.
func sshHostName(ctx context.Context, sys app.System, alias string) string {
	out, err := sys.Exec(ctx, app.Command{Name: "ssh", Args: []string{"-G", alias}})
	if err != nil {
		return alias
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		if k, v, _ := strings.Cut(strings.TrimSpace(line), " "); k == "hostname" && v != "" {
			return v
		}
	}
	return alias
}
