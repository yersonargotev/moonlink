// Package fake provides in-memory adapters for the app ports and a helper
// that builds a fully wired test App. Tests never touch the network, the
// real home directory, or the wall clock.
package fake

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yersonargotev/moonlink/internal/app"
)

// Epoch is the default time of the fake Clock: Monday 2026-01-05 09:00 UTC.
var Epoch = time.Date(2026, time.January, 5, 9, 0, 0, 0, time.UTC)

// Clock is a fixed, manually advanced clock. Timers from After fire when
// Advance reaches their deadline.
type Clock struct {
	mu     sync.Mutex
	now    time.Time
	timers []timer
}

type timer struct {
	at time.Time
	ch chan time.Time
}

// NewClock returns a Clock fixed at t.
func NewClock(t time.Time) *Clock { return &Clock{now: t} }

func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// After returns a channel that receives the time once Advance moves the
// clock d past now.
func (c *Clock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := make(chan time.Time, 1)
	if d <= 0 {
		ch <- c.now
		return ch
	}
	c.timers = append(c.timers, timer{at: c.now.Add(d), ch: ch})
	return ch
}

// Advance moves the clock forward by d and fires the timers now due.
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	pending := c.timers[:0]
	for _, t := range c.timers {
		if t.at.After(c.now) {
			pending = append(pending, t)
		} else {
			t.ch <- c.now
		}
	}
	c.timers = pending
}

// Timers is the number of pending timers.
func (c *Clock) Timers() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.timers)
}

// WaitTimers waits until at least n timers are pending, so a test can
// Advance only once the code under test is waiting. It fails the test after
// two seconds.
func (c *Clock) WaitTimers(t testing.TB, n int) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(time.Millisecond) {
		got := c.Timers()
		if got >= n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("fake clock: %d timers pending, want %d", got, n)
		}
	}
}

// GitHub is an in-memory GitHub API. Feature tickets add state and methods.
// State is keyed by the Auth a call is made as, so a call with the wrong
// profile's token observably fails.
type GitHub struct {
	mu           sync.Mutex
	orgAccess    map[orgKey]app.OrgAccess
	sshKeys      map[app.Auth][]app.SSHKey
	sshKeysErr   map[sshKeysKey]error // see FailSSHKeys
	orgs         map[app.Auth][]string
	orgsErr      map[app.Auth]error
	projects     map[orgKey][]app.Project
	errs         map[orgKey]error
	boards       map[boardKey]app.Board
	boardErrs    map[boardKey]error
	mutations    []string
	boardHold    chan struct{} // while non-nil, Board waits for it to close
	calls        int           // Board calls so far
	relatedReads int           // Board calls so far that read the related pull requests
	changes      []StatusChange
	changeErr    error
	hold         chan struct{}            // when set, SetItemStatus waits for it to close
	issues       map[string]createdIssue  // by content ID
	numbers      map[string]int           // last issue number per repo
	failures     map[string]error         // by method name, see FailMutation
	holds        map[string]chan struct{} // by call prefix, see HoldMutation
	repos        map[orgKey][]string      // see SetRepositories
	convs        map[convKey]app.Conversation
	standalone   map[app.Auth][]app.Item // see SetIssue
	myWork       map[app.Auth]app.MyWork // see SetMyWork
	myWorkErrs   map[app.Auth]error      // see FailMyWork
	myWorkCalls  []app.StateFilter       // see MyWorkCalls
	myWorkHold   chan struct{}           // while non-nil, MyWork waits for it to close
	repoItems    map[repoKey][]app.Item  // see SetRepoItems
}

type repoKey struct{ host, token, repo string }

type createdIssue struct {
	item app.Item
	body string
}

// StatusChange is one SetItemStatus call recorded by GitHub, with the Auth
// it was made as.
type StatusChange struct {
	Auth app.Auth
	app.StatusChange
}

