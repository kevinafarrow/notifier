// Package ui provides terminal color helpers with cross-platform, auto-detected
// enablement. Color follows the conventions users expect from tools like bat:
// on by default, disabled when output is not a TTY, and overridable via the
// --color flag, NO_COLOR, and FORCE_COLOR.
package ui

import (
	"os"
	"strings"
	"sync"

	"golang.org/x/term"
)

// Mode controls color output.
type Mode int

const (
	// ModeAuto enables color only when the destination is a terminal.
	ModeAuto Mode = iota
	// ModeAlways forces color on regardless of destination.
	ModeAlways
	// ModeNever disables color.
	ModeNever
)

// ParseMode converts a --color flag value into a Mode. Unknown values fall back
// to auto.
func ParseMode(s string) Mode {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "always", "force", "yes", "on":
		return ModeAlways
	case "never", "none", "no", "off":
		return ModeNever
	default:
		return ModeAuto
	}
}

var (
	mu           sync.RWMutex
	stdoutColor  bool
	stderrColor  bool
	configuredTo Mode = ModeAuto
)

// Configure sets the global color policy based on the requested mode and the
// environment. It should be called once during startup, after flags are parsed.
func Configure(mode Mode) {
	mu.Lock()
	defer mu.Unlock()
	configuredTo = mode
	stdoutColor = resolve(mode, os.Stdout)
	stderrColor = resolve(mode, os.Stderr)
	if stdoutColor || stderrColor {
		enableWindowsVT()
	}
}

// resolve decides whether color should be active for a given file under a mode,
// honoring NO_COLOR (disable) and FORCE_COLOR (enable) per the de-facto specs.
func resolve(mode Mode, f *os.File) bool {
	switch mode {
	case ModeNever:
		return false
	case ModeAlways:
		return true
	default: // ModeAuto
		if _, ok := os.LookupEnv("NO_COLOR"); ok {
			return false
		}
		if v, ok := os.LookupEnv("FORCE_COLOR"); ok && v != "0" && v != "false" {
			return true
		}
		return term.IsTerminal(int(f.Fd()))
	}
}

// StdoutEnabled reports whether color should be written to stdout.
func StdoutEnabled() bool {
	mu.RLock()
	defer mu.RUnlock()
	return stdoutColor
}

// StderrEnabled reports whether color should be written to stderr.
func StderrEnabled() bool {
	mu.RLock()
	defer mu.RUnlock()
	return stderrColor
}

// ANSI escape codes.
const (
	reset     = "\x1b[0m"
	boldSeq   = "\x1b[1m"
	dimSeq    = "\x1b[2m"
	redSeq    = "\x1b[31m"
	greenSeq  = "\x1b[32m"
	yellowSeq = "\x1b[33m"
	blueSeq   = "\x1b[34m"
	cyanSeq   = "\x1b[36m"
	graySeq   = "\x1b[90m"
)

func wrap(enabled bool, seq, s string) string {
	if !enabled {
		return s
	}
	return seq + s + reset
}

// The following helpers colorize for stderr, which is where notifier writes its
// own status/diagnostic output. Use the *Out variants for stdout.

func Red(s string) string    { return wrap(StderrEnabled(), redSeq, s) }
func Green(s string) string  { return wrap(StderrEnabled(), greenSeq, s) }
func Yellow(s string) string { return wrap(StderrEnabled(), yellowSeq, s) }
func Blue(s string) string   { return wrap(StderrEnabled(), blueSeq, s) }
func Cyan(s string) string   { return wrap(StderrEnabled(), cyanSeq, s) }
func Gray(s string) string   { return wrap(StderrEnabled(), graySeq, s) }
func Bold(s string) string   { return wrap(StderrEnabled(), boldSeq, s) }
func Dim(s string) string    { return wrap(StderrEnabled(), dimSeq, s) }

// BoldRed and similar combined helpers apply two attributes at once.
func BoldRed(s string) string   { return wrap(StderrEnabled(), boldSeq+redSeq, s) }
func BoldGreen(s string) string { return wrap(StderrEnabled(), boldSeq+greenSeq, s) }
