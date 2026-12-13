package board

import (
	"encoding/json"
	"path/filepath"
	"time"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
)

// cacheVersion identifies the cache file format. Bump it whenever the
// format changes incompatibly; a cache of another version is ignored.
const cacheVersion = 1

// The cache file has its own types with explicit JSON keys, so renaming a
// domain type or field never silently changes the persisted format.
type (
	cacheFile struct {
		Version int          `json:"version"`
		Boards  []cacheBoard `json:"boards"`
		// Added after version 1 shipped: a cache without it decodes with
		// no pinned repositories.
		Repos []cacheBoard `json:"repos,omitempty"`
		// Added after version 1 shipped: a cache without it decodes with
		// no My work.
		MyWork []cacheMyWork `json:"myWork,omitempty"`
	}
	cacheMyWork struct {
		Profile cacheProfile `json:"profile"`
		Items   []cacheItem  `json:"items"`
		Cut     bool         `json:"cut"`
	}
	cacheBoard struct {
		Project cacheProject `json:"project"`
		Status  cacheStatus  `json:"status"`
		Items   []cacheItem  `json:"items"`
		Profile cacheProfile `json:"profile"`
		// Added after version 1 shipped: a cache without it decodes with
		// no related pull requests.
		Related []cacheItem `json:"related,omitempty"`
		// Added later still: set on a pinned repository's board only.
		Repo *cacheRepo `json:"repo,omitempty"`
	}
	cacheRepo struct {
		Name         string `json:"name"`
		Issues       int    `json:"issues"`
		PullRequests int    `json:"pullRequests"`
	}
	cacheProject struct {
		ID     string `json:"id"`
		Owner  string `json:"owner"`
		Number int    `json:"number"`
		Title  string `json:"title"`
		URL    string `json:"url"`
		Closed bool   `json:"closed"`
	}
	cacheStatus struct {
		ID      string        `json:"id"`
		Options []cacheOption `json:"options"`
	}
	cacheOption struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	cacheItem struct {
		ID             string    `json:"id"`
		ContentID      string    `json:"contentId"`
		Kind           string    `json:"kind"`
		Repo           string    `json:"repo"`
		Number         int       `json:"number"`
		Title          string    `json:"title"`
		URL            string    `json:"url"`
		State          string    `json:"state"`
		Draft          bool      `json:"draft"`
		ReviewDecision string    `json:"reviewDecision"`
		Status         string    `json:"status"`
		StatusOptionID string    `json:"statusOptionId"`
		Author         string    `json:"author"`
		Assignees      []string  `json:"assignees"`
		Comments       int       `json:"comments"`
		Branches       []string  `json:"branches"`
		PullRequests   []cachePR `json:"pullRequests"`
		ClosedAt       time.Time `json:"closedAt"`
		MergedAt       time.Time `json:"mergedAt"`
		UpdatedAt      time.Time `json:"updatedAt"`
		// Added after version 1 shipped: a cache without them decodes
		// with no parent and no sub-issues.
		Parent    *cacheIssueRef `json:"parent,omitempty"`
		SubIssues cacheProgress  `json:"subIssues"`
		// Added later still: a cache without it decodes with no review
		// requests.
		ReviewRequests []string `json:"reviewRequests,omitempty"`
		// Added later still: a cache without it decodes with no Labels.
		Labels []cacheLabel `json:"labels,omitempty"`
		// Added later still: a cache without them decodes with no Checks
		// and no Conflict.
		Checks   string `json:"checks,omitempty"`
		Conflict bool   `json:"conflict,omitempty"`
	}
	cacheLabel struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	cacheIssueRef struct {
		Repo   string `json:"repo"`
		Number int    `json:"number"`
	}
	cacheProgress struct {
		Completed int `json:"completed"`
		Total     int `json:"total"`
	}
	cachePR struct {
		Repo   string `json:"repo"`
		Number int    `json:"number"`
		URL    string `json:"url"`
		// Added after version 1 shipped: a cache without it decodes with
		// no pull request state.
		State string `json:"state,omitempty"`
	}
	cacheProfile struct {
		Name          string   `json:"name"`
		Host          string   `json:"host"`
		User          string   `json:"user"`
		Organizations []string `json:"organizations"`
		// CollaboratorOwners is omitted when empty, so caches written
		// before it read the same.
		CollaboratorOwners []string `json:"collaboratorOwners,omitempty"`
	}
)

