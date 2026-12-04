package desktop

import "github.com/yersonargotev/moonlink/internal/board"

// Edit makes a local edit as the service's writes do, for the tests of how
// refreshes treat edits until the service has writes of its own.
func (s *Service) Edit(ref string, apply func(board.Board) board.Board) (settle func(ok bool)) {
	return s.edit(ref, apply)
}
