package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/kevinafarrow/notifier/internal/ui"
)

func h(s string) string { return ui.Bold(ui.Cyan(s)) } // section header
func f(s string) string { return ui.Green(s) }         // flag name

func printMainHelp() { writeMainHelp(os.Stderr) }

// writeMainHelp prints the overview plus the wrap-mode flags. Wrap is the
// default mode and has no subcommand name, so its flags belong on the main
// help screen; otherwise there is no obvious way to discover them.
func writeMainHelp(out io.Writer) {
	fmt.Fprintln(out, ui.Bold("notifier")+" — wrap a command and get notified on your phone when it finishes, fails, or matches a pattern.")
	fmt.Fprintln(out)
	fmt.Fprintln(out, h("USAGE"))
	fmt.Fprintln(out, "  notifier [flags] -- <command>      wrap a command (default mode)")
	fmt.Fprintln(out, "  notifier send [flags] \"message\"    fire a one-off notification")
	fmt.Fprintln(out, "  notifier init                      write the config file")
	fmt.Fprintln(out, "  notifier test                      verify credentials + connectivity")
	fmt.Fprintln(out, "  notifier version                   print version")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "Wrap-mode flags go before "+f("--")+"; everything after it is your command, passed through verbatim.")
	fmt.Fprintln(out)
	writeWrapFlags(out)
	fmt.Fprintln(out)
	fmt.Fprintln(out, h("EXAMPLES"))
	fmt.Fprintln(out, ui.Dim("  # notify when a long rsync finishes or stalls"))
	fmt.Fprintln(out, "  notifier --idle-timeout 10m -- rsync -av /src/ /dst/")
	fmt.Fprintln(out)
	fmt.Fprintln(out, ui.Dim("  # emergency alert the instant an account locks out"))
	fmt.Fprintln(out, "  notifier --alert-critical '\\[LOCKED\\]' -- python3 o365spray.py --spray ...")
	fmt.Fprintln(out)
	fmt.Fprintln(out, ui.Dim("  # fire a notification from your own bash condition"))
	fmt.Fprintln(out, "  grep -q 'done' out.txt && notifier send --priority high 'enumeration complete'")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "Run "+f("notifier send -h")+", "+f("notifier init -h")+" or "+f("notifier test -h")+" for subcommand flags.")
}

func printWrapHelp() { writeWrapHelp(os.Stderr) }

func writeWrapHelp(out io.Writer) {
	fmt.Fprintln(out, h("USAGE")+"\n  notifier [flags] -- <command>")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "Everything after "+f("--")+" is your command, passed through verbatim.")
	fmt.Fprintln(out)
	writeWrapFlags(out)
}

// redactConfigNote explains the always-on config-file counterpart to --redact.
const redactConfigNote = "also always-on: redact = ['regex', ...] under [defaults] in the config file"

func writeWrapFlags(out io.Writer) {
	fmt.Fprintln(out, h("ALERTS"))
	fmt.Fprintln(out, "  "+f("--alert")+" regex             match in output → High-priority alert (repeatable)")
	fmt.Fprintln(out, "  "+f("--alert-critical")+" regex    match in output → Emergency alert (repeatable)")
	fmt.Fprintln(out, "  "+f("--cooldown")+" dur            per-pattern cooldown, e.g. 60s (0 disables)")
	fmt.Fprintln(out)
	fmt.Fprintln(out, h("OUTPUT & IDENTITY"))
	fmt.Fprintln(out, "  "+f("--tail")+" N                  lines of output to include on failure")
	fmt.Fprintln(out, "  "+f("--no-output")+"               never include command output in notifications")
	fmt.Fprintln(out, "  "+f("--redact")+" regex            mask matches in outgoing notifications (repeatable)")
	fmt.Fprintln(out, "                            "+ui.Dim(redactConfigNote))
	fmt.Fprintln(out, "  "+f("--name")+" label              job label in the notification title")
	fmt.Fprintln(out, "  "+f("--no-hostname")+"             omit the hostname from the title")
	fmt.Fprintln(out)
	fmt.Fprintln(out, h("WATCHDOGS & I/O"))
	fmt.Fprintln(out, "  "+f("--timeout")+" dur             notify if the command runs longer than this")
	fmt.Fprintln(out, "  "+f("--idle-timeout")+" dur        notify if there's no output for this long")
	fmt.Fprintln(out, "  "+f("--kill-on-timeout")+"         kill the command when a watchdog trips")
	fmt.Fprintln(out, "  "+f("--pty")+"                     run under a pseudo-terminal (color/interactivity; Unix)")
	fmt.Fprintln(out)
	fmt.Fprintln(out, h("GENERAL"))
	fmt.Fprintln(out, "  "+f("--color")+" auto|always|never  "+f("--config")+" path   "+f("--no-log"))
	fmt.Fprintln(out, "  "+f("--debug-endpoint")+"          honor a PUSHOVER_ENDPOINT/config endpoint override (testing only)")
}

func printSendHelp() { writeSendHelp(os.Stderr) }

func writeSendHelp(out io.Writer) {
	fmt.Fprintln(out, h("USAGE")+"\n  notifier send [flags] \"message\"")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "  "+f("--priority")+" level    lowest|low|normal|high|critical (default normal)")
	fmt.Fprintln(out, "  "+f("--name")+" label       job label in the title")
	fmt.Fprintln(out, "  "+f("--redact")+" regex      mask matches before sending (repeatable)")
	fmt.Fprintln(out, "                      "+ui.Dim(redactConfigNote))
	fmt.Fprintln(out, "  "+f("--no-hostname")+"       omit the hostname   "+f("--config")+" path   "+f("--color")+" mode")
}

func printInitHelp() {
	out := os.Stderr
	fmt.Fprintln(out, h("USAGE")+"\n  notifier init [flags]")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "  "+f("--token")+" tok     Pushover application API token (prompted if omitted)")
	fmt.Fprintln(out, "  "+f("--user")+" key      Pushover user/group key (prompted if omitted)")
	fmt.Fprintln(out, "  "+f("--device")+" name   optional target device")
	fmt.Fprintln(out, "  "+f("--force")+"         overwrite an existing config   "+f("--config")+" path")
}

func printTestHelp() {
	out := os.Stderr
	fmt.Fprintln(out, h("USAGE")+"\n  notifier test [--config path] [--color mode]")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "Sends one notification to confirm credentials and outbound connectivity.")
}
