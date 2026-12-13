package desktop

import (
	"errors"
	"fmt"
	"strings"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/board"
	"github.com/yersonargotev/moonlink/internal/config"
)

// The kinds of Source.
const (
	SourceProject = "project" // a pinned project; Ref is its "<owner>/<number>"
	SourceRepo    = "repo"    // a pinned repository; Ref is its "<owner>/<name>"
	SourceMyWork  = "my-work" // My work of every profile; Ref is ""
)

// Source is what the lists show, as the sidebar selects it: a pinned
// project, a pinned repository, or My work (GLOSSARY.md).
type Source struct {
	Kind string `json:"kind"` // one of the Source* constants
	Ref  string `json:"ref"`
}

// errNoProject is creating an issue from My work, which has no project or
// repository to create it in; the TUI says "Select a project first".
var errNoProject = errors.New("select a project first: My work has no project or repository to create an issue in")

// view is what a call about source reads: the config, the snapshot with
// the local edits on it, and source's board (a pinned project's or
// repository's; none for My work).
type view struct {
	cfg  config.Config
	snap board.Snapshot
	src  Source
	b    board.Board
}

// view reads source, or says why it cannot be read yet: its board, or for
// My work any profile's search, is not in the snapshot.
func (s *Service) view(src Source) (view, error) {
	cfg, err := config.Load(s.app.System)
	if err != nil {
		return view{}, err
	}
	snap, failed := s.snapshotAndFailures()
	v := view{cfg: cfg, snap: snap, src: src}
	var ok bool
	switch src.Kind {
	case SourceProject:
		if v.b, ok = snap.Board(src.Ref); !ok {
			return view{}, unread("project "+src.Ref, failed[src.Ref])
		}
	case SourceRepo:
		if v.b, ok = snap.RepoBoard(src.Ref); !ok {
			return view{}, unread("repository "+src.Ref, failed[src.Ref])
		}
	case SourceMyWork:
		if len(snap.MyWork) == 0 {
			var first error
			for _, p := range cfg.Profiles {
				if err := failed[board.MyWorkKey(p)]; err != nil && first == nil {
					first = err
				}
			}
			return view{}, unread("My work", first)
		}
	default:
		return view{}, fmt.Errorf("unknown source %q", src.Kind)
	}
	return v, nil
}

// unread says what has not been read yet, and why when its read failed.
func unread(what string, err error) error {
	if err != nil {
		return fmt.Errorf("%s has not been read yet: %w", what, err)
	}
	return fmt.Errorf("%s has not been read yet", what)
}

// row is an item a list shows, with the board it is shown on: a pinned
// project's own item or related pull request on the project's board, or
// an item of a pinned repository or of My work on the board of the pinned
// project that has it, if one does, so it shows and changes its Status
// there, else on its own board. acting is the board it was listed from,
// whose profile acts on it when no profile owns its repository (the
// Acting profile: the pinned repository's, or the profile whose My work
// found it).
type row struct {
	board  board.Board
	item   app.Item
	acting board.Board
}

// row is it, listed from b, on the board it is shown on.
func (v view) row(b board.Board, it app.Item) row {
	r := row{board: b, item: it, acting: b}
	if b.Repo == nil && b.Ref() != "" { // already a project's row
		return r
	}
	if pb, pit, ok := v.snap.InProject(b.Profile.Host, it); ok {
		r.board, r.item = pb, pit
	}
	return r
}

// work are My work's open items of kind, each once, in profile order and
// then search order (board.Snapshot.Work).
func (v view) work(kind app.ItemKind) []row {
	var out []row
	for _, w := range v.snap.Work(func(board.Board) board.Query { return board.Query{Kind: kind, State: board.StateOpen} }) {
		out = append(out, v.row(w.Board, w.Item))
	}
	return out
}

// find is item or related pull request ref of the source.
func (v view) find(ref string) (row, error) {
	switch v.src.Kind {
	case SourceMyWork:
		for _, w := range v.snap.Work(func(board.Board) board.Query { return board.Query{} }) {
			if strings.EqualFold(w.Item.Key(), ref) {
				return v.row(w.Board, w.Item), nil
			}
		}
		return row{}, fmt.Errorf("%s is not in My work", ref)
	case SourceRepo:
		if it, ok := v.b.Find(ref); ok {
			return v.row(v.b, it), nil
		}
		return row{}, fmt.Errorf("%s is not an open item of %s", ref, v.b.Ref())
	}
	it, err := v.b.Content(ref)
	if err != nil {
		return row{}, err
	}
	return v.row(v.b, it), nil
}

// project is the pinned project whose Status r shows, "" when its item is
// in none (a related pull request, or an item outside every pinned
// project).
func (r row) project() string {
	if r.board.Repo != nil || !r.item.InProject() {
		return ""
	}
	return r.board.Ref()
}

// profile is the profile r is read as in My work's lists, "" elsewhere.
func (v view) profile(r row) string {
	if v.src.Kind != SourceMyWork {
		return ""
	}
	return r.board.Profile.Name
}

// actingProfile is the profile that acts on r: the profile that owns its
// repository, else the profile its list was read as.
func (v view) actingProfile(r row) config.Profile {
	owner, _, _ := strings.Cut(r.item.Repo, "/")
	prof, _ := v.cfg.RepoProfile(owner, r.acting.Profile.Name)
	return prof
}
