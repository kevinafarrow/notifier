// Command notifier wraps a command and sends a phone notification when it
// finishes, fails, or matches a pattern in its output.
package main

import (
	"os"

	"github.com/kevinafarrow/notifier/internal/cli"
)

func main() {
	os.Exit(cli.Main())
}
