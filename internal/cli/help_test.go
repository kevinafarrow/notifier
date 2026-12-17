package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/kevinafarrow/notifier/internal/ui"
)

func helpOutput(t *testing.T, write func(*bytes.Buffer)) string {
	t.Helper()
	ui.Configure(ui.ModeNever)
	var buf bytes.Buffer
	write(&buf)
	return buf.String()
}

// Wrap mode has no subcommand name, so its flags must appear on the main
// help screen or users have no way to discover them.
func TestMainHelpListsWrapFlags(t *testing.T) {
	out := helpOutput(t, func(b *bytes.Buffer) { writeMainHelp(b) })
	for _, want := range []string{
		"--redact", "--alert", "--alert-critical", "--no-output",
		"--tail", "--timeout", "--idle-timeout", "--pty", "--no-log",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("main help missing %q", want)
		}
	}
}

func TestHelpMentionsConfigRedactList(t *testing.T) {
	cases := map[string]func(*bytes.Buffer){
		"main": func(b *bytes.Buffer) { writeMainHelp(b) },
		"wrap": func(b *bytes.Buffer) { writeWrapHelp(b) },
		"send": func(b *bytes.Buffer) { writeSendHelp(b) },
	}
	for name, write := range cases {
		out := helpOutput(t, write)
		if !strings.Contains(out, "redact = [") || !strings.Contains(out, "[defaults]") {
			t.Errorf("%s help does not mention the config-file redact list:\n%s", name, out)
		}
	}
}

// The old main help pointed at "notifier <command> -h", which does not work
// for wrap mode; make sure that dead end is gone.
func TestMainHelpDoesNotPointAtGenericCommandHelp(t *testing.T) {
	out := helpOutput(t, func(b *bytes.Buffer) { writeMainHelp(b) })
	if strings.Contains(out, "notifier <command> -h") {
		t.Error("main help still suggests 'notifier <command> -h'")
	}
}