// CachePath is where the snapshot is cached for sys.
func CachePath(sys app.System) string {
	return filepath.Join(sys.CacheDir(), "moonlink", "snapshot.json")
}

// LoadCache reads the cached snapshot. A missing, unreadable, or
// other-version cache yields an empty snapshot: the cache only saves a
// wait, so it never fails startup.
func LoadCache(sys app.System) Snapshot {
	var f cacheFile
	data, err := sys.ReadFile(CachePath(sys))
	if err != nil || json.Unmarshal(data, &f) != nil || f.Version != cacheVersion {
		return Snapshot{}
	}
	s := Snapshot{Boards: make([]Board, 0, len(f.Boards))}
	for _, b := range f.Boards {
		s.Boards = append(s.Boards, b.board())
	}
	for _, b := range f.Repos {
		s.Repos = append(s.Repos, b.board())
	}
	for _, w := range f.MyWork {
		mw := MyWork{Board: Board{Profile: w.Profile.profile()}, Cut: w.Cut}
		for _, ci := range w.Items {
			mw.Items = append(mw.Items, ci.item())
		}
		s.MyWork = append(s.MyWork, mw)
	}
	return s
}

// SaveCache replaces the cached snapshot with s.
func SaveCache(sys app.System, s Snapshot) error {
	f := cacheFile{Version: cacheVersion, Boards: make([]cacheBoard, 0, len(s.Boards))}
	for _, b := range s.Boards {
		f.Boards = append(f.Boards, toCache(b))
	}
	for _, b := range s.Repos {
		f.Repos = append(f.Repos, toCache(b))
	}
	for _, w := range s.MyWork {
		cw := cacheMyWork{Profile: toCacheProfile(w.Profile), Cut: w.Cut}
		for _, it := range w.Items {
			cw.Items = append(cw.Items, toCacheItem(it))
		}
		f.MyWork = append(f.MyWork, cw)
	}
	data, err := json.Marshal(f)
	if err != nil {
		return err
	}
	return sys.WriteFile(CachePath(sys), data, 0o600)
}

func toCache(b Board) cacheBoard {
	p := b.Project
	c := cacheBoard{
		Project: cacheProject{ID: p.ID, Owner: p.Owner, Number: p.Number, Title: p.Title, URL: p.URL, Closed: p.Closed},
		Status:  cacheStatus{ID: b.Status.ID},
		Profile: toCacheProfile(b.Profile),
	}
	for _, o := range b.Status.Options {
		c.Status.Options = append(c.Status.Options, cacheOption{ID: o.ID, Name: o.Name})
	}
	for _, it := range b.Items {
		c.Items = append(c.Items, toCacheItem(it))
	}
	for _, it := range b.Related {
		c.Related = append(c.Related, toCacheItem(it))
	}
	if r := b.Repo; r != nil {
		c.Repo = &cacheRepo{Name: r.Name, Issues: r.Issues, PullRequests: r.PullRequests}
	}
	return c
}

func toCacheProfile(p config.Profile) cacheProfile {
	return cacheProfile{Name: p.Name, Host: p.Host, User: p.User, Organizations: p.Organizations, CollaboratorOwners: p.CollaboratorOwners}
}

func (c cacheProfile) profile() config.Profile {
	return config.Profile{Name: c.Name, Host: c.Host, User: c.User, Organizations: c.Organizations, CollaboratorOwners: c.CollaboratorOwners}
}

