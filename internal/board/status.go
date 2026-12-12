package board

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/gh"
)

// Item finds the issue or pull request ref ("<owner>/<repo>#<number>",
// case-insensitive) among the board's items. A related pull request is not
// an item, and the error says so.
func (b Board) Item(ref string) (app.Item, error) {
	repo, n, err := app.ParseItemRef(ref)
	if err != nil {
		return app.Item{}, err
	}
	match := func(it app.Item) bool { return it.Number == n && strings.EqualFold(it.Repo, repo) }
	if i := slices.IndexFunc(b.Items, match); i >= 0 {
		return b.Items[i], nil
	}
	if slices.ContainsFunc(b.Related, match) {
		return app.Item{}, fmt.Errorf("%s is a related pull request, not an item of project %s, so it has no Status", ref, b.Ref())
	}
	return app.Item{}, fmt.Errorf("%s is not in project %s", ref, b.Ref())
}

// Content finds ref ("<owner>/<repo>#<number>") among b's items and then
// its related pull requests: anything that can be assigned, commented on,
// or copied.
func (b Board) Content(ref string) (app.Item, error) {
	it, err := b.Item(ref)
	if err == nil {
		return it, nil
	}
	if r, ok := b.Find(ref); ok {
		return r, nil
	}
	return app.Item{}, err
}

// Find finds the item or related pull request with item reference ref, by
// repository (case-insensitively) and number.
func (b Board) Find(ref string) (app.Item, bool) {
	repo, n, err := app.ParseItemRef(ref)
	if err != nil {
		return app.Item{}, false
	}
	for _, items := range [][]app.Item{b.Items, b.Related} {
		for _, it := range items {
			if it.Number == n && strings.EqualFold(it.Repo, repo) {
				return it, true
			}
		}
	}
	return app.Item{}, false
}

// WithContent returns b with set applied to the item or related pull
// request whose content ID is id, for showing a write that already
// succeeded (an assignment, a comment) before a refresh lists it. set
// changes only the written fields, so it composes with other edits.
func (b Board) WithContent(id string, set func(*app.Item)) Board {
	b.Items, b.Related = slices.Clone(b.Items), slices.Clone(b.Related)
	for _, items := range [][]app.Item{b.Items, b.Related} {
		for i := range items {
			if items[i].ContentID == id {
				set(&items[i])
			}
		}
	}
	return b
}

// WithItem returns b with it among its items, unless it already is (by
// item reference), for showing an issue just created in the project or
// the pinned repository.
func (b Board) WithItem(it app.Item) Board {
	if !slices.ContainsFunc(b.Items, func(x app.Item) bool { return strings.EqualFold(x.Key(), it.Key()) }) {
		b.Items = append(slices.Clone(b.Items), it)
	}
	return b
}

// StatusOption finds the project's Status option called name
// (case-insensitive).
func (b Board) StatusOption(name string) (app.StatusOption, error) {
	if b.Status.ID == "" {
		return app.StatusOption{}, fmt.Errorf("project %s has no Status field", b.Ref())
	}
	names := make([]string, 0, len(b.Status.Options))
	for _, o := range b.Status.Options {
		if strings.EqualFold(o.Name, strings.TrimSpace(name)) {
			return o, nil
		}
		names = append(names, o.Name)
	}
	return app.StatusOption{}, fmt.Errorf("unknown status %q for %s; want one of: %s", name, b.Ref(), strings.Join(names, ", "))
}

// SetStatus sets it's project Status to opt on GitHub, as the profile the
// board was loaded as. It does not change b; see WithStatus.
func SetStatus(ctx context.Context, a *app.App, b Board, it app.Item, opt app.StatusOption) error {
	if b.Status.ID == "" {
		return fmt.Errorf("project %s has no Status field", b.Ref())
	}
	auth, err := gh.Auth(ctx, a.System, b.Profile)
	if err != nil {
		return err
	}
	return a.GitHub.SetItemStatus(ctx, auth, b.statusChange(it.ID, opt))
}

// statusChange sets project item itemID's Status to opt.
func (b Board) statusChange(itemID string, opt app.StatusOption) app.StatusChange {
	return app.StatusChange{ProjectID: b.Project.ID, ItemID: itemID, FieldID: b.Status.ID, OptionID: opt.ID}
}

// WithStatus returns b with item itemID's Status set to opt, leaving b's
// items untouched. Views use it to show a change before GitHub confirms it,
// and to revert one (with the item's previous option) when it fails.
func (b Board) WithStatus(itemID string, opt app.StatusOption) Board {
	b.Items = slices.Clone(b.Items)
	if i := slices.IndexFunc(b.Items, func(it app.Item) bool { return it.ID == itemID }); i >= 0 {
		b.Items[i].Status, b.Items[i].StatusOptionID = opt.Name, opt.ID
	}
	return b
}
