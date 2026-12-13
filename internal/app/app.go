// Package app is MoonLink's composition root.
//
// An App is built from three ports: GitHub (the GitHub API), System (files
// under a home directory and external commands), and Clock (the current
// time). Production wires real adapters in cmd/moonlink; tests wire the
// in-memory fakes from internal/fake. Both the CLI (internal/cli) and the TUI
// (internal/tui) receive the same *App, so every feature reaches the outside
// world only through these ports.
//
// How tests build the app:
//
//	a := fake.NewApp(t)                         // default fakes: temp home, fixed clock
//	code := cli.Run(ctx, a, args, in, out, err) // CLI: run the Cobra root in-process
//	tm := teatest.NewTestModel(t, tui.New(a))   // TUI: drive the root model with teatest
//
// To customize a fake, build it and pass it in:
// fake.NewApp(t, fake.WithClock(...)), or construct &app.App{...}.
//
// Extending a port: add the method to the interface here, implement it in
// the production adapter and in internal/fake. Keep each port cohesive; add a
// new port only for a genuinely separate outside dependency.
package app

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Version is the MoonLink version. Release builds override it with
// -ldflags "-X github.com/yersonargotev/moonlink/internal/app.Version=v1.2.3".
var Version = "dev"

// GitHub is the port to the GitHub API (projects, items, pull requests,
// mutations). Every call names the Auth it is made as, so each request uses
// the token of the profile that owns the organization. Feature tickets add
// methods as needed.
type GitHub interface {
	// OrgAccess reports whether auth can read org's Projects, telling SAML
	// SSO enforcement apart from other failures.
	OrgAccess(ctx context.Context, auth Auth, org string) (OrgAccess, error)
	// Organizations lists the logins of the organizations auth's account
	// belongs to.
	Organizations(ctx context.Context, auth Auth) ([]string, error)
	// SSHKeys lists the SSH keys auth's account has for one use
	// (authentication or signing). Each use needs its own token scope, so
	// one can be listed while the other fails.
	SSHKeys(ctx context.Context, auth Auth, use SSHKeyType) ([]SSHKey, error)
	// Projects lists every Project (v2) owned by owner, an organization or
	// user login, that auth can read, including closed ones.
	Projects(ctx context.Context, auth Auth, owner string) ([]Project, error)
	// Board fetches project owner/number with its Status field and every
	// non-archived issue and pull request item, in project order. Draft
	// issues and redacted items are left out. With WithRelated it also
	// reads the related pull requests (Board.Related), which costs further
	// requests; with WithoutRelated it leaves them empty.
	Board(ctx context.Context, auth Auth, owner string, number int, related RelatedPulls) (Board, error)
	// MyWork searches all of GitHub for auth's user's items under the
	// mine scope: issues and pull requests assigned to them, pull requests
	// they authored, and open pull requests with a review request for them
	// by name. Items carry the fields a Board item does, without project
	// fields (ID, Status). Search results may hold more than that (search
	// does not tell a review request to a team apart from one to the user,
	// for one); the caller keeps the items board.Mine selects. Closed items
	// are the most recent MyWorkClosedCap of each kind.
	MyWork(ctx context.Context, auth Auth, state StateFilter) (MyWork, error)
	// Item fetches issue or pull request repo#number ("<owner>/<name>")
	// with the same fields as a Board item, Kind telling which it is.
	// Project fields (ID, Status) are left empty.
	Item(ctx context.Context, auth Auth, repo string, number int) (Item, error)
	// RepoItems fetches repository repo's ("<owner>/<name>") open issues
	// and open pull requests, with the same fields as Item, each kind most
	// recently updated first and cut at limit, and how many of each kind
	// are open.
	RepoItems(ctx context.Context, auth Auth, repo string, limit int) (RepoItems, error)
	// AddSubIssue makes the issue with node ID subIssueID a sub-issue of
	// the issue with node ID parentID (addSubIssue). It never replaces an
	// existing parent: GitHub refuses a sub-issue that already has one.
	AddSubIssue(ctx context.Context, auth Auth, parentID, subIssueID string) error
	// AddAssignee assigns login to the issue or pull request with node ID
	// assignableID and returns its assignees afterwards. Assigning someone
	// already assigned is not an error.
	AddAssignee(ctx context.Context, auth Auth, assignableID, login string) ([]string, error)
	// RemoveAssignee unassigns login from the issue or pull request with
	// node ID assignableID and returns its assignees afterwards.
	// Unassigning someone not assigned is not an error.
	RemoveAssignee(ctx context.Context, auth Auth, assignableID, login string) ([]string, error)
	// AddComment posts body as a comment on the issue or pull request with
	// node ID subjectID and returns the new comment: its ID, URL, creation
	// time, and body. Author is left empty; the caller knows whose token
	// posted it.
	AddComment(ctx context.Context, auth Auth, subjectID, body string) (Message, error)
	// SetItemStatus sets a project item's Status single-select field to
	// one of its options (updateProjectV2ItemFieldValue).
	SetItemStatus(ctx context.Context, auth Auth, c StatusChange) error
	// CreateIssue opens an issue in repository n.Repo, assigned to
	// n.Assignees (logins), and returns it as an Item without project
	// fields (no ID or Status).
	CreateIssue(ctx context.Context, auth Auth, n NewIssue) (Item, error)
	// AddToProject adds the issue or pull request contentID to project
	// projectID and returns the project item ID (PVTI_...).
	AddToProject(ctx context.Context, auth Auth, projectID, contentID string) (string, error)
	// Repositories lists the "<owner>/<name>" of every non-archived
	// repository owned by owner (an organization or user login) that auth
	// can read, sorted by name.
	Repositories(ctx context.Context, auth Auth, owner string) ([]string, error)
	// LinkRepo links repository repo ("<owner>/<name>") to project
	// projectID (linkProjectV2ToRepository).
	LinkRepo(ctx context.Context, auth Auth, projectID, repo string) error
	// UnlinkRepo unlinks repository repo ("<owner>/<name>") from project
	// projectID (unlinkProjectV2FromRepository).
	UnlinkRepo(ctx context.Context, auth Auth, projectID, repo string) error
	// Conversation fetches the conversation of issue or pull request
	// repo#number ("<owner>/<name>"), whole (every page) and in order.
	Conversation(ctx context.Context, auth Auth, repo string, number int) (Conversation, error)
}

