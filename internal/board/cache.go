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
	}
	cacheProfile struct {
		Name          string   `json:"name"`
		Host          string   `json:"host"`
		User          string   `json:"user"`
		Organizations []string `json:"organizations"`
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
		Profile: cacheProfile{Name: b.Profile.Name, Host: b.Profile.Host, User: b.Profile.User, Organizations: b.Profile.Organizations},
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

func toCacheItem(it app.Item) cacheItem {
	ci := cacheItem{
		ID: it.ID, ContentID: it.ContentID, Kind: string(it.Kind), Repo: it.Repo, Number: it.Number,
		Title: it.Title, URL: it.URL, State: string(it.State), Draft: it.Draft, ReviewDecision: it.ReviewDecision,
		Status: it.Status, StatusOptionID: it.StatusOptionID, Author: it.Author, Assignees: it.Assignees, ReviewRequests: it.ReviewRequests,
		Comments: it.Comments, Branches: it.Branches, ClosedAt: it.ClosedAt, MergedAt: it.MergedAt, UpdatedAt: it.UpdatedAt,
		SubIssues: cacheProgress{Completed: it.SubIssues.Completed, Total: it.SubIssues.Total},
	}
	if p := it.Parent; p != nil {
		ci.Parent = &cacheIssueRef{Repo: p.Repo, Number: p.Number}
	}
	for _, pr := range it.PullRequests {
		ci.PullRequests = append(ci.PullRequests, cachePR{Repo: pr.Repo, Number: pr.Number, URL: pr.URL})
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
		Profile: config.Profile{Name: c.Profile.Name, Host: c.Profile.Host, User: c.Profile.User, Organizations: c.Profile.Organizations},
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
		b.Repo = &Repo{Name: r.Name, Issues: r.Issues, PullRequests: r.PullRequests}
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
	}
	if p := ci.Parent; p != nil {
		it.Parent = &app.IssueRef{Repo: p.Repo, Number: p.Number}
	}
	for _, pr := range ci.PullRequests {
		it.PullRequests = append(it.PullRequests, app.PullRef{Repo: pr.Repo, Number: pr.Number, URL: pr.URL})
	}
	return it
}