// SetItemStatus records c and, unless FailStatusChanges was called, applies
// it to the scripted board of that project and token, so a later Board call
// reflects it. An unknown project, item, or option fails.
func (g *GitHub) SetItemStatus(_ context.Context, auth app.Auth, c app.StatusChange) error {
	g.mu.Lock()
	hold := g.hold
	g.mu.Unlock()
	if hold != nil {
		<-hold
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.changes = append(g.changes, StatusChange{Auth: auth, StatusChange: c})
	if g.changeErr != nil {
		return g.changeErr
	}
	for k, b := range g.boards {
		if k.host != auth.Host || k.token != auth.Token || b.Project.ID != c.ProjectID || b.Status.ID != c.FieldID {
			continue
		}
		i := slices.IndexFunc(b.Items, func(it app.Item) bool { return it.ID == c.ItemID })
		o := slices.IndexFunc(b.Status.Options, func(o app.StatusOption) bool { return o.ID == c.OptionID })
		if i < 0 || o < 0 {
			return fmt.Errorf("fake: no item %s or option %s in project %s", c.ItemID, c.OptionID, c.ProjectID)
		}
		b.Items = slices.Clone(b.Items)
		b.Items[i].Status, b.Items[i].StatusOptionID = b.Status.Options[o].Name, c.OptionID
		g.boards[k] = b
		return nil
	}
	return fmt.Errorf("fake: project %s with field %s not found on %s for this token", c.ProjectID, c.FieldID, auth.Host)
}

// FailStatusChanges makes every later SetItemStatus return err (still
// recording the call).
func (g *GitHub) FailStatusChanges(err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.changeErr = err
}

// HoldStatusChanges makes later SetItemStatus calls wait until release is
// called, so a test can observe the UI before GitHub answers.
func (g *GitHub) HoldStatusChanges() (release func()) {
	g.mu.Lock()
	defer g.mu.Unlock()
	h := make(chan struct{})
	g.hold = h
	return sync.OnceFunc(func() { close(h) })
}

// StatusChanges returns every SetItemStatus call so far, in order.
func (g *GitHub) StatusChanges() []StatusChange {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.changes)
}

// RelatedReads is the number of Board calls made so far that read the
// related pull requests.
func (g *GitHub) RelatedReads() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.relatedReads
}

// HoldBoards makes Board calls wait until release is called, simulating a slow
// network. Calling release more than once is harmless.
func (g *GitHub) HoldBoards() (release func()) {
	g.mu.Lock()
	defer g.mu.Unlock()
	ch := make(chan struct{})
	g.boardHold = ch
	var once sync.Once
	return func() {
		once.Do(func() {
			g.mu.Lock()
			if g.boardHold == ch {
				g.boardHold = nil
			}
			g.mu.Unlock()
			close(ch)
		})
	}
}

// BoardCalls is the number of Board calls made so far.
func (g *GitHub) BoardCalls() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.calls
}

type orgKey struct{ host, token, org string }

// AddSSHKey registers key on the account of token on host.
func (g *GitHub) AddSSHKey(host, token string, key app.SSHKey) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.sshKeys == nil {
		g.sshKeys = map[app.Auth][]app.SSHKey{}
	}
	a := app.Auth{Host: host, Token: token}
	g.sshKeys[a] = append(g.sshKeys[a], key)
}

// FailSSHKeys makes SSHKeys fail with err for use on the account of token
// on host, as GitHub does when the token lacks the use's scope.
func (g *GitHub) FailSSHKeys(host, token string, use app.SSHKeyType, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.sshKeysErr == nil {
		g.sshKeysErr = map[sshKeysKey]error{}
	}
	g.sshKeysErr[sshKeysKey{app.Auth{Host: host, Token: token}, use}] = err
}

// sshKeysKey is an account and a key use, see FailSSHKeys.
type sshKeysKey struct {
	auth app.Auth
	use  app.SSHKeyType
}

func (g *GitHub) SSHKeys(_ context.Context, auth app.Auth, use app.SSHKeyType) ([]app.SSHKey, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.sshKeysErr[sshKeysKey{auth, use}]; err != nil {
		return nil, err
	}
	var keys []app.SSHKey
	for _, k := range g.sshKeys[auth] {
		if k.Type == use {
			keys = append(keys, k)
		}
	}
	return keys, nil
}

// SetOrganizations scripts the organizations of the account of token on
// host.
func (g *GitHub) SetOrganizations(host, token string, orgs ...string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.orgs[app.Auth{Host: host, Token: token}] = orgs
}

// FailOrganizations makes Organizations fail with err for token on host.
func (g *GitHub) FailOrganizations(host, token string, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.orgsErr[app.Auth{Host: host, Token: token}] = err
}

func (g *GitHub) Organizations(_ context.Context, auth app.Auth) ([]string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.orgsErr[auth]; err != nil {
		return nil, err
	}
	return slices.Clone(g.orgs[auth]), nil
}

// NewGitHub returns an empty in-memory GitHub.
func NewGitHub() *GitHub {
	return &GitHub{
		orgAccess:  map[orgKey]app.OrgAccess{},
		orgs:       map[app.Auth][]string{},
		orgsErr:    map[app.Auth]error{},
		projects:   map[orgKey][]app.Project{},
		errs:       map[orgKey]error{},
		boards:     map[boardKey]app.Board{},
		boardErrs:  map[boardKey]error{},
		issues:     map[string]createdIssue{},
		numbers:    map[string]int{},
		failures:   map[string]error{},
		holds:      map[string]chan struct{}{},
		repos:      map[orgKey][]string{},
		convs:      map[convKey]app.Conversation{},
		standalone: map[app.Auth][]app.Item{},
		myWork:     map[app.Auth]app.MyWork{},
		myWorkErrs: map[app.Auth]error{},
		repoItems:  map[repoKey][]app.Item{},
	}
}

