//go:build darwin && cgo

// Command moonlink-desktop is the MoonLink desktop app (ADR 0003): a Wails
// window over the same composition root (internal/app) as the CLI and the
// TUI. It resolves gh itself, because an app opened from Finder gets a
// minimal PATH, binds internal/desktop's service, and serves the frontend
// in desktop/frontend.
//
// It needs cgo, so only macOS cgo builds include it; the CLI's
// CGO_ENABLED=0 release build does not. Build it with the production tag
// after building the frontend; with the server tag too it runs headless,
// serving the same app over HTTP on MOONLINK_DESKTOP_PORT (default 8080)
// for a browser to drive: verify-moonlink drives it with playwright-cli,
// since the Vite dev server cannot reach the bound service.
//
// Bundled as MoonLink.app, its Info.plist comes from -info-plist: bundle
// identifier io.github.yersonargotev.moonlink and app.Version, which a
// release sets with -ldflags as for the CLI.
//
// It logs to ~/Library/Logs/MoonLink (and stderr), remembers the window
// frame in Application Support/MoonLink, and its Help menu copies the
// `moonlink doctor` report. Nothing is sent anywhere: no telemetry, no
// crash reporting.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/yersonargotev/moonlink/desktop"
	"github.com/yersonargotev/moonlink/internal/app"
	idesktop "github.com/yersonargotev/moonlink/internal/desktop"
	"github.com/yersonargotev/moonlink/internal/github"
	"github.com/yersonargotev/moonlink/internal/system"
)

func main() {
	// -info-plist prints MoonLink.app's Info.plist (bundle identifier,
	// version) for whoever bundles this binary.
	if len(os.Args) == 2 && os.Args[1] == "-info-plist" {
		os.Stdout.Write(idesktop.InfoPlist(app.Version))
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func run() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	sys := system.NewOS(home, configDir, cacheDir)

	logFile, err := idesktop.OpenLog(idesktop.LogDir(sys))
	if err != nil {
		return fmt.Errorf("open the log: %w", err)
	}
	defer logFile.Close()
	logs := io.MultiWriter(logFile, os.Stderr)
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, nil)))
	slog.Info("starting", "version", app.Version)

	if gh := idesktop.ResolveGH(context.Background(), sys); gh != "" {
		sys.UseGH(gh)
		slog.Info("gh resolved", "path", gh)
	} else {
		slog.Warn("gh not found")
	}
	a := &app.App{GitHub: github.New(), System: sys, Clock: system.Clock{}}
	svc := idesktop.New(a)

	port := 0 // Wails' default
	if p := os.Getenv("MOONLINK_DESKTOP_PORT"); p != "" {
		if port, err = strconv.Atoi(p); err != nil {
			return fmt.Errorf("MOONLINK_DESKTOP_PORT: %w", err)
		}
	}
	wails := application.New(application.Options{
		Name: "MoonLink",
		// The About box shows it under the name, with the CLI's version.
		Description: "GitHub Projects across your accounts\nVersion " + app.Version,
		Services:    []application.Service{application.NewService(svc)},
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(desktop.Assets())},
		Mac:         application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		Server:      application.ServerOptions{Port: port},
		// Wails logs every asset request at Info; keep its warnings and errors.
		Logger: slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelWarn})),
		PanicHandler: func(p *application.PanicDetails) {
			slog.Error("panic", "err", p.Error, "stack", p.FullStackTrace)
		},
	})

	opts := application.WebviewWindowOptions{
		Title:     "MoonLink",
		Width:     1100,
		Height:    720,
		MinWidth:  720,
		MinHeight: 420,
		// Translucent, so the sidebar, which has no background of its own,
		// shows the window's vibrancy; the other panes paint theirs.
		BackgroundType: application.BackgroundTypeTranslucent,
		Mac: application.MacWindow{
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
			InvisibleTitleBarHeight: 52,
		},
		URL: "/",
	}
	if f, ok := idesktop.WindowFrame(sys); ok {
		// Wails v3.1.0 makes the window one point smaller than asked
		// (windowNew sizes its content view width-1 x height-1), so ask
		// for one more to get the saved frame back exactly.
		opts.Width, opts.Height = f.Width+1, f.Height+1
		// With no Screen, WindowXY places the window at the absolute
		// position that Position reports.
		opts.InitialPosition, opts.X, opts.Y = application.WindowXY, f.X, f.Y
	}
	win := wails.Window.NewWithOptions(opts)
	rememberFrame(sys, win)
	wails.Menu.SetApplicationMenu(menu(wails, win, svc))
	return wails.Run()
}

