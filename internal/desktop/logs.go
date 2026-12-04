package desktop

import (
	"os"
	"path/filepath"

	"github.com/yersonargotev/moonlink/internal/app"
)

// MaxLogSize is the size past which OpenLog starts a new log file and
// keeps the previous one as moonlink.log.1.
const MaxLogSize = 5 << 20

// LogDir is where the desktop app writes its logs, ~/Library/Logs/MoonLink.
// Logs stay on the machine: MoonLink has no telemetry and no crash
// reporting service.
func LogDir(sys app.System) string {
	return filepath.Join(sys.Home(), "Library", "Logs", "MoonLink")
}

// OpenLog opens dir/moonlink.log for appending, creating dir. When the log
// has grown past MaxLogSize, it is moved to moonlink.log.1 first,
// replacing the older one.
func OpenLog(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	name := filepath.Join(dir, "moonlink.log")
	if fi, err := os.Stat(name); err == nil && fi.Size() >= MaxLogSize {
		if err := os.Rename(name, name+".1"); err != nil {
			return nil, err
		}
	}
	return os.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
}