// Conversation is an item's description followed by its entries in the
// order they were written (by CreatedAt).
type Conversation struct {
	Kind        ItemKind
	Title       string
	URL         string
	Labels      Labels // in GitHub's order; nil when none
	State       ItemState
	Checks      Checks  // open pull requests only; "" when none
	Conflict    bool    // open pull requests only
	Description Message // the item's own body, author, and times
	Entries     []Entry
}

// DescriptionAndEntries are the description, as an entry, then the
// entries in order: what a conversation shows, top to bottom.
func (c Conversation) DescriptionAndEntries() []Entry {
	return append([]Entry{{Message: c.Description}}, c.Entries...)
}

// Entry is one entry of a Conversation after the description: a comment,
// or on a pull request a review. A review's Message is its body (maybe
// empty), and its CreatedAt is when it was submitted.
type Entry struct {
	Message
	Review *Review // nil for a comment
}

// ReviewThreads are the review threads e opened: none unless a review.
func (e Entry) ReviewThreads() []ReviewThread {
	if e.Review == nil {
		return nil
	}
	return e.Review.ReviewThreads
}

// Review is what a review entry adds to its message: its verdict and the
// review threads it opened, in the order they were opened.
type Review struct {
	State         ReviewState
	ReviewThreads []ReviewThread
}

// ReviewThread is a review thread: the comments anchored to one place in a
// pull request's diff. Comments[0] opened it; the rest are its replies in
// order, however long after they were written (replies have no replies).
type ReviewThread struct {
	ID        string // node ID
	Path      string
	Line      int    // the commented line, or a range's last; 0 on a whole file
	StartLine int    // a range's first line; 0 unless it spans lines
	Side      string // the diff side: LEFT (the old code) or RIGHT
	Resolved  bool
	Outdated  bool   // the code changed since: Line is where it was
	DiffHunk  string // the diff up to the commented line
	Comments  []Message
}

// Anchor is where the review thread points: "path:line", "path:start-end" for a
// range, or "path" for a comment on the whole file.
func (t ReviewThread) Anchor() string {
	switch {
	case t.Line == 0:
		return t.Path
	case t.StartLine != 0 && t.StartLine != t.Line:
		return fmt.Sprintf("%s:%d-%d", t.Path, t.StartLine, t.Line)
	}
	return fmt.Sprintf("%s:%d", t.Path, t.Line)
}

