package cli

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/kevinafarrow/notifier/internal/config"
	"github.com/kevinafarrow/notifier/internal/ui"
)

// runInit writes a config file, prompting for Pushover credentials when they are
// not supplied via flags and stdin is interactive.
func runInit(_ context.Context, args []string) int {
	fs := flag.NewFlagSet("notifier init", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { printInitHelp() }

	var configPath, token, user, device string
	var force bool
	fs.StringVar(&configPath, "config", "", "path to config file (default: platform config dir)")
	fs.StringVar(&token, "token", "", "Pushover application API token")
	fs.StringVar(&user, "user", "", "Pushover user or group key")
	fs.StringVar(&device, "device", "", "optional Pushover device name")
	fs.BoolVar(&force, "force", false, "overwrite an existing config file")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	ui.Configure(ui.ModeAuto)

	path := configPath
	if path == "" {
		p, err := config.DefaultConfigPath()
		if err != nil {
			fmt.Fprintln(os.Stderr, ui.Red("error: ")+err.Error())
			return 1
		}
		path = p
	}

	if _, err := os.Stat(path); err == nil && !force {
		fmt.Fprintln(os.Stderr, ui.Red("error: ")+fmt.Sprintf("config already exists at %s (use --force to overwrite)", path))
		return 1
	}

	reader := bufio.NewReader(os.Stdin)
	if token == "" {
		token = prompt(reader, "Pushover application API token")
	}
	if user == "" {
		user = prompt(reader, "Pushover user/group key")
	}
	if token == "" || user == "" {
		fmt.Fprintln(os.Stderr, ui.Red("error: ")+"both a token and a user key are required")
		return 1
	}

	cfg := config.New(path)
	cfg.Pushover.Token = token
	cfg.Pushover.User = user
	cfg.Pushover.Device = device
	if err := cfg.Save(); err != nil {
		fmt.Fprintln(os.Stderr, ui.Red("error: ")+err.Error())
		return 1
	}

	fmt.Fprintln(os.Stderr, ui.Green("✓ ")+"wrote "+ui.Bold(path)+ui.Dim(" (mode 0600)"))
	fmt.Fprintln(os.Stderr, ui.Dim("  next: ")+"notifier test")
	return 0
}

// prompt reads a single trimmed line from the reader, echoing a label to stderr.
func prompt(r *bufio.Reader, label string) string {
	fmt.Fprint(os.Stderr, ui.Cyan(label+": "))
	line, _ := r.ReadString('\n')
	return strings.TrimSpace(line)
}
