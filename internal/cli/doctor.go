package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/doctor"
)

func newDoctorCmd(a *app.App) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check gh, auth, scopes, SSO, SSH keys and aliases, git rewrites, and signing per profile, and optional tools, without changing anything",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load(a.System)
			if err != nil {
				return err
			}
			r := doctor.Run(cmd.Context(), a, cfg)
			if asJSON {
				err = writeJSON(cmd.OutOrStdout(), r)
			} else {
				err = printReport(cmd.OutOrStdout(), r)
			}
			if err != nil {
				return err
			}
			if !r.OK {
				return exitCode(1)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the report as JSON")
	return cmd
}

var marks = map[doctor.Status]string{doctor.Pass: "✓", doctor.Fail: "✗", doctor.Skip: "-", doctor.Warn: "!"}

var checkTitles = map[string]string{
	doctor.CheckGHInstalled: "gh installed",
	doctor.CheckLoggedIn:    "logged in",
	doctor.CheckScopes:      "scopes",
	doctor.CheckSSO:         "SSO",
	doctor.CheckSSHKey:      "SSH key",
	doctor.CheckSSHAlias:    "SSH alias",
	doctor.CheckSSHUpload:   "key on GitHub",
	doctor.CheckRewrites:    "git rewrites",
	doctor.CheckSigning:     "commit signing",
	doctor.CheckAPM:         "apm installed",
}

func printChecks(w io.Writer, checks []doctor.Check) {
	for _, c := range checks {
		title := checkTitles[c.ID]
		if c.Org != "" {
			title += " " + c.Org
		}
		fmt.Fprintf(w, "  %s %s: %s\n", marks[c.Status], title, c.Detail)
		for _, f := range c.Fix {
			fmt.Fprintf(w, "      run: %s\n", f)
		}
	}
}

func printReport(w io.Writer, r doctor.Report) error {
	for i, p := range r.Profiles {
		if i > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprintf(w, "%s (%s on %s)\n", p.Name, p.User, p.Host)
		printChecks(w, p.Checks)
	}
	if len(r.Optional) > 0 {
		fmt.Fprintln(w, "\nOptional")
		printChecks(w, r.Optional)
	}
	_, err := fmt.Fprintln(w)
	if err != nil {
		return err
	}
	if r.OK {
		_, err = fmt.Fprintln(w, "All checks passed.")
	} else {
		_, err = fmt.Fprintln(w, "Some checks failed.")
	}
	return err
}
