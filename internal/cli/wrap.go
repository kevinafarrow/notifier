package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/kevinafarrow/notifier/internal/alert"
	"github.com/kevinafarrow/notifier/internal/eventlog"
	"github.com/kevinafarrow/notifier/internal/notify"
	"github.com/kevinafarrow/notifier/internal/runner"
	"github.com/kevinafarrow/notifier/internal/ui"
)

// runWrap implements the default mode: notifier [flags] -- <command>.
func runWrap(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("notifier", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { printWrapHelp() }

	var (
		common        commonOpts
		noOutput      bool
		tail          int
		cooldown      time.Duration
		alerts        stringSlice
		criticals     stringSlice
		usePTY        bool
		timeout       time.Duration
		idleTimeout   time.Duration
		killOnTimeout bool
	)
	registerCommon(fs, &common)
	fs.BoolVar(&noOutput, "no-output", false, "never include command output in notifications")
	fs.IntVar(&tail, "tail", -1, "lines of output to include on failure (default from config)")
	fs.DurationVar(&cooldown, "cooldown", -1, "per-pattern alert cooldown, e.g. 60s (default from config; 0 disables)")
	fs.Var(&alerts, "alert", "regex; matching output fires a High-priority alert (repeatable)")
	fs.Var(&criticals, "alert-critical", "regex; matching output fires an Emergency alert (repeatable)")
	fs.BoolVar(&usePTY, "pty", false, "run the command under a pseudo-terminal (preserves color/interactivity; Unix only)")
	fs.DurationVar(&timeout, "timeout", 0, "wall-clock limit; notify if exceeded (0 disables)")
	fs.DurationVar(&idleTimeout, "idle-timeout", 0, "notify if no output for this long (0 disables)")
	fs.BoolVar(&killOnTimeout, "kill-on-timeout", false, "kill the command when a watchdog trips")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	command := fs.Args()
	if len(command) == 0 {
		fmt.Fprintln(os.Stderr, ui.Red("error: ")+"no command given. Usage: notifier [flags] -- <command>")
		return 2
	}

	a, err := buildApp(ctx, common)
	if err != nil {
		fmt.Fprintln(os.Stderr, ui.Red("error: ")+err.Error())
		return 1
	}

	// Resolve settings that fall back to config.
	tailN := tail
	if tailN < 0 {
		tailN = a.cfg.Defaults.Tail
	}
	cd := cooldown
	if cd < 0 {
		cd = time.Duration(a.cfg.Defaults.CooldownSeconds) * time.Second
	}

	var specs []alert.Spec
	for _, e := range alerts {
		specs = append(specs, alert.Spec{Expr: e, Priority: notify.PriorityHigh})
	}
	for _, e := range criticals {
		specs = append(specs, alert.Spec{Expr: e, Priority: notify.PriorityEmergency})
	}
	matcher, err := alert.NewMatcher(specs, cd)
	if err != nil {
		fmt.Fprintln(os.Stderr, ui.Red("error: ")+err.Error())
		return 2
	}

	a.startQueue()
	a.logger.Log(eventlog.Event{Type: eventlog.TypeRunStart, Host: a.host, Name: a.name, Command: command})

	dispatchAlert := func(ev alert.Event) {
		var body string
		if ev.Coalesced {
			body = fmt.Sprintf("pattern /%s/ matched %d more time(s)", ev.Pattern, ev.Count)
		} else {
			body = ev.Line
		}
		status := "⚠ ALERT"
		if ev.Priority == notify.PriorityEmergency {
			status = "⚠ CRITICAL"
		}
		a.enqueue(&notify.Message{
			Title:    a.title(status),
			Body:     body,
			Priority: ev.Priority,
			Kind:     notify.KindAlert,
		})
		a.logger.Log(eventlog.Event{
			Type: eventlog.TypeAlert, Host: a.host, Name: a.name,
			Pattern: ev.Pattern, Line: ev.Line, Count: ev.Count, Priority: ev.Priority.String(),
		})
	}

	dispatchWatchdog := func(kind string) {
		status := "⏱ timed out"
		desc := fmt.Sprintf("wall-clock limit %s exceeded", timeout)
		if kind == "idle" {
			status = "⏳ stalled"
			desc = fmt.Sprintf("no output for %s", idleTimeout)
		}
		a.enqueue(&notify.Message{
			Title:    a.title(status),
			Body:     fmt.Sprintf("$ %s\n%s", shellJoin(command), desc),
			Priority: notify.PriorityHigh,
			Kind:     notify.KindFailure,
		})
		a.logger.Log(eventlog.Event{Type: eventlog.TypeWatchdog, Host: a.host, Name: a.name, Watchdog: kind, Command: command})
	}

	opts := runner.Options{
		PTY:           usePTY,
		TailLines:     tailN,
		Timeout:       timeout,
		IdleTimeout:   idleTimeout,
		KillOnTimeout: killOnTimeout,
		OnLine: func(_ runner.Stream, line string) {
			for _, ev := range matcher.Feed(line) {
				dispatchAlert(ev)
			}
		},
		OnTick: func() {
			for _, ev := range matcher.Flush() {
				dispatchAlert(ev)
			}
		},
		OnWatchdog: dispatchWatchdog,
	}

	result, runErr := runner.Run(ctx, command, opts)
	if runErr != nil {
		fmt.Fprintln(os.Stderr, ui.Red("error: ")+runErr.Error())
		a.enqueue(&notify.Message{
			Title:    a.title("✗ failed to start"),
			Body:     fmt.Sprintf("$ %s\n%s", shellJoin(command), runErr.Error()),
			Priority: notify.PriorityNormal,
			Kind:     notify.KindFailure,
		})
		a.drain()
		return 127
	}

	// Emit any remaining coalesced alerts before the completion notice.
	for _, ev := range matcher.FlushAll() {
		dispatchAlert(ev)
	}

	a.enqueue(a.buildCompletion(command, result, noOutput))
	a.logger.Log(eventlog.Event{
		Type: eventlog.TypeRunEnd, Host: a.host, Name: a.name, Command: command,
		ExitCode: eventlog.IntPtr(result.ExitCode), Duration: humanDuration(result.Duration),
	})

	a.drain()
	return result.ExitCode
}

// buildCompletion constructs the end-of-run notification: a lean summary on
// success, plus a stderr-weighted output tail on failure.
func (a *app) buildCompletion(command []string, r runner.Result, noOutput bool) *notify.Message {
	success := r.ExitCode == 0
	var status string
	kind := notify.KindInfo
	if success {
		status = "✓ done"
	} else {
		status = fmt.Sprintf("✗ failed · exit %d", r.ExitCode)
		kind = notify.KindFailure
	}

	var b strings.Builder
	fmt.Fprintf(&b, "$ %s\n", shellJoin(command))
	fmt.Fprintf(&b, "exit %d · %s", r.ExitCode, humanDuration(r.Duration))
	switch {
	case r.IdleTimedOut:
		b.WriteString(" · stalled (idle)")
	case r.TimedOut:
		b.WriteString(" · timed out")
	}
	if r.Killed {
		b.WriteString(" · killed by watchdog")
	}

	if !success && !noOutput {
		lines := r.StderrTail
		if len(lines) == 0 {
			lines = r.StdoutTail
		}
		if len(lines) > 0 {
			b.WriteString("\n\n")
			b.WriteString(strings.Join(lines, "\n"))
		}
	}

	return &notify.Message{
		Title:    a.title(status),
		Body:     b.String(),
		Priority: notify.PriorityNormal,
		Kind:     kind,
	}
}
