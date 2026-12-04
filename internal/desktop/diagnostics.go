package desktop

import (
	"context"
	"strings"

	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/doctor"
)

// CopyDiagnostics puts the `moonlink doctor` report on the clipboard, for
// Help → Copy Diagnostics, so the user can attach it to a bug report.
// Nothing leaves the machine. Without a config it copies the error
// `moonlink doctor` prints instead.
func (s *Service) CopyDiagnostics(ctx context.Context) error {
	return s.app.System.CopyToClipboard(s.diagnostics(ctx))
}

func (s *Service) diagnostics(ctx context.Context) string {
	cfg, err := config.Load(s.app.System)
	if err != nil {
		return "Error: " + err.Error() + "\n"
	}
	var b strings.Builder
	_ = doctor.Run(ctx, s.app, cfg).WriteText(&b) // a strings.Builder does not fail
	return b.String()
}
