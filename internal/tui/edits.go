package tui

import "github.com/yersonargotev/moonlink/internal/board"

// addEdit shows apply on project ref's board as a local edit (see
// board.Replay) and returns the edit's id for settleEdit.
func (m *Model) addEdit(ref string, apply func(board.Board) board.Board) int {
	id := m.replay.Edit(ref, apply)
	m.syncBoard()
	return id
}

// settleEdit records the outcome of edit id's mutation: a success holds the
// edit until a refresh started after now lands, a failure reverts it.
func (m *Model) settleEdit(id int, ok bool) {
	m.replay.Settle(id, ok)
	m.syncBoard()
}