// SetOrgAccess scripts OrgAccess for token on host. Unscripted combinations
// report app.OrgAccessNotFound.
func (g *GitHub) SetOrgAccess(host, token, org string, access app.OrgAccess) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.orgAccess[orgKey{host, token, org}] = access
}

func (g *GitHub) OrgAccess(_ context.Context, auth app.Auth, org string) (app.OrgAccess, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if a, ok := g.orgAccess[orgKey{auth.Host, auth.Token, org}]; ok {
		return a, nil
	}
	return app.OrgAccessNotFound, nil
}

// Command is one external command recorded by System.
type Command = app.Command

// SetProjects scripts the projects owner (an org or user login) has, as
// seen by token on host. Calling it with no projects makes owner visible but
// empty. Projects for unscripted combinations fail as not found.
func (g *GitHub) SetProjects(host, token, owner string, projects ...app.Project) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.projects[orgKey{host, token, owner}] = slices.Clone(projects)
}

// FailProjects makes Projects for owner, as seen by token on host, return err.
func (g *GitHub) FailProjects(host, token, owner string, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.errs[orgKey{host, token, owner}] = err
}

func (g *GitHub) Projects(_ context.Context, auth app.Auth, owner string) ([]app.Project, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	k := orgKey{auth.Host, auth.Token, owner}
	if err, ok := g.errs[k]; ok {
		return nil, err
	}
	ps, ok := g.projects[k]
	if !ok {
		return nil, fmt.Errorf("fake: no owner %q on %s visible to this token", owner, auth.Host)
	}
	return slices.Clone(ps), nil
}

type boardKey struct {
	host, token, owner string
	number             int
}

// SetBoard scripts the board b (keyed by b.Project's owner and number) as
// seen by token on host. Unscripted boards fail as not found.
func (g *GitHub) SetBoard(host, token string, b app.Board) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.boards[boardKey{host, token, b.Project.Owner, b.Project.Number}] = b
}

// FailBoard makes Board for owner/number, as seen by token on host, return err.
func (g *GitHub) FailBoard(host, token, owner string, number int, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.boardErrs[boardKey{host, token, owner, number}] = err
}

