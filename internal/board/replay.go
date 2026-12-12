package board

import (
	"slices"
	"strings"
)

// Replay keeps a user's local edits visible over the boards as fetched. A
// local edit is a mutation's effect shown before GitHub data reflects it (an
// optimistic Status, a just-created issue). Snapshot is Base with the edits
// replayed over it, so a refresh that lands meanwhile cannot clobber them.
// An edit holds while its mutation is pending, and after success until a
// refresh started after the success lands; a failed mutation drops it,
// which reverts it.
//
// A Replay is a value: copies share nothing a method changes, so a copy can
// be read while the original moves on (a refresh running in the
// background reads Base). It is not safe for concurrent use; callers on
// several goroutines must serialize its methods.
type Replay struct {
	base  Snapshot // every pinned project's and repository's board as fetched
	snap  Snapshot // base with the edits applied
	edits []edit
	last  int // id of the last edit
	gen   int // generation of the last refresh started
}

type edit struct {
	id    int
	ref   string
	apply func(Board) Board
	until int // refresh generation that supersedes it; 0 while pending
}

// NewReplay returns a Replay over base (a cached snapshot, say) with no
// edits and no refresh started.
func NewReplay(base Snapshot) Replay {
	return Replay{base: base, snap: base}
}

// Snapshot is what views show: Base with the local edits applied.
func (r Replay) Snapshot() Snapshot { return r.snap }

// Base is every board as last fetched, without the edits; a refresh passes
// it to Refresh as the previous snapshot.
func (r Replay) Base() Snapshot { return r.base }

// Edit shows apply on the board whose Ref is ref (a project's
// "<owner>/<number>" or a pinned repository's "<owner>/<name>", compared
// case-insensitively), or with ref "" on the My work of every profile, and
// returns the edit's id for Settle. The edit is pending until settled.
func (r *Replay) Edit(ref string, apply func(Board) Board) int {
	r.last++
	r.edits = append(slices.Clone(r.edits), edit{id: r.last, ref: ref, apply: apply})
	r.rebuild()
	return r.last
}

// Settle records the outcome of edit id's mutation: on success the edit
// holds until a refresh started after now lands; on failure it is dropped.
func (r *Replay) Settle(id int, ok bool) {
	edits := slices.Clone(r.edits)
	i := slices.IndexFunc(edits, func(e edit) bool { return e.id == id })
	if i < 0 {
		return
	}
	if ok {
		edits[i].until = r.gen + 1 // the next refresh to start
	} else {
		edits = slices.Delete(edits, i, i+1)
	}
	r.edits = edits
	r.rebuild()
}

// StartRefresh records that a refresh starts and returns its generation,
// which Refreshed takes back when it lands.
func (r *Replay) StartRefresh() int {
	r.gen++
	return r.gen
}

// Generation is the generation of the last refresh started, 0 if none.
func (r Replay) Generation() int { return r.gen }

// Refreshed takes the snapshot of the refresh of generation gen as the new
// base and forgets the edits it already reflects.
func (r *Replay) Refreshed(gen int, s Snapshot) {
	r.base = s
	r.edits = slices.DeleteFunc(slices.Clone(r.edits), func(e edit) bool { return e.until != 0 && gen >= e.until })
	r.rebuild()
}

// rebuild recomputes snap from base and the edits. It copies the boards
// slices because a running refresh may be reading base.
func (r *Replay) rebuild() {
	boards, repos, work := slices.Clone(r.base.Boards), slices.Clone(r.base.Repos), slices.Clone(r.base.MyWork)
	for _, e := range r.edits {
		for _, bs := range [][]Board{boards, repos} {
			for i, b := range bs {
				if strings.EqualFold(b.Ref(), e.ref) {
					bs[i] = e.apply(b)
				}
			}
		}
		for i, w := range work {
			if strings.EqualFold(w.Ref(), e.ref) {
				work[i].Board = e.apply(w.Board)
			}
		}
	}
	r.snap = Snapshot{Boards: boards, Repos: repos, MyWork: work}
}
