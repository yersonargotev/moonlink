package tui

import (
	"slices"
	"strings"

	"github.com/yersonargotev/moonlink/internal/board"
)

// A local edit is a mutation's effect shown before GitHub data reflects it
// (an optimistic status, a just-created issue). m.snap is m.base (boards as
// fetched) with the edits replayed over it, so a refresh that lands
// meanwhile cannot clobber them. An edit lives while its mutation is
// pending, and after success until a refresh started after the success
// lands; a failed mutation drops it, which reverts it.
type edit struct {
	id    int
	ref   string
	apply func(board.Board) board.Board
	until int // refresh generation that supersedes it; 0 while pending
}

// addEdit shows apply on project ref's board and returns the edit's id for
// settleEdit.
func (m *Model) addEdit(ref string, apply func(board.Board) board.Board) int {
	m.lastEdit++
	m.edits = append(slices.Clone(m.edits), edit{id: m.lastEdit, ref: ref, apply: apply})
	m.rebuild()
	return m.lastEdit
}

// settleEdit records the outcome of edit id's mutation.
func (m *Model) settleEdit(id int, ok bool) {
	edits := slices.Clone(m.edits)
	i := slices.IndexFunc(edits, func(e edit) bool { return e.id == id })
	if i < 0 {
		return
	}
	if ok {
		edits[i].until = m.gen + 1 // the next refresh to start
	} else {
		edits = slices.Delete(edits, i, i+1)
	}
	m.edits = edits
	m.rebuild()
}

// dropSupersededEdits forgets edits that the refresh of generation gen
// already reflects.
func (m *Model) dropSupersededEdits(gen int) {
	m.edits = slices.DeleteFunc(slices.Clone(m.edits), func(e edit) bool { return e.until != 0 && gen >= e.until })
}

// rebuild recomputes m.snap from m.base and the edits, then m.board. It
// copies the boards slice because a running refresh may be reading m.base.
func (m *Model) rebuild() {
	boards := slices.Clone(m.base.Boards)
	for _, e := range m.edits {
		for i, b := range boards {
			if strings.EqualFold(b.Ref(), e.ref) {
				boards[i] = e.apply(b)
			}
		}
	}
	m.snap = board.Snapshot{Boards: boards}
	m.syncBoard()
}