// Board serves the scripted board, without its related pull requests when
// related is app.WithoutRelated.
func (g *GitHub) Board(_ context.Context, auth app.Auth, owner string, number int, related app.RelatedPulls) (app.Board, error) {
	g.mu.Lock()
	g.calls++
	if related {
		g.relatedReads++
	}
	hold := g.boardHold
	g.mu.Unlock()
	if hold != nil {
		<-hold
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if err, ok := g.boardErrs[boardKey{auth.Host, auth.Token, owner, number}]; ok {
		return app.Board{}, err
	}
	b, ok := g.boards[boardKey{auth.Host, auth.Token, owner, number}]
	if !ok {
		return app.Board{}, fmt.Errorf("fake: project %s/%d not found on %s for this token", owner, number, auth.Host)
	}
	b.Items = slices.Clone(b.Items)
	b.Related = slices.Clone(b.Related)
	if !related {
		b.Related = nil
	}
	b.Linked = slices.Clone(b.Linked)
	return b, nil
}

// Item finds the issue or pull request among the items and related pull
// requests of the boards scripted for token on host, and the issues
// scripted with SetIssue.
func (g *GitHub) Item(_ context.Context, auth app.Auth, repo string, number int) (app.Item, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, it := range g.visible(auth) {
		if it.Repo == repo && it.Number == number {
			it.ID, it.Status, it.StatusOptionID = "", "", ""
			return it, nil
		}
	}
	return app.Item{}, fmt.Errorf("fake: %s#%d not found on %s for this token", repo, number, auth.Host)
}

// visible is every item, related pull request, standalone issue, and My
// work item auth can read.
func (g *GitHub) visible(auth app.Auth) []app.Item {
	var items []app.Item
	for k, b := range g.boards {
		if k.host == auth.Host && k.token == auth.Token {
			items = append(append(items, b.Items...), b.Related...)
		}
	}
	return append(append(items, g.standalone[auth]...), g.myWork[auth].Items...)
}

// SetMyWork scripts what a My work search by token on host finds, in the
// order given (search's most recently updated first). Like GitHub search it
// may find more than the mine scope selects, such as a pull request whose
// review was requested from a team. Unscripted searches find nothing.
func (g *GitHub) SetMyWork(host, token string, items ...app.Item) {
	g.mu.Lock()
	defer g.mu.Unlock()
	auth := app.Auth{Host: host, Token: token}
	w := g.myWork[auth]
	w.Items = slices.Clone(items)
	g.myWork[auth] = w
}

// CutMyWork marks the My work search by token on host as cut: it found more
// items than it returned.
func (g *GitHub) CutMyWork(host, token string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	auth := app.Auth{Host: host, Token: token}
	w := g.myWork[auth]
	w.Cut = true
	g.myWork[auth] = w
}

// FailMyWork makes the My work search by token on host return err.
func (g *GitHub) FailMyWork(host, token string, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.myWorkErrs[app.Auth{Host: host, Token: token}] = err
}

// HoldMyWork makes MyWork calls wait until release is called, simulating
// a slow search. Calling release more than once is harmless.
func (g *GitHub) HoldMyWork() (release func()) {
	g.mu.Lock()
	defer g.mu.Unlock()
	h := make(chan struct{})
	g.myWorkHold = h
	return sync.OnceFunc(func() { close(h) })
}

// MyWork serves the scripted My work of auth in state.
func (g *GitHub) MyWork(_ context.Context, auth app.Auth, state app.StateFilter) (app.MyWork, error) {
	g.mu.Lock()
	hold := g.myWorkHold
	g.mu.Unlock()
	if hold != nil {
		<-hold
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.myWorkCalls = append(g.myWorkCalls, state)
	if err := g.myWorkErrs[auth]; err != nil {
		return app.MyWork{}, err
	}
	w := g.myWork[auth]
	out := app.MyWork{Cut: w.Cut}
	for _, it := range w.Items {
		if state == app.AllItems || (state == app.OpenItems) == (it.State == app.StateOpen) {
			out.Items = append(out.Items, it)
		}
	}
	return out, nil
}

// MyWorkCalls are the states of every My work search so far, in order.
func (g *GitHub) MyWorkCalls() []app.StateFilter {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.myWorkCalls)
}

// SetIssue scripts an issue token can read on host that is an item of no
// scripted board, such as a parent outside the project.
func (g *GitHub) SetIssue(host, token string, it app.Item) {
	g.mu.Lock()
	defer g.mu.Unlock()
	auth := app.Auth{Host: host, Token: token}
	g.standalone[auth] = append(g.standalone[auth], it)
}

// AddSubIssue makes content subIssueID a sub-issue of parentID, which auth
// must be able to read. Like GitHub it refuses a sub-issue that already has
// a parent. Every copy of the sub-issue gets the parent and every copy of
// the parent one more sub-issue, whoever reads them.
func (g *GitHub) AddSubIssue(_ context.Context, auth app.Auth, parentID, subIssueID string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.mutations = append(g.mutations, fmt.Sprintf("%s AddSubIssue %s %s", auth.Token, parentID, subIssueID))
	if err := g.failures["AddSubIssue"]; err != nil {
		return err
	}
	visible := g.visible(auth)
	i := slices.IndexFunc(visible, func(it app.Item) bool { return it.ContentID == parentID })
	if i < 0 {
		return fmt.Errorf("fake: issue %s not found on %s for this token", parentID, auth.Host)
	}
	if g.hasParent(subIssueID) {
		return fmt.Errorf("fake: %s already has a parent", subIssueID)
	}
	ref := &app.IssueRef{Repo: visible[i].Repo, Number: visible[i].Number}
	if c, ok := g.issues[subIssueID]; ok {
		c.item.Parent = ref
		g.issues[subIssueID] = c
	}
	g.updateEverywhere(func(it *app.Item) {
		switch it.ContentID {
		case subIssueID:
			it.Parent = ref
		case parentID:
			it.SubIssues.Total++
		}
	})
	return nil
}

// hasParent reports whether any copy of content id the fake knows, whoever
// reads it, has a parent.
func (g *GitHub) hasParent(id string) bool {
	if c, ok := g.issues[id]; ok && c.item.Parent != nil {
		return true
	}
	found := false
	g.updateEverywhere(func(it *app.Item) {
		found = found || it.ContentID == id && it.Parent != nil
	})
	return found
}

// updateEverywhere applies f to every item, related pull request, and
// standalone issue, whoever reads them.
func (g *GitHub) updateEverywhere(f func(*app.Item)) {
	for k, b := range g.boards {
		b.Items, b.Related = slices.Clone(b.Items), slices.Clone(b.Related)
		for _, items := range [][]app.Item{b.Items, b.Related} {
			for i := range items {
				f(&items[i])
			}
		}
		g.boards[k] = b
	}
	for auth, items := range g.standalone {
		items = slices.Clone(items)
		for i := range items {
			f(&items[i])
		}
		g.standalone[auth] = items
	}
	for auth, w := range g.myWork {
		w.Items = slices.Clone(w.Items)
		for i := range w.Items {
			f(&w.Items[i])
		}
		g.myWork[auth] = w
	}
}

// AddAssignee adds login to the assignees of content contentID in every
// board scripted for token on host, so later reads reflect it.
func (g *GitHub) AddAssignee(_ context.Context, auth app.Auth, contentID, login string) ([]string, error) {
	g.awaitHolds("AddAssignee " + contentID + " " + login)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.mutations = append(g.mutations, fmt.Sprintf("%s AddAssignee %s %s", auth.Token, contentID, login))
	if err := g.failures["AddAssignee"]; err != nil {
		return nil, err
	}
	var assignees []string
	found := g.updateContent(auth, contentID, func(it *app.Item) {
		if !slices.Contains(it.Assignees, login) {
			it.Assignees = append(slices.Clone(it.Assignees), login)
		}
		assignees = slices.Clone(it.Assignees)
	})
	if !found {
		return nil, fmt.Errorf("fake: %s not found on %s for this token", contentID, auth.Host)
	}
	return assignees, nil
}

// RemoveAssignee removes login (compared case-insensitively, as GitHub
// resolves logins) from the assignees of content contentID in every board
// scripted for token on host, so later reads reflect it.
func (g *GitHub) RemoveAssignee(_ context.Context, auth app.Auth, contentID, login string) ([]string, error) {
	g.awaitHolds("RemoveAssignee " + contentID + " " + login)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.mutations = append(g.mutations, fmt.Sprintf("%s RemoveAssignee %s %s", auth.Token, contentID, login))
	if err := g.failures["RemoveAssignee"]; err != nil {
		return nil, err
	}
	var assignees []string
	found := g.updateContent(auth, contentID, func(it *app.Item) {
		it.Assignees = slices.DeleteFunc(slices.Clone(it.Assignees), func(a string) bool { return strings.EqualFold(a, login) })
		assignees = slices.Clone(it.Assignees)
	})
	if !found {
		return nil, fmt.Errorf("fake: %s not found on %s for this token", contentID, auth.Host)
	}
	return assignees, nil
}

// AddComment counts a comment on content contentID in every board scripted
// for token on host and returns it with the URL
// "<item URL>#issuecomment-<new count>", the ID "IC_<new count>", and Epoch
// as its creation time.
func (g *GitHub) AddComment(_ context.Context, auth app.Auth, contentID, body string) (app.Message, error) {
	g.awaitHolds("AddComment " + contentID)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.mutations = append(g.mutations, fmt.Sprintf("%s AddComment %s %q", auth.Token, contentID, body))
	if err := g.failures["AddComment"]; err != nil {
		return app.Message{}, err
	}
	c := app.Message{CreatedAt: Epoch, Body: body}
	found := g.updateContent(auth, contentID, func(it *app.Item) {
		it.Comments++
		c.ID = fmt.Sprintf("IC_%d", it.Comments)
		c.URL = fmt.Sprintf("%s#issuecomment-%d", it.URL, it.Comments)
	})
	if !found {
		return app.Message{}, fmt.Errorf("fake: %s not found on %s for this token", contentID, auth.Host)
	}
	return c, nil
}

// updateContent applies f to every item and related pull request with
// contentID in the boards, the My work, and the issues (SetIssue) scripted
// for auth and reports whether there was one.
func (g *GitHub) updateContent(auth app.Auth, contentID string, f func(*app.Item)) bool {
	found := false
	if items, ok := g.standalone[auth]; ok {
		items = slices.Clone(items)
		for i := range items {
			if items[i].ContentID == contentID {
				f(&items[i])
				found = true
			}
		}
		g.standalone[auth] = items
	}
	if w, ok := g.myWork[auth]; ok {
		w.Items = slices.Clone(w.Items)
		for i := range w.Items {
			if w.Items[i].ContentID == contentID {
				f(&w.Items[i])
				found = true
			}
		}
		g.myWork[auth] = w
	}
	for k, b := range g.boards {
		if k.host != auth.Host || k.token != auth.Token {
			continue
		}
		b.Items, b.Related = slices.Clone(b.Items), slices.Clone(b.Related)
		for _, items := range [][]app.Item{b.Items, b.Related} {
			for i := range items {
				if items[i].ContentID == contentID {
					f(&items[i])
					found = true
				}
			}
		}
		g.boards[k] = b
	}
	return found
}

// Mutations lists every mutation call so far, in order, as
// "<token> <Method> <args...>".
func (g *GitHub) Mutations() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.mutations)
}

