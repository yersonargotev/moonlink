package board

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/project"
)

// Item finds the issue or pull request ref ("<owner>/<repo>#<number>",
// case-insensitive) on the board.
func (b Board) Item(ref string) (app.Item, error) {
	repo, num, ok := strings.Cut(ref, "#")
	n, err := strconv.Atoi(num)
	if !ok || !strings.Contains(repo, "/") || err != nil || n <= 0 {
		return app.Item{}, fmt.Errorf("invalid item %q: want <owner>/<repo>#<number>, e.g. acme/web#18", ref)
	}
	for _, it := range b.Items {
		if it.Number == n && strings.EqualFold(it.Repo, repo) {
			return it, nil
		}
	}
	return app.Item{}, fmt.Errorf("%s is not in project %s", ref, b.Ref())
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
	auth, err := project.Auth(ctx, a, b.Profile)
	if err != nil {
		return err
	}
	err = a.GitHub.SetItemStatus(ctx, auth, app.StatusChange{
		ProjectID: b.Project.ID, ItemID: it.ID, FieldID: b.Status.ID, OptionID: opt.ID,
	})
	if err != nil {
		return fmt.Errorf("set status of %s to %s: %w", it.Key(), opt.Name, err)
	}
	return nil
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