// FoldedByDefault reports whether the review thread starts folded: resolved and
// outdated ones do, so open feedback stands out.
func (t ReviewThread) FoldedByDefault() bool { return t.Resolved || t.Outdated }

// ReviewState is a review's verdict, as GitHub's PullRequestReviewState
// spells it. Pending (unsubmitted) reviews are never entries.
type ReviewState string

const (
	ReviewApproved         ReviewState = "APPROVED"
	ReviewChangesRequested ReviewState = "CHANGES_REQUESTED"
	ReviewCommented        ReviewState = "COMMENTED"
	ReviewDismissed        ReviewState = "DISMISSED"
	ReviewPending          ReviewState = "PENDING"
)

// Label is the verdict as shown to people: "approved", "changes
// requested", "commented", or "dismissed".
func (s ReviewState) Label() string {
	return strings.ToLower(strings.ReplaceAll(string(s), "_", " "))
}

// Message is the authored text of a description or an entry.
type Message struct {
	ID          string // node ID
	Author      string // login; "ghost" for a deleted account
	Association Association
	CreatedAt   time.Time
	Edited      bool
	Body        string // raw Markdown
	// BodyHTML is Body as GitHub renders it (bodyHTML): unsanitized HTML,
	// which only the desktop app shows, after sanitizing it.
	BodyHTML string
	URL      string

	// Hidden is set on a comment GitHub hid (minimized), HiddenReason
	// then as GitHub reports it: "off-topic", "spam", "outdated", ...
	// (maybe ""). A description is never hidden.
	Hidden       bool
	HiddenReason string
	Reactions    []Reaction // those given at least once, in GitHub's order
}

// HiddenLabel is how a hidden message is named: "hidden: <reason>", or
// "hidden" when GitHub gave no reason.
func (m Message) HiddenLabel() string {
	if m.HiddenReason == "" {
		return "hidden"
	}
	return "hidden: " + m.HiddenReason
}

// ReactionSummary is the message's reactions as one line, each emoji with
// how many gave it, two spaces apart ("👍 3  🎉 1"), or "" without any.
func (m Message) ReactionSummary() string {
	parts := make([]string, len(m.Reactions))
	for i, r := range m.Reactions {
		parts[i] = fmt.Sprintf("%s %d", r.Content.Emoji(), r.Count)
	}
	return strings.Join(parts, "  ")
}

// Reaction is how many people (reactors) gave a message one reaction.
type Reaction struct {
	Content ReactionContent
	Count   int
}

// ReactionContent is a reaction as GitHub's ReactionContent spells it:
// THUMBS_UP, THUMBS_DOWN, LAUGH, HOORAY, CONFUSED, HEART, ROCKET, or EYES.
type ReactionContent string

// reactionEmoji are the emoji GitHub shows for each reaction.
var reactionEmoji = map[ReactionContent]string{
	"THUMBS_UP": "👍", "THUMBS_DOWN": "👎", "LAUGH": "😄", "HOORAY": "🎉",
	"CONFUSED": "😕", "HEART": "❤️", "ROCKET": "🚀", "EYES": "👀",
}

// Emoji is the reaction's emoji, or its name in lowercase for one
// GitHub may add later.
func (c ReactionContent) Emoji() string {
	if e, ok := reactionEmoji[c]; ok {
		return e
	}
	return strings.ToLower(string(c))
}

// Association is a message author's association with the repository, as
// GitHub's CommentAuthorAssociation spells it: OWNER, MEMBER,
// COLLABORATOR, CONTRIBUTOR, FIRST_TIME_CONTRIBUTOR, FIRST_TIMER,
// MANNEQUIN, or NONE.
type Association string

// Label is the association as shown to people: lowercase words
// ("owner", "first-time contributor"), or "" for NONE.
func (a Association) Label() string {
	switch a {
	case "", "NONE":
		return ""
	case "FIRST_TIME_CONTRIBUTOR":
		return "first-time contributor"
	case "FIRST_TIMER":
		return "first-timer"
	}
	return strings.ToLower(strings.ReplaceAll(string(a), "_", " "))
}

