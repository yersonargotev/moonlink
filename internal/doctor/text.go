package doctor

import (
	"fmt"
	"io"
)

var marks = map[Status]string{Pass: "✓", Fail: "✗", Skip: "-", Warn: "!"}

var checkTitles = map[string]string{
	CheckGHInstalled: "gh installed",
	CheckLoggedIn:    "logged in",
	CheckScopes:      "scopes",
	CheckSSO:         "SSO",
	CheckSSHKey:      "SSH key",
	CheckSSHAlias:    "SSH alias",
	CheckSSHUpload:   "key on GitHub",
	CheckRewrites:    "git rewrites",
	CheckSigning:     "commit signing",
	CheckAPM:         "apm installed",
}

func printChecks(w io.Writer, checks []Check) {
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

// WriteText writes r as `moonlink doctor` prints it: each profile's checks
// with their fixes, the optional tools, and the verdict.
func (r Report) WriteText(w io.Writer) error {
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
