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
// for a browser to drive.
package main

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/yersonargotev/moonlink/desktop"
	"github.com/yersonargotev/moonlink/internal/app"
	idesktop "github.com/yersonargotev/moonlink/internal/desktop"
	"github.com/yersonargotev/moonlink/internal/github"
	"github.com/yersonargotev/moonlink/internal/system"
)

func main() {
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
	if gh := idesktop.ResolveGH(context.Background(), sys); gh != "" {
		sys.UseGH(gh)
	}
	a := &app.App{GitHub: github.New(), System: sys, Clock: system.Clock{}}

	port := 0 // Wails' default
	if p := os.Getenv("MOONLINK_DESKTOP_PORT"); p != "" {
		if port, err = strconv.Atoi(p); err != nil {
			return fmt.Errorf("MOONLINK_DESKTOP_PORT: %w", err)
		}
	}
	wails := application.New(application.Options{
		Name:        "MoonLink",
		Description: "GitHub Projects across your accounts",
		Services:    []application.Service{application.NewService(idesktop.New(a))},
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(desktop.Assets())},
		Mac:         application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		Server:      application.ServerOptions{Port: port},
	})
	wails.Menu.SetApplicationMenu(menu(wails))
	wails.Window.NewWithOptions(application.WebviewWindowOptions{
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
	})
	return wails.Run()
}
