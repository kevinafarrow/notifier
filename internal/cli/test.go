package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/kevinafarrow/notifier/internal/notify"
	"github.com/kevinafarrow/notifier/internal/ui"
)

// runTest sends a single test notification to verify credentials and network
// connectivity, reporting the outcome clearly.
func runTest(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("notifier test", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { printTestHelp() }

	var common commonOpts
	fs.StringVar(&common.configPath, "config", "", "path to config file (default: platform config dir)")
	fs.StringVar(&common.color, "color", "", "color output: auto|always|never")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	a, err := buildApp(ctx, common)
	if err != nil {
		fmt.Fprintln(os.Stderr, ui.Red("error: ")+err.Error())
		return 1
	}

	if a.cfg.Pushover.Token == "" || a.cfg.Pushover.User == "" {
		fmt.Fprintln(os.Stderr, ui.Red("✗ ")+"no Pushover credentials found")
		fmt.Fprintln(os.Stderr, ui.Dim("  run ")+"notifier init"+ui.Dim(" or set PUSHOVER_TOKEN and PUSHOVER_USER"))
		return 1
	}

	// For test we want to own the output, so silence the automatic fallback.
	a.dispatcher.Fallback = nil

	fmt.Fprintln(os.Stderr, ui.Dim("sending test notification via "+a.dispatcher.TransportName()+"…"))
	m := &notify.Message{
		Title:    a.title("notifier test"),
		Body:     "If you can read this on your phone, notifier is configured correctly. ✓",
		Priority: notify.PriorityNormal,
		Kind:     notify.KindInfo,
	}

	tctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	if a.dispatcher.Notify(tctx, m) {
		fmt.Fprintln(os.Stderr, ui.BoldGreen("✓ delivered")+" — check your phone")
		return 0
	}
	fmt.Fprintln(os.Stderr, ui.BoldRed("✗ delivery failed")+" — check credentials and network egress (outbound 443 to api.pushover.net)")
	return 1
}