func toCacheItem(it app.Item) cacheItem {
	ci := cacheItem{
		ID: it.ID, ContentID: it.ContentID, Kind: string(it.Kind), Repo: it.Repo, Number: it.Number,
		Title: it.Title, URL: it.URL, State: string(it.State), Draft: it.Draft, ReviewDecision: it.ReviewDecision,
		Status: it.Status, StatusOptionID: it.StatusOptionID, Author: it.Author, Assignees: it.Assignees, ReviewRequests: it.ReviewRequests,
		Comments: it.Comments, Branches: it.Branches, ClosedAt: it.ClosedAt, MergedAt: it.MergedAt, UpdatedAt: it.UpdatedAt,
		SubIssues: cacheProgress{Completed: it.SubIssues.Completed, Total: it.SubIssues.Total},
		Checks:    string(it.Checks), Conflict: it.Conflict,
	}
	if p := it.Parent; p != nil {
		ci.Parent = &cacheIssueRef{Repo: p.Repo, Number: p.Number}
	}
	for _, pr := range it.PullRequests {
		ci.PullRequests = append(ci.PullRequests, cachePR{Repo: pr.Repo, Number: pr.Number, URL: pr.URL, State: string(pr.State)})
	}
	for _, l := range it.Labels {
		ci.Labels = append(ci.Labels, cacheLabel{Name: l.Name, Color: l.Color})
	}
	return ci
}

func (c cacheBoard) board() Board {
	p := c.Project
	b := Board{
		Board: app.Board{
			Project: app.Project{ID: p.ID, Owner: p.Owner, Number: p.Number, Title: p.Title, URL: p.URL, Closed: p.Closed},
			Status:  app.StatusField{ID: c.Status.ID},
		},
		Profile: c.Profile.profile(),
	}
	for _, o := range c.Status.Options {
		b.Status.Options = append(b.Status.Options, app.StatusOption{ID: o.ID, Name: o.Name})
	}
	for _, ci := range c.Items {
		b.Items = append(b.Items, ci.item())
	}
	for _, ci := range c.Related {
		b.Related = append(b.Related, ci.item())
	}
	if r := c.Repo; r != nil {
		b.Repo = &Repo{Name: r.Name, OpenCounts: app.OpenCounts{Issues: r.Issues, PullRequests: r.PullRequests}}
	}
	return b
}

func (ci cacheItem) item() app.Item {
	it := app.Item{
		ID: ci.ID, ContentID: ci.ContentID, Kind: app.ItemKind(ci.Kind), Repo: ci.Repo, Number: ci.Number,
		Title: ci.Title, URL: ci.URL, State: app.ItemState(ci.State), Draft: ci.Draft, ReviewDecision: ci.ReviewDecision,
		Status: ci.Status, StatusOptionID: ci.StatusOptionID, Author: ci.Author, Assignees: ci.Assignees, ReviewRequests: ci.ReviewRequests,
		Comments: ci.Comments, Branches: ci.Branches, ClosedAt: ci.ClosedAt, MergedAt: ci.MergedAt, UpdatedAt: ci.UpdatedAt,
		SubIssues: app.SubIssueProgress{Completed: ci.SubIssues.Completed, Total: ci.SubIssues.Total},
		Checks:    app.Checks(ci.Checks), Conflict: ci.Conflict,
	}
	if p := ci.Parent; p != nil {
		it.Parent = &app.IssueRef{Repo: p.Repo, Number: p.Number}
	}
	for _, pr := range ci.PullRequests {
		it.PullRequests = append(it.PullRequests, app.PullRef{Repo: pr.Repo, Number: pr.Number, URL: pr.URL, State: app.ItemState(pr.State)})
	}
	for _, l := range ci.Labels {
		it.Labels = append(it.Labels, app.Label{Name: l.Name, Color: l.Color})
	}
	return it
}