// StateFilter selects items by whether they are open, for the searches of
// the GitHub port.
type StateFilter string

const (
	OpenItems   StateFilter = "open"
	ClosedItems StateFilter = "closed" // closed issues, and closed or merged pull requests
	AllItems    StateFilter = "all"
)

// MyWorkClosedCap is how many of the most recently updated closed issues,
// and of the closed or merged pull requests, GitHub.MyWork returns.
const MyWorkClosedCap = 100

// MyWork is the outcome of GitHub.MyWork: the items found, most recently
// updated first, and whether the search found more than it returned (Cut).
type MyWork struct {
	Items []Item
	Cut   bool
}

// NewIssue is the input of GitHub.CreateIssue.
type NewIssue struct {
	Repo      string // "<owner>/<name>"
	Title     string
	Body      string
	Assignees []string // logins
}

// StatusChange names a project item's new Status option: node IDs of the
// project, the item, and the Status field, plus the short option ID.
type StatusChange struct {
	ProjectID string
	ItemID    string
	FieldID   string
	OptionID  string
}

// RelatedPulls says whether GitHub.Board reads the related pull requests.
type RelatedPulls bool

const (
	WithRelated    RelatedPulls = true
	WithoutRelated RelatedPulls = false
)

// Board is a project with its Status field and its items: everything the
// Issues, PRs, and Today views and the item mutations need.
type Board struct {
	Project Project
	Status  StatusField // zero when the project has no "Status" single-select field
	Linked  []string    // linked repositories, "<owner>/<name>", sorted
	Items   []Item
	// Related are the related pull requests: not items of the project, but
	// closing one of its issues or open in a repository of its items. They
	// have no project fields (ID, Status); open ones come first, then the
	// most recently updated. Empty when the board was read WithoutRelated.
	Related []Item
}

// StatusField is a project's "Status" single-select field.
type StatusField struct {
	ID      string // field node ID (PVTSSF_...), needed by mutations
	Options []StatusOption
}

// StatusOption is one choice of a StatusField. ID is a short option ID,
// not a node ID.
type StatusOption struct {
	ID   string
	Name string
}

// ItemKind tells issues and pull requests apart.
type ItemKind string

const (
	KindIssue       ItemKind = "issue"
	KindPullRequest ItemKind = "pull_request"
)

// Name is how the user reads kind k: "issue" or "pull request".
func (k ItemKind) Name() string {
	if k == KindPullRequest {
		return "pull request"
	}
	return "issue"
}

// Noun is k's Name with its article: "an issue" or "a pull request".
func (k ItemKind) Noun() string {
	if k == KindPullRequest {
		return "a pull request"
	}
	return "an issue"
}

// Command is the CLI command group for items of kind k: "issue" or "pr".
func (k ItemKind) Command() string {
	if k == KindPullRequest {
		return "pr"
	}
	return "issue"
}

// RepoItems are a repository's open issues and pull requests as GitHub.RepoItems
// reads them: Items holds at most its limit of each kind, out of the
// OpenCounts.
type RepoItems struct {
	Items []Item // issues, then pull requests, each most recently updated first
	OpenCounts
}

// OpenCounts are how many issues and pull requests are open in a
// repository.
type OpenCounts struct {
	Issues       int
	PullRequests int
}

// Total is how many items of kind k are open in the repository.
func (c OpenCounts) Total(k ItemKind) int {
	if k == KindPullRequest {
		return c.PullRequests
	}
	return c.Issues
}

// ItemState is an item's lifecycle state on GitHub (not its project Status).
type ItemState string

const (
	StateOpen   ItemState = "open"
	StateClosed ItemState = "closed"
	StateMerged ItemState = "merged" // pull requests only
)

