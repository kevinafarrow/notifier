// Package cli implements notifier's command-line interface: top-level dispatch
// between the default wrap mode and the send/init/test subcommands.
package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/kevinafarrow/notifier/internal/ui"
)

// Version is notifier's release version. It is overridden at build time via
// -ldflags "-X github.com/kevinafarrow/notifier/internal/cli.Version=vX.Y.Z".
var Version = "dev"

// Main parses os.Args and runs the selected command, returning a process exit
// code. In wrap mode that code is the wrapped command's own exit code.
func Main() int {
	args := os.Args[1:]
	if len(args) == 0 {
		ui.Configure(ui.ModeAuto)
		printMainHelp()
		return 0
	}

	ctx := context.Background()
	switch args[0] {
	case "help", "-h", "--help":
		ui.Configure(ui.ModeAuto)
		printMainHelp()
		return 0
	case "version", "--version", "-v", "-V":
		fmt.Fprintln(os.Stderr, "notifier "+Version)
		return 0
	case "send":
		return runSend(ctx, args[1:])
	case "init":
		return runInit(ctx, args[1:])
	case "test":
		return runTest(ctx, args[1:])
	default:
		// Anything else (including a leading flag or "--") is wrap mode.
		return runWrap(ctx, args)
	}
}