// FailMutation makes every later call to the mutation method (for example
// "CreateIssue", "AddToProject", "AddAssignee", "RemoveAssignee", "AddComment", "LinkRepo", or
// "UnlinkRepo", or the read "Conversation") return err. For SetItemStatus use
// FailStatusChanges.
func (g *GitHub) FailMutation(method string, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.failures[method] = err
}

// HoldMutation makes later AddAssignee, RemoveAssignee, AddComment,
// CreateIssue, LinkRepo, UnlinkRepo, and Conversation calls whose
// "<Method> <args...>" starts with prefix wait until release is called, so a
// test can observe the UI before GitHub answers. Args are
// "<contentID> <login>" for AddAssignee and RemoveAssignee,
// "<contentID>" for AddComment, "<repo>#<number>" for Conversation, and
// "<repo>" for the others; a bare method name holds every call of it.
func (g *GitHub) HoldMutation(prefix string) (release func()) {
	g.mu.Lock()
	defer g.mu.Unlock()
	h := make(chan struct{})
	g.holds[prefix] = h
	return sync.OnceFunc(func() { close(h) })
}

// awaitHolds waits for every hold whose prefix call starts with.
func (g *GitHub) awaitHolds(call string) {
	g.mu.Lock()
	var holds []chan struct{}
	for prefix, h := range g.holds {
		if strings.HasPrefix(call, prefix) {
			holds = append(holds, h)
		}
	}
	g.mu.Unlock()
	for _, h := range holds {
		<-h
	}
}