// Item is an issue or pull request in a project. Repo and Number identify
// its content; ID and ContentID are the node IDs mutations need.
type Item struct {
	ID             string // project item node ID (PVTI_...)
	ContentID      string // issue or pull request node ID (I_... / PR_...)
	Kind           ItemKind
	Repo           string // "<owner>/<name>"
	Number         int
	Title          string
	URL            string
	State          ItemState
	Draft          bool   // pull requests only
	ReviewDecision string // pull requests: APPROVED, CHANGES_REQUESTED, REVIEW_REQUIRED, or ""
	Status         string // project Status option name; "" when unset
	StatusOptionID string
	Author         string
	Assignees      []string
	ReviewRequests []string // pull requests: logins of the users whose review is requested; requests to teams are left out
	Comments       int
	Branches       []string         // linked branches (issues) or the head branch (pull requests)
	PullRequests   []PullRef        // pull requests that close the issue
	Parent         *IssueRef        // issues: the parent issue, possibly in another repository; nil when none
	SubIssues      SubIssueProgress // issues: sub-issue progress as GitHub reports it; zero when none
	Labels         Labels           // in GitHub's order; nil when none
	Checks         Checks           // open pull requests: their Checks; "" when none
	Conflict       bool             // open pull requests: GitHub reports a Conflict with the base branch
	ClosedAt       time.Time        // zero when open
	MergedAt       time.Time        // zero unless merged
	UpdatedAt      time.Time
}

// Checks is the outcome of the status checks on an open pull request's
// latest commit: ChecksPassing, ChecksFailing, ChecksPending, or "" when it
// has none. Merged and closed pull requests, and issues, have none.
type Checks string

const (
	ChecksPassing Checks = "passing"
	ChecksFailing Checks = "failing"
	ChecksPending Checks = "pending"
)

// ChecksFromRollup maps GitHub's status check rollup state to Checks:
// SUCCESS is passing, FAILURE and ERROR are failing, PENDING and EXPECTED
// are pending, and no rollup ("") is none.
func ChecksFromRollup(state string) Checks {
	switch state {
	case "SUCCESS":
		return ChecksPassing
	case "FAILURE", "ERROR":
		return ChecksFailing
	case "PENDING", "EXPECTED":
		return ChecksPending
	}
	return ""
}

// ChecksCell is the value of a pull request's checks cell: its worst
// signal, a Conflict before its Checks, or "" when it has neither.
type ChecksCell string

// The checks cells. ChecksCellConflict is the widest.
const (
	ChecksCellPassing  = ChecksCell(ChecksPassing)
	ChecksCellPending  = ChecksCell(ChecksPending)
	ChecksCellFailing  = ChecksCell(ChecksFailing)
	ChecksCellConflict = ChecksCell("conflict")
)

// ChecksCell is the checks cell of an open pull request, drafts included:
// ChecksCellConflict when it has a Conflict, else its Checks. Issues and
// merged or closed pull requests have "".
func (i Item) ChecksCell() ChecksCell {
	if !i.OpenPullRequest() {
		return ""
	}
	if i.Conflict {
		return ChecksCellConflict
	}
	return ChecksCell(i.Checks)
}

// openPullRequest reports whether an item of kind in state is an open pull
// request, a draft included: the only kind of item with Checks and a
// Conflict.
func openPullRequest(kind ItemKind, state ItemState) bool {
	return kind == KindPullRequest && state == StateOpen
}

// OpenPullRequest reports whether i is an open pull request, a draft
// included.
func (i Item) OpenPullRequest() bool { return openPullRequest(i.Kind, i.State) }

// OpenPullRequest reports whether c is an open pull request's, a draft's
// included.
func (c Conversation) OpenPullRequest() bool { return openPullRequest(c.Kind, c.State) }

// Label is a GitHub label on an issue or pull request.
type Label struct {
	Name  string
	Color string // GitHub's 6-digit hex color, without '#', e.g. "d73a4a"
}

// Labels are an issue's or pull request's Labels, in GitHub's order.
type Labels []Label

// Names is the Labels' names, in order; nil when none.
func (ls Labels) Names() []string {
	var names []string
	for _, l := range ls {
		names = append(names, l.Name)
	}
	return names
}

// InProject reports whether i is an item of a project, not one of its
// related pull requests (Board.Related) or an issue read on its own.
func (i Item) InProject() bool { return i.ID != "" }

// Key is the item's "<owner>/<repo>#<number>".
func (i Item) Key() string { return fmt.Sprintf("%s#%d", i.Repo, i.Number) }

// ParseItemRef parses an item Key, "<owner>/<repo>#<number>", into repo
// ("<owner>/<repo>") and number.
func ParseItemRef(ref string) (repo string, number int, err error) {
	repo, num, ok := strings.Cut(ref, "#")
	owner, name, slash := strings.Cut(repo, "/")
	n, convErr := strconv.Atoi(num)
	if !ok || !slash || owner == "" || name == "" || strings.Contains(name, "/") || convErr != nil || n <= 0 {
		return "", 0, fmt.Errorf("invalid item %q: want <owner>/<repo>#<number>, e.g. acme/web#18", ref)
	}
	return repo, n, nil
}

