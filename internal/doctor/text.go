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
	CheckGitScopes:   "git scopes",
	CheckSSHKey:      "SSH key",
	CheckSSHAlias:    "SSH alias",
	CheckSSHUpload:   "key on GitHub",
	CheckRewrites:    "git rewrites",
	CheckSigning:     "commit signing",
	CheckAPM:         "apm installed",
}

// printChecks prints checks indented by indent, each fix under its check.
func printChecks(w io.Writer, indent string, checks []Check) {
	for _, c := range checks {
		title := checkTitles[c.ID]
		if c.Org != "" {
			title += " " + c.Org
		}
		fmt.Fprintf(w, "%s%s %s: %s\n", indent, marks[c.Status], title, c.Detail)
		for _, f := range c.Fix {
			fmt.Fprintf(w, "%s    run: %s\n", indent, f)
		}
	}
}

// printProfileChecks prints a profile's AreaAPI checks, then its AreaGit
// checks under their own subheading.
func printProfileChecks(w io.Writer, checks []Check) {
	var api, git []Check
	for _, c := range checks {
		if c.Area == AreaGit {
			git = append(git, c)
		} else {
			api = append(api, c)
		}
	}
	printChecks(w, "  ", api)
	if len(git) > 0 {
		fmt.Fprintln(w, "  Git over SSH")
		printChecks(w, "    ", git)
	}
}

// WriteText writes r as `moonlink doctor` prints it: each profile's API
// checks and then its git checks, with their fixes, the optional tools, and
// the verdict.
func (r Report) WriteText(w io.Writer) error {
	for i, p := range r.Profiles {
		if i > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprintf(w, "%s (%s on %s)\n", p.Name, p.User, p.Host)
		printProfileChecks(w, p.Checks)
	}
	if len(r.Optional) > 0 {
		fmt.Fprintln(w, "\nOptional")
		printChecks(w, "  ", r.Optional)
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