// CreateIssue numbers issues per repository from 100 and records them so
// AddToProject can add them to a scripted board. Mutations lists it as
// "<token> CreateIssue <repo>".
func (g *GitHub) CreateIssue(_ context.Context, auth app.Auth, n app.NewIssue) (app.Item, error) {
	g.awaitHolds("CreateIssue " + n.Repo)
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.failures["CreateIssue"]; err != nil {
		return app.Item{}, err
	}
	if g.numbers[n.Repo] == 0 {
		g.numbers[n.Repo] = 99
	}
	g.numbers[n.Repo]++
	num := g.numbers[n.Repo]
	it := app.Item{
		ContentID: fmt.Sprintf("I_%s#%d", n.Repo, num), Kind: app.KindIssue, Repo: n.Repo, Number: num,
		Title: n.Title, URL: fmt.Sprintf("https://github.com/%s/issues/%d", n.Repo, num), State: app.StateOpen,
		Assignees: slices.Clone(n.Assignees),
	}
	g.issues[it.ContentID] = createdIssue{item: it, body: n.Body}
	g.mutations = append(g.mutations, fmt.Sprintf("%s CreateIssue %s", auth.Token, n.Repo))
	return it, nil
}

// IssueBody is the body CreateIssue received for repo#number.
func (g *GitHub) IssueBody(repo string, number int) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, c := range g.issues {
		if c.item.Repo == repo && c.item.Number == number {
			return c.body
		}
	}
	return ""
}

// AddToProject appends an issue created through CreateIssue to the scripted
// board whose project ID is projectID, as seen by auth.
func (g *GitHub) AddToProject(_ context.Context, auth app.Auth, projectID, contentID string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.failures["AddToProject"]; err != nil {
		return "", err
	}
	k, ok := g.boardByID(auth, projectID)
	if !ok {
		return "", fmt.Errorf("fake: project %s not found on %s for this token", projectID, auth.Host)
	}
	c, ok := g.issues[contentID]
	if !ok {
		return "", fmt.Errorf("fake: no content %s", contentID)
	}
	b := g.boards[k]
	it := c.item
	it.ID = fmt.Sprintf("PVTI_new%d", len(b.Items)+1)
	b.Items = append(slices.Clone(b.Items), it)
	g.boards[k] = b
	return it.ID, nil
}

// SetRepoItems scripts the issues and pull requests of repository repo
// ("<owner>/<name>", any case) as seen by token on host, in any state and
// order: RepoItems keeps the open ones, sorts and cuts them, and counts
// them. RepoItems for unscripted combinations fails as not found.
func (g *GitHub) SetRepoItems(host, token, repo string, items ...app.Item) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.repoItems[repoKey{host, token, strings.ToLower(repo)}] = slices.Clone(items)
}

