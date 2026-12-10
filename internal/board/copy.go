package board

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/yersonargotev/moonlink/internal/app"
)

// MaxLinkedPRs is how many linked pull requests the copy menus offer.
const MaxLinkedPRs = 9

// CopyTarget is one value about an item that the copy menus offer: Key
// picks it in the TUI's menu, Label names it.
type CopyTarget struct {
	Key, Label, Value string
}

// CopyTargets are the values about it, an item or related pull request of
// b, that can be copied: its URL ("y"), its item reference ("#"), its
// repository's URL ("r"), the project's URL ("p"), and up to MaxLinkedPRs
// linked pull requests ("1" to "9"). Targets without a value are left out.
func (b Board) CopyTargets(it app.Item) []CopyTarget {
	all := []CopyTarget{
		{"y", "URL", it.URL},
		{"#", "Reference", it.Key()},
		{"r", "Repo", RepoURL(it)},
		{"p", "Project", b.Project.URL},
	}
	for i, pr := range it.PullRequests {
		if i == MaxLinkedPRs {
			break
		}
		all = append(all, CopyTarget{fmt.Sprint(i + 1), "PR " + pr.Key(), pr.URL})
	}
	kept := all[:0]
	for _, t := range all {
		if t.Value != "" {
			kept = append(kept, t)
		}
	}
	return kept
}

// RepoURL is the URL of it's repository, taken from its own URL so it is
// right on any GitHub host, or "" when that URL does not name a repository.
func RepoURL(it app.Item) string {
	u, err := url.Parse(it.URL)
	if err != nil || u.Host == "" {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return ""
	}
	return (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: "/" + parts[0] + "/" + parts[1]}).String()
}