// refreshEvent is the event the View → Refresh menu item (⌘R) sends the
// frontend, which refreshes as it does on its own ⌘R.
const refreshEvent = "refresh"

// tabEvent is the event the View menu's Tab items (⌘1, ⌘2, ⌘3) send the
// frontend, with the idesktop.Tab to show.
const tabEvent = "tab"

// menu is the standard macOS menu bar with View → Refresh on ⌘R, which
// the default View menu's Reload would take to reload the page, the Tabs
// on ⌘1, ⌘2, and ⌘3, and Help → Copy Diagnostics. Its confirmations are
// sheets on win.
func menu(wails *application.App, win *application.WebviewWindow, svc *idesktop.Service) *application.Menu {
	m := application.NewMenu()
	m.AddRole(application.AppMenu)
	m.AddRole(application.FileMenu)
	m.AddRole(application.EditMenu)
	view := m.AddSubmenu("View")
	view.Add("Refresh").SetAccelerator("CmdOrCtrl+r").OnClick(func(*application.Context) {
		wails.Event.Emit(refreshEvent)
	})
	view.AddSeparator()
	for i, t := range idesktop.Tabs {
		view.Add(t.Label()).SetAccelerator(fmt.Sprintf("CmdOrCtrl+%d", i+1)).OnClick(func(*application.Context) {
			wails.Event.Emit(tabEvent, string(t))
		})
	}
	view.AddSeparator()
	view.AddRole(application.ToggleFullscreen)
	m.AddRole(application.WindowMenu)
	help := m.AddSubmenu("Help")
	help.Add("Copy Diagnostics").OnClick(func(*application.Context) {
		if err := svc.CopyDiagnostics(context.Background()); err != nil {
			slog.Error("copy diagnostics", "err", err)
			wails.Dialog.Error().SetTitle("Could not copy diagnostics").SetMessage(err.Error()).AttachToWindow(win).Show()
			return
		}
		slog.Info("diagnostics copied")
		wails.Dialog.Info().SetTitle("Diagnostics copied").
			SetMessage("The moonlink doctor report is on the clipboard. Paste it into your bug report; MoonLink sends nothing by itself.").AttachToWindow(win).Show()
	})
	return m
}

// rememberFrame saves w's frame shortly after it stops moving or
// resizing, and when it closes, so the next launch opens it there.
func rememberFrame(sys *system.OS, w *application.WebviewWindow) {
	var mu sync.Mutex
	var pending *time.Timer
	save := func() {
		x, y := w.Position()
		width, height := w.Size()
		if width <= 0 || height <= 0 {
			return
		}
		if err := idesktop.SaveWindowFrame(sys, idesktop.Frame{X: x, Y: y, Width: width, Height: height}); err != nil {
			slog.Warn("save the window frame", "err", err)
		}
	}
	later := func(*application.WindowEvent) {
		mu.Lock()
		defer mu.Unlock()
		if pending != nil {
			pending.Stop()
		}
		pending = time.AfterFunc(300*time.Millisecond, save)
	}
	w.OnWindowEvent(events.Common.WindowDidMove, later)
	w.OnWindowEvent(events.Common.WindowDidResize, later)
	w.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) { save() })
}
