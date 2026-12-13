package desktop

import (
	"context"
	"fmt"
)

// CopyTarget is a value about an item that the copy menu offers.
type CopyTarget struct {
	Label string `json:"label"` // "URL", "Reference", "Repo", "Project", or "PR <item reference>"
	Value string `json:"value"`
}

// CopyTargets is the copy menu of item ref of source, as the TUI's (y):
// its URL, item reference, repository, pinned project, and up to nine
// linked pull requests, leaving out the values it does not have (an item
// outside every pinned project has no project to copy).
func (s *Service) CopyTargets(ctx context.Context, source Source, ref string) ([]CopyTarget, error) {
	v, err := s.view(source)
	if err != nil {
		return nil, err
	}
	r, err := v.find(ref)
	if err != nil {
		return nil, err
	}
	out := []CopyTarget{}
	for _, t := range r.board.CopyTargets(r.item) {
		out = append(out, CopyTarget{Label: t.Label, Value: t.Value})
	}
	return out, nil
}

// Copy puts value on the clipboard and returns the outcome to report.
func (s *Service) Copy(ctx context.Context, value string) (string, error) {
	if err := s.app.System.CopyToClipboard(value); err != nil {
		return "", fmt.Errorf("could not copy %s: %w", value, err)
	}
	return "Copied " + value, nil
}
