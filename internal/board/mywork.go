package board

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/project"
)

// MyWork is one profile's My work as last searched: a Board with no
// project, whose Profile is the profile it was searched as and whose Items
// are its user's items under the mine scope, most recently updated first.
// Its open items, and the most recent closed ones of each kind
// (app.MyWorkClosedCap), are there.
type MyWork struct {
	Board
	Cut bool // the search found more items than it returned
}

// MyWorkKey is the key of profile p's My work among the failures of
// Refresh: "my work (profile <name>)".
func MyWorkKey(p config.Profile) string { return fmt.Sprintf("my work (profile %s)", p.Name) }

// myWorkOf is the snapshot's My work of profile p (by name and host).
func (s Snapshot) myWorkOf(p config.Profile) (MyWork, bool) {
	for _, w := range s.MyWork {
		if w.Profile.Name == p.Name && w.Profile.Host == p.Host {
			return w, true
		}
	}
	return MyWork{}, false
}

// MyWork searches the My work of profile prof in state, as prof, keeping
// the items its user's mine scope selects (Mine): search also finds pull
// requests whose review was requested from one of the user's teams.
func (l Loader) MyWork(ctx context.Context, prof config.Profile, state app.StateFilter) (MyWork, error) {
	auth, err := l.auths.Auth(ctx, prof)
	if err != nil {
		return MyWork{}, err // as a board of the profile reports it, so warnings print it once
	}
	found, err := l.app.GitHub.MyWork(ctx, auth, state)
	if pe, ok := project.ScopeFailure(prof.Name, err); ok {
		return MyWork{}, pe
	}
	if err != nil {
		return MyWork{}, fmt.Errorf("search my work (profile %s): %w", prof.Name, err)
	}
	w := MyWork{Board: Board{Profile: prof}, Cut: found.Cut}
	for _, it := range found.Items {
		if Mine(it, prof.User) {
			w.Items = append(w.Items, it)
		}
	}
	return w, nil
}

// FoundBy is the profile whose My work has item ref
// ("<owner>/<repo>#<number>", compared case-insensitively): in the cached
// snapshot (LoadCache), else searched now, profile after profile in config
// order. ok is false when none has it; err is the first failed search's
// when none has it and a search failed.
func FoundBy(ctx context.Context, a *app.App, cfg config.Config, ref string) (prof config.Profile, ok bool, err error) {
	has := func(items []app.Item) bool {
		return slices.ContainsFunc(items, func(it app.Item) bool { return strings.EqualFold(it.Key(), ref) })
	}
	cached := LoadCache(a.System)
	for _, p := range cfg.Profiles {
		if w, found := cached.myWorkOf(p); found && has(w.Items) {
			return p, true, nil
		}
	}
	loader := NewLoader(a, app.WithoutRelated)
	for _, p := range cfg.Profiles {
		w, serr := loader.MyWork(ctx, p, app.AllItems)
		switch {
		case serr != nil:
			err = cmp.Or(err, serr)
		case has(w.Items):
			return p, true, nil
		}
	}
	return config.Profile{}, false, err
}

// ItemKey is the identity of item it read on host, across boards and
// profiles: the host and the item reference, lower-cased, since GitHub
// compares owner and repository names case-insensitively.
func ItemKey(host string, it app.Item) string { return host + " " + strings.ToLower(it.Key()) }

// WorkItem is an item of My work as one list across profiles: found by
// one or more profiles, it counts the roles of every one of them.
type WorkItem struct {
	// Board is the My work (with no project) of the profile the item is
	// read as: among the profiles that found it, the one whose owners
	// include the repository's owner, else the first.
	Board Board
	Item  app.Item
	Users []string // the users of the profiles that found it, in profile order
}

// Work is the My work of every profile as one list: the items that
// query(the profile's My work board) selects (by kind, state, text, and
// repository; My work is always the mine scope, so All is ignored), each
// once by host and item reference, in profile order, then search order.
func (s Snapshot) Work(query func(Board) Query) []WorkItem {
	var out []WorkItem
	at := map[string]int{}
	for _, w := range s.MyWork {
		q := query(w.Board)
		q.All = false
		for _, it := range w.Select(q) {
			k := ItemKey(w.Profile.Host, it)
			i, ok := at[k]
			if !ok {
				at[k] = len(out)
				out = append(out, WorkItem{Board: w.Board, Item: it, Users: []string{w.Profile.User}})
				continue
			}
			out[i].Users = append(out[i].Users, w.Profile.User)
			if owner, _, _ := strings.Cut(it.Repo, "/"); !owns(out[i].Board.Profile, owner) && owns(w.Profile, owner) {
				out[i].Board, out[i].Item = w.Board, it
			}
		}
	}
	return out
}

func owns(p config.Profile, owner string) bool {
	return slices.ContainsFunc(p.Owners(), func(o string) bool { return strings.EqualFold(o, owner) })
}

// Authored reports whether one of the users authored the item.
func (w WorkItem) Authored() bool {
	return w.any(func(u string) bool { return strings.EqualFold(w.Item.Author, u) })
}

// Assigned reports whether the item is assigned to one of the users.
func (w WorkItem) Assigned() bool { return w.any(w.Item.AssignedTo) }

// ReviewRequested reports whether the item is an open pull request with a
// review request for one of the users.
func (w WorkItem) ReviewRequested() bool { return w.any(w.Item.ReviewRequestedFrom) }

func (w WorkItem) any(f func(string) bool) bool { return slices.ContainsFunc(w.Users, f) }