// AssignedTo reports whether login is among the assignees. Logins compare
// case-insensitively, as on GitHub.
func (i Item) AssignedTo(login string) bool {
	return slices.ContainsFunc(i.Assignees, func(a string) bool { return strings.EqualFold(a, login) })
}

// ReviewRequestedFrom reports whether i is an open pull request with a
// review request for login. GitHub keeps a request nobody answered on a
// merged or closed pull request; that one no longer asks for a review.
// Logins compare case-insensitively, as on GitHub.
func (i Item) ReviewRequestedFrom(login string) bool {
	return i.State == StateOpen &&
		slices.ContainsFunc(i.ReviewRequests, func(r string) bool { return strings.EqualFold(r, login) })
}

// NoStatus is how an unset project Status is shown to people.
const NoStatus = "No status"

// StatusLabel is the project Status as shown to people: its name, or
// NoStatus when unset.
func (i Item) StatusLabel() string {
	if i.Status == "" {
		return NoStatus
	}
	return i.Status
}

// StateLabel is the state as shown to people: "draft" for an open draft pull
// request, otherwise the State ("open", "closed", "merged").
func (i Item) StateLabel() string {
	if i.Draft && i.State == StateOpen {
		return "draft"
	}
	return string(i.State)
}

// The review labels: how a pull request's review is shown to people.
const (
	ReviewLabelApproved = "approved"
	ReviewLabelChanges  = "changes" // changes requested
	ReviewLabelRequired = "review"  // review required
	// ReviewRequested is how a review request for the profile's user is
	// shown: the review label of the pull request and its marker in Today.
	// It is the widest review label.
	ReviewRequested = "requested"
)

// ReviewLabel is a pull request's review as shown to the user:
// ReviewRequested when it has a review request for them, else its review
// decision (ReviewLabelApproved, ReviewLabelChanges, ReviewLabelRequired),
// or "" when there is none.
func (i Item) ReviewLabel(user string) string {
	if i.ReviewRequestedFrom(user) {
		return ReviewRequested
	}
	switch i.ReviewDecision {
	case "APPROVED":
		return ReviewLabelApproved
	case "CHANGES_REQUESTED":
		return ReviewLabelChanges
	case "REVIEW_REQUIRED":
		return ReviewLabelRequired
	}
	return ""
}

// StatusGroup is the Today group a project Status option maps to.
type StatusGroup string

const (
	GroupInProgress StatusGroup = "in_progress"
	GroupUpNext     StatusGroup = "up_next"
	GroupDone       StatusGroup = "done"
)

// StatusGroups are the groups in display order.
var StatusGroups = []StatusGroup{GroupInProgress, GroupUpNext, GroupDone}

// PullRef points at a pull request linked to an issue.
type PullRef struct {
	Repo   string
	Number int
	URL    string
	State  ItemState // "" in a cache written before it was recorded
}

// Key is the pull request's "<owner>/<repo>#<number>".
func (p PullRef) Key() string { return fmt.Sprintf("%s#%d", p.Repo, p.Number) }

// IssueRef names an issue by repository and number. The issue need not be
// an item of the project.
type IssueRef struct {
	Repo   string // "<owner>/<name>"
	Number int
}

// Key is the issue's "<owner>/<repo>#<number>".
func (r IssueRef) Key() string { return fmt.Sprintf("%s#%d", r.Repo, r.Number) }

// SubIssueProgress is how many of an issue's sub-issues are closed out of
// the total, counting sub-issues outside the project.
type SubIssueProgress struct {
	Completed int
	Total     int
}

// String is "<completed>/<total>".
func (p SubIssueProgress) String() string { return fmt.Sprintf("%d/%d", p.Completed, p.Total) }

// Project is a GitHub Project (v2), owned by an organization or a user.
// Owner and Number identify it on its host.
type Project struct {
	ID     string // node ID (PVT_...), needed by mutations
	Owner  string
	Number int
	Title  string
	URL    string
	Closed bool
}

