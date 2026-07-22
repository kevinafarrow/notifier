//go:build windows

package runner

import (
	"os"
	"os/signal"
)

// notifySignals subscribes to Ctrl-C on Windows. SIGTERM/SIGHUP/SIGQUIT do not
// exist there, so only os.Interrupt is forwarded.
func notifySignals(ch chan<- os.Signal) {
	signal.Notify(ch, os.Interrupt)
}