func (g *GitHub) RepoItems(_ context.Context, auth app.Auth, repo string, limit int) (app.RepoItems, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	items, ok := g.repoItems[repoKey{auth.Host, auth.Token, strings.ToLower(repo)}]
	if !ok {
		return app.RepoItems{}, fmt.Errorf("fake: no repository %s on %s visible to this token", repo, auth.Host)
	}
	var r app.RepoItems
	for _, kind := range []app.ItemKind{app.KindIssue, app.KindPullRequest} {
		var open []app.Item
		for _, it := range items {
			if it.Kind == kind && it.State == app.StateOpen {
				open = append(open, it)
			}
		}
		slices.SortStableFunc(open, func(x, y app.Item) int { return y.UpdatedAt.Compare(x.UpdatedAt) })
		if kind == app.KindIssue {
			r.Issues = len(open)
		} else {
			r.PullRequests = len(open)
		}
		r.Items = append(r.Items, open[:min(len(open), limit)]...)
	}
	return r, nil
}

// SetRepositories scripts the repositories owner has, as seen by token on
// host. Repositories for unscripted combinations fail as not found.
func (g *GitHub) SetRepositories(host, token, owner string, repos ...string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.repos[orgKey{host, token, owner}] = slices.Clone(repos)
}

func (g *GitHub) Repositories(_ context.Context, auth app.Auth, owner string) ([]string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.failures["Repositories"]; err != nil {
		return nil, err
	}
	rs, ok := g.repos[orgKey{auth.Host, auth.Token, owner}]
	if !ok {
		return nil, fmt.Errorf("fake: no owner %q on %s visible to this token", owner, auth.Host)
	}
	return slices.Clone(rs), nil
}

// LinkRepo adds repo to the Linked repositories of the scripted board whose
// project ID is projectID, as seen by auth.
func (g *GitHub) LinkRepo(_ context.Context, auth app.Auth, projectID, repo string) error {
	return g.relink(auth, "LinkRepo", projectID, repo, func(linked []string) []string {
		if slices.Contains(linked, repo) {
			return linked
		}
		linked = append(linked, repo)
		slices.Sort(linked)
		return linked
	})
}

// UnlinkRepo removes repo from the Linked repositories of the scripted board
// whose project ID is projectID, as seen by auth.
func (g *GitHub) UnlinkRepo(_ context.Context, auth app.Auth, projectID, repo string) error {
	return g.relink(auth, "UnlinkRepo", projectID, repo, func(linked []string) []string {
		return slices.DeleteFunc(linked, func(r string) bool { return r == repo })
	})
}

func (g *GitHub) relink(auth app.Auth, method, projectID, repo string, f func([]string) []string) error {
	g.awaitHolds(method + " " + repo)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.mutations = append(g.mutations, fmt.Sprintf("%s %s %s %s", auth.Token, method, projectID, repo))
	if err := g.failures[method]; err != nil {
		return err
	}
	k, ok := g.boardByID(auth, projectID)
	if !ok {
		return fmt.Errorf("fake: project %s not found on %s for this token", projectID, auth.Host)
	}
	b := g.boards[k]
	b.Linked = f(slices.Clone(b.Linked))
	g.boards[k] = b
	return nil
}

func (g *GitHub) boardByID(auth app.Auth, projectID string) (boardKey, bool) {
	for k, b := range g.boards {
		if k.host == auth.Host && k.token == auth.Token && b.Project.ID == projectID {
			return k, true
		}
	}
	return boardKey{}, false
}

// Response is the scripted result of a command.
type Response struct {
	Stdout []byte
	Err    error
	// Effect, when set, runs before the command returns, to simulate what
	// the command does (for example ssh-keygen creating key files). It may
	// call Respond to change later answers.
	Effect func()
}

// System is a temp-home filesystem plus a recording command runner. Commands
// return the Response registered with Respond, or an error if none matches.
type System struct {
	home     string
	platform string
	env      map[string]string

	mu        sync.Mutex
	commands  []Command
	responses map[string]Response
	opened    []string
	copied    []string
	copyErr   error

	// files serializes changes to the home with its removal: once ended,
	// changes fail instead of racing t.TempDir's cleanup.
	files sync.Mutex
	ended bool
}

// NewSystem returns a System rooted at a fresh t.TempDir(), on platform
// "linux". When t ends, the home stops taking changes before it is removed:
// work that outlives a test (a TUI refresh still running after the program
// quit) gets an error instead of writing into a directory being deleted.
func NewSystem(t testing.TB) *System {
	s := &System{home: t.TempDir(), platform: "linux", responses: map[string]Response{}}
	// Registered after t.TempDir, so it runs before the home is removed.
	t.Cleanup(func() {
		s.files.Lock()
		defer s.files.Unlock()
		s.ended = true
	})
	return s
}

