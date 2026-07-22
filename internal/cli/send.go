package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/kevinafarrow/notifier/internal/eventlog"
	"github.com/kevinafarrow/notifier/internal/notify"
	"github.com/kevinafarrow/notifier/internal/ui"
)

// runSend implements: notifier send [flags] "message".
func runSend(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("notifier send", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { printSendHelp() }

	var (
		common      commonOpts
		priorityStr string
	)
	registerCommon(fs, &common)
	fs.StringVar(&priorityStr, "priority", "normal", "priority: lowest|low|normal|high|critical")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	message := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if message == "" {
		fmt.Fprintln(os.Stderr, ui.Red("error: ")+`no message given. Usage: notifier send "message"`)
		return 2
	}

	a, err := buildApp(ctx, common)
	if err != nil {
		fmt.Fprintln(os.Stderr, ui.Red("error: ")+err.Error())
		return 1
	}

	prio := parsePriority(priorityStr)
	kind := notify.KindInfo
	status := "✎ note"
	switch prio {
	case notify.PriorityEmergency:
		kind, status = notify.KindAlert, "⚠ CRITICAL"
	case notify.PriorityHigh:
		kind, status = notify.KindAlert, "⚠ alert"
	}

	m := &notify.Message{Title: a.title(status), Body: message, Priority: prio, Kind: kind}
	delivered := a.dispatcher.Notify(ctx, m)
	a.logger.Log(eventlog.Event{
		Type: eventlog.TypeSend, Host: a.host, Name: a.name,
		Priority: prio.String(), Title: m.Title, Delivered: eventlog.BoolPtr(delivered),
	})
	if !delivered {
		return 1
	}
	fmt.Fprintln(os.Stderr, ui.Green("✓ ")+"sent")
	return 0
}

// parsePriority maps a user-facing priority word (or numeric level) to a
// notify.Priority, defaulting to Normal.
func parsePriority(s string) notify.Priority {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "lowest", "-2":
		return notify.PriorityLowest
	case "low", "-1":
		return notify.PriorityLow
	case "high", "1":
		return notify.PriorityHigh
	case "critical", "emergency", "2":
		return notify.PriorityEmergency
	default:
		return notify.PriorityNormal
	}
}