// SSHKey is a public key registered on a GitHub account.
type SSHKey struct {
	Key  string     // "<type> <base64>", without a comment
	Type SSHKeyType // what GitHub uses the key for
}

// SSHKeyType is what GitHub uses an SSH key for.
type SSHKeyType string

const (
	SSHKeyAuthentication SSHKeyType = "authentication"
	SSHKeySigning        SSHKeyType = "signing"
)

// Auth is who a GitHub request is made as: a host and that account's token.
type Auth struct {
	Host  string
	Token string
}

// ScopeError is a GitHub request refused because Auth's token lacks an
// OAuth scope. It replaces GitHub's own text, which repeats one long
// sentence per requested field; Err keeps that original error.
type ScopeError struct {
	Scope string // the scope GitHub asks for, e.g. "read:project"
	Err   error
}

func (e *ScopeError) Error() string {
	return fmt.Sprintf("token lacks the %s scope; run \"moonlink doctor\" for the fix", e.Scope)
}

func (e *ScopeError) Unwrap() error { return e.Err }

// OrgAccess is the outcome of GitHub.OrgAccess.
type OrgAccess string

const (
	OrgAccessOK          OrgAccess = "ok"
	OrgAccessSSORequired OrgAccess = "sso_required" // token not authorized for the org's SAML SSO
	OrgAccessNotFound    OrgAccess = "not_found"    // no such org, or not visible to the token
)

// System is the port to the local machine: a filesystem rooted at a
// configurable home directory and a runner for external commands
// (gh, git, ssh-keygen, ssh-add).
type System interface {
	// Platform is the operating system as runtime.GOOS spells it ("darwin",
	// "linux", "windows"). Per-OS behavior branches on it.
	Platform() string
	// Home is the user's home directory. All file access is rooted here.
	Home() string
	// Getenv returns the environment variable key, or "" when unset.
	Getenv(key string) string
	// ConfigDir is the user config directory (os.UserConfigDir in
	// production). MoonLink's config lives in ConfigDir()/moonlink.
	ConfigDir() string
	// CacheDir is the user cache directory (os.UserCacheDir in
	// production). MoonLink's cache lives in CacheDir()/moonlink.
	CacheDir() string
	// ReadFile reads the named file. A missing file yields an error
	// matching fs.ErrNotExist.
	ReadFile(name string) ([]byte, error)
	// ReadDir lists the named directory, sorted by file name. A missing
	// directory yields an error matching fs.ErrNotExist.
	ReadDir(name string) ([]fs.DirEntry, error)
	// WriteFile replaces the named file with data, creating parent
	// directories as needed. Production writes atomically (temp + rename).
	WriteFile(name string, data []byte, perm fs.FileMode) error
	// MkdirAll creates the directory path and any missing parents.
	MkdirAll(path string, perm fs.FileMode) error
	// Remove deletes the named file or empty directory.
	Remove(name string) error
	// OpenBrowser opens url in the user's web browser.
	OpenBrowser(url string) error
	// CopyToClipboard puts text on the local machine's clipboard with the
	// OS tools (pbcopy, wl-copy/xclip/xsel, the Windows API). It fails when
	// none is available.
	CopyToClipboard(text string) error
	// Exec runs c, which may add environment variables or take over the
	// terminal. It returns standard output, or nil for an interactive
	// command.
	Exec(ctx context.Context, c Command) ([]byte, error)
}

// Command is an external command for System.Exec.
type Command struct {
	Name string
	Args []string
	// Env holds extra KEY=VALUE variables on top of the inherited
	// environment. It may carry secrets, so String leaves it out.
	Env []string
	// Interactive commands are attached to the user's terminal so they can
	// prompt, for example ssh-keygen asking for a passphrase.
	Interactive bool
}

// String is the command line, without Env.
func (c Command) String() string {
	return strings.TrimSpace(c.Name + " " + strings.Join(c.Args, " "))
}

// Clock is the port to the current time and to timers, so tests drive
// time-based behavior (automatic refresh) without waiting.
type Clock interface {
	Now() time.Time
	// After sends the current time on the returned channel once d has
	// elapsed, like time.After.
	After(d time.Duration) <-chan time.Time
}

// App is the wired application shared by the CLI and the TUI: the adapters
// of its three ports.
type App struct {
	GitHub GitHub
	System System
	Clock  Clock
}