// change runs fn on path, which must be inside the home, unless the test
// has ended.
func (s *System) change(verb, path string, fn func() error) error {
	if rel, err := filepath.Rel(s.home, path); err != nil || !filepath.IsLocal(rel) {
		return fmt.Errorf("fake: %s outside home: %s", verb, path)
	}
	s.files.Lock()
	defer s.files.Unlock()
	if s.ended {
		return fmt.Errorf("fake: %s after the test ended: %s", verb, path)
	}
	return fn()
}

// SetPlatform changes what Platform reports ("darwin", "linux", "windows").
func (s *System) SetPlatform(p string) { s.platform = p }

func (s *System) Platform() string { return s.platform }

// SetEnv sets an environment variable Getenv reports. The fake environment
// starts empty; the real one is never read.
func (s *System) SetEnv(key, value string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.env == nil {
		s.env = map[string]string{}
	}
	s.env[key] = value
}

func (s *System) Getenv(key string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.env[key]
}

func (s *System) Home() string { return s.home }

// ConfigDir is <home>/.config.
func (s *System) ConfigDir() string { return filepath.Join(s.home, ".config") }

// CacheDir is <home>/.cache.
func (s *System) CacheDir() string { return filepath.Join(s.home, ".cache") }

// ReadFile reads from the real temp directory the System is rooted at.
func (s *System) ReadFile(name string) ([]byte, error) { return os.ReadFile(name) }

// ReadDir lists the real temp directory the System is rooted at.
func (s *System) ReadDir(name string) ([]fs.DirEntry, error) { return os.ReadDir(name) }

// WriteFile writes into the real temp directory the System is rooted at,
// creating parent directories. Writes outside the home fail, so a test can
// never touch the real machine.
func (s *System) WriteFile(name string, data []byte, perm fs.FileMode) error {
	return s.change("write", name, func() error {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			return err
		}
		return os.WriteFile(name, data, perm)
	})
}

// MkdirAll creates directories inside the temp home; others fail.
func (s *System) MkdirAll(path string, perm fs.FileMode) error {
	return s.change("mkdir", path, func() error { return os.MkdirAll(path, perm) })
}

// Remove deletes a file or empty directory inside the home.
func (s *System) Remove(name string) error {
	return s.change("remove", name, func() error { return os.Remove(name) })
}

// Seed creates name (and its parent directories) with data. It is a test
// helper for arranging files, not part of the app.System port.
func (s *System) Seed(t testing.TB, name, data string) {
	t.Helper()
	if err := s.WriteFile(name, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Respond scripts the result of the exact command line, e.g. "gh auth status".
// The command line never includes Command.Env.
func (s *System) Respond(commandLine string, r Response) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.responses[commandLine] = r
}

func (s *System) Exec(_ context.Context, c Command) ([]byte, error) {
	c.Args, c.Env = slices.Clone(c.Args), slices.Clone(c.Env)
	s.mu.Lock()
	s.commands = append(s.commands, c)
	r, ok := s.responses[c.String()]
	s.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("fake: no response scripted for %q", c.String())
	}
	if r.Effect != nil {
		r.Effect()
	}
	return r.Stdout, r.Err
}

// OpenBrowser records url instead of launching a browser.
func (s *System) OpenBrowser(url string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.opened = append(s.opened, url)
	return nil
}

// Opened returns every URL OpenBrowser was called with, in order.
func (s *System) Opened() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.opened)
}

// CopyToClipboard records text, or fails with the error set by
// FailClipboard.
func (s *System) CopyToClipboard(text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.copyErr != nil {
		return s.copyErr
	}
	s.copied = append(s.copied, text)
	return nil
}

// FailClipboard makes CopyToClipboard fail with err (nil restores it).
func (s *System) FailClipboard(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.copyErr = err
}

// Copied returns every text CopyToClipboard copied, in order.
func (s *System) Copied() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.copied)
}

// Commands returns every command run so far, in order.
func (s *System) Commands() []Command {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.commands)
}

// Option customizes the adapters NewApp wires.
type Option func(*app.App)

// WithGitHub replaces the default fake GitHub.
func WithGitHub(g app.GitHub) Option { return func(d *app.App) { d.GitHub = g } }

// WithSystem replaces the default fake System.
func WithSystem(s app.System) Option { return func(d *app.App) { d.System = s } }

// WithClock replaces the default fake Clock.
func WithClock(c app.Clock) Option { return func(d *app.App) { d.Clock = c } }

// NewApp builds an App wired with fakes: an empty GitHub, a System rooted at
// a fresh t.TempDir(), and a Clock fixed at Epoch.
func NewApp(t testing.TB, opts ...Option) *app.App {
	t.Helper()
	a := &app.App{
		GitHub: NewGitHub(),
		System: NewSystem(t),
		Clock:  NewClock(Epoch),
	}
	for _, o := range opts {
		o(a)
	}
	return a
}
