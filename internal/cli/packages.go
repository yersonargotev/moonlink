package cli

import (
	"errors"
	"fmt"
	"os/exec"

	"github.com/spf13/cobra"

	"github.com/yersonargotev/moonlink/internal/apm"
	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
)

func newPackagesCmd(a *app.App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "packages",
		Short: "Install the packages a repository declares, through APM",
	}
	cmd.AddCommand(newPackagesInstallCmd(a))
	return cmd
}

func newPackagesInstallCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "install [-- <apm install flags>]",
		Short: "Run `apm install` here with each profile's token",
		Long: `Run "apm install" in the current directory, which must hold the apm.yml that
declares the packages. APM picks a token by the owner of each package, so
MoonLink gives it one GITHUB_APM_PAT_<OWNER> variable per owner of each
profile, holding that profile's gh token: private packages install whichever
gh account is active. A variable you already set is left alone.

MoonLink does not read apm.yml and keeps no list of its own. Everything after
"--" goes to apm unchanged, and the exit status is apm's. Installs are always
into this repository, never global. Install apm with "moonlink setup".`,
		Example: `  moonlink packages install
  moonlink packages install -- --frozen
  moonlink packages install -- --dry-run --target claude`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 && cmd.ArgsLenAtDash() != 0 {
				return errors.New(`pass apm's flags after "--", for example: moonlink packages install -- --frozen`)
			}
			for _, arg := range args {
				if arg == "-g" || arg == "--global" {
					return errors.New("moonlink installs packages into the current repository only; run apm yourself for a global install")
				}
			}
			cfg, err := config.Load(a.System)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			env, notes := apm.Env(ctx, a.System, cfg)
			for _, n := range notes {
				fmt.Fprintln(cmd.ErrOrStderr(), "Warning:", n)
			}
			_, err = a.System.Exec(ctx, apm.Install(args, env))
			var status interface{ ExitCode() int }
			switch {
			case errors.Is(err, exec.ErrNotFound):
				return fmt.Errorf("%w; run moonlink setup to install it", apm.ErrNotInstalled)
			case errors.As(err, &status):
				// apm has already reported the failure on the terminal.
				return exitCode(status.ExitCode())
			}
			return err
		},
	}
}
