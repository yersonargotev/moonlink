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
	"github.com/moonlink-cli/moonlink/internal/system"
)

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	a := app.New(app.Deps{
		GitHub: nil, // the go-gh adapter is wired once the port gains methods
		System: system.NewOS(home),
		Clock:  system.Clock{},
	})
	code := cli.Run(ctx, a, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
