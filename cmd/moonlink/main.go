// Command moonlink is the MoonLink TUI and CLI. It wires the production
// adapters into the composition root (internal/app) and hands off to the CLI.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/cli"
	"github.com/moonlink-cli/moonlink/internal/github"
	"github.com/moonlink-cli/moonlink/internal/system"
)

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	a := app.New(app.Deps{
		GitHub: github.New(),
		System: system.NewOS(home, configDir, cacheDir),
		Clock:  system.Clock{},
	})
	code := cli.Run(ctx, a, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
