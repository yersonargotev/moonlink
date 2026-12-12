package cli

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/gh"
)

var errNoGH = notInstalled(gh.ErrNotInstalled)

func newGHCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "gh [--profile <name>] <gh arguments>",
		Short: "Run gh as the profile that owns the repository, without switching accounts",
		Long: `Run gh with GH_HOST and GH_TOKEN (GH_ENTERPRISE_TOKEN on GitHub Enterprise
Server) set, for that gh process only, to the first profile on the host that
owns the repository: the owner of -R/--repo or GH_REPO when given, otherwise of
the origin remote of the current directory, with an SSH host alias resolved by
ssh -G. A profile owns the repositories of its organizations, its user, and its
collaborator_owners. A repository whose owner no profile includes runs as the
profile saved with its pin (moonlink repo pin --profile <name>). Any other
owner is an error, never the active account, and an exported GH_TOKEN is
replaced. The active gh account does not change.

--profile <name>, only as the first argument, is MoonLink's: it names the
profile to run as when no repository resolves (gh api, gh search, or
gh repo view <owner>/<repo> outside a clone) or when no profile includes the
repository owner, ahead of the profile saved with its pin. It is refused when a
profile includes that owner, since that profile acts. Every other argument goes
to gh unchanged, and the exit status is gh's.`,
		Example: `  moonlink gh pr create --fill
  moonlink gh pr checks 12
  moonlink gh issue list -R acme/web
  moonlink gh --profile work api user
  moonlink gh --profile work repo view acme/web`,
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			name, args, err := leadingProfile(args)
			if err != nil {
				return err
			}
			cfg, err := config.Load(a.System)
			if err != nil {
				return err
			}
			var chosen *config.Profile
			if name != "" {
				p, err := cfg.ProfileNamed(name)
				if err != nil {
					return err
				}
				chosen = &p
			}
			ctx := cmd.Context()
			prof, owner, err := ghProfile(ctx, a.System, cfg, args, chosen)
			if err != nil {
				return err
			}
			auth, err := gh.Auth(ctx, a.System, prof)
			if errors.Is(err, exec.ErrNotFound) {
				return errNoGH
			}
			if err != nil {
				return err
			}
			if v := gh.TokenVar(prof.Host); a.System.Getenv(v) != "" && a.System.Getenv(v) != auth.Token {
				target := ""
				if owner != "" {
					target = " for " + owner
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "Warning: %s is replaced by the token of profile %s (%s)%s\n", v, prof.Name, prof.User, target)
			}
			_, err = a.System.Exec(ctx, app.Command{Name: "gh", Args: args, Env: gh.Env(prof.Host, auth.Token), Interactive: true})
			return passedThrough(err, errNoGH)
		},
	}
}

// leadingProfile splits a leading --profile <name> or --profile=<name>,
// MoonLink's, from the gh arguments after it. A --profile anywhere else is
// gh's.
func leadingProfile(args []string) (name string, rest []string, err error) {
	errNoName := errors.New("--profile needs a profile name: moonlink gh --profile <name> <gh arguments>")
	switch {
	case len(args) == 0:
		return "", args, nil
	case args[0] == "--profile":
		if len(args) < 2 || args[1] == "" || strings.HasPrefix(args[1], "-") {
			return "", nil, errNoName
		}
		return args[1], args[2:], nil
	case strings.HasPrefix(args[0], "--profile="):
		if name = strings.TrimPrefix(args[0], "--profile="); name == "" {
			return "", nil, errNoName
		}
		return name, args[1:], nil
	}
	return "", args, nil
}

// ghProfile is the profile gh runs as, and the owner of the repository it
// acts on ("" when none resolves). The profile that includes that owner on
// its host acts, and refuses a chosen (--profile) profile (owningProfile). With no
// repository, or an owner no profile includes, the chosen profile acts, else
// the profile saved with the repository's pin, and without either it is an
// error, never the active account.
func ghProfile(ctx context.Context, sys app.System, cfg config.Config, args []string, chosen *config.Profile) (config.Profile, string, error) {
	host, owner, name, err := targetRepo(ctx, sys, cfg, args)
	var noRepo noRepoError
	if errors.As(err, &noRepo) && chosen != nil {
		return *chosen, "", nil
	}
	if err != nil {
		return config.Profile{}, "", err
	}
	owning, ok, err := owningProfile(cfg, host, owner, chosen != nil)
	switch {
	case err != nil:
		return config.Profile{}, "", err
	case ok:
		return owning, owner, nil
	case chosen == nil:
		if saved, ok := cfg.PinProfile(owner, name); ok && strings.EqualFold(saved.Host, host) {
			return saved, owner, nil
		}
		return config.Profile{}, "", fmt.Errorf("no profile includes %q on %s; %s, or pin %s/%s with --profile <name>", owner, host, config.AddOwnerHint(sys), owner, name)
	case !strings.EqualFold(chosen.Host, host):
		return config.Profile{}, "", fmt.Errorf("profile %s is on %s, not %s, where the repository is", chosen.Name, chosen.Host, host)
	}
	return *chosen, owner, nil
}

// noRepoError is targetRepo's error when no repository names an owner:
// neither -R/--repo, GH_REPO, nor a GitHub origin remote.
type noRepoError struct{ error }

// targetRepo is the host, owner, and name of the repository gh acts on: the
// one -R/--repo or GH_REPO names, as gh reads them, or else origin's.
func targetRepo(ctx context.Context, sys app.System, cfg config.Config, args []string) (host, owner, name string, err error) {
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
		return gh.NormalizeHost(host), parts[0], strings.TrimSuffix(parts[1], ".git"), nil
	case 3:
		return gh.NormalizeHost(parts[0]), parts[1], strings.TrimSuffix(parts[2], ".git"), nil
	}
	return "", "", "", fmt.Errorf("repository %q: want [HOST/]OWNER/REPO", repo)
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
		case strings.HasPrefix(arg, "-R") && strings.Contains(arg, "/") && !strings.ContainsAny(arg, " \t\n"):
			// -Racme/web; anything else starting with -R, such as a
			// flag's value, is not a repository.
			return strings.TrimPrefix(strings.TrimPrefix(arg, "-R"), "="), true
		}
	}
	return "", false
}

// originRepo is the host, owner, and name of the origin remote of the
// current directory. An SSH host that no profile uses is taken for an alias
// and resolved with ssh -G, as gh does.
func originRepo(ctx context.Context, sys app.System, cfg config.Config) (host, owner, name string, err error) {
	out, err := sys.Exec(ctx, app.Command{Name: "git", Args: []string{"remote", "get-url", "origin"}})
	if err != nil {
		return "", "", "", noRepoError{fmt.Errorf("no origin remote here (%w); run it in a clone, pass -R <owner>/<repo> to a command that takes it, or put --profile <name> first", err)}
	}
	remote := strings.TrimSpace(string(out))
	host, path, ssh, ok := splitRemote(remote)
	owner, rest, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	name, _, _ = strings.Cut(rest, "/")
	name = strings.TrimSuffix(name, ".git")
	if !ok || owner == "" {
		return "", "", "", noRepoError{fmt.Errorf("origin remote %q names no GitHub repository; pass -R <owner>/<repo> to a command that takes it, or put --profile <name> first", remote)}
	}
	if ssh && !cfg.HasHost(gh.NormalizeHost(host)) {
		host = sshHostName(ctx, sys, host)
	}
	return gh.NormalizeHost(host), owner, name, nil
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
