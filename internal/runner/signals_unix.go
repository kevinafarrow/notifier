//go:build !windows

package runner

import (
	"os"
	"os/signal"
	"syscall"
)

// notifySignals subscribes to the terminal signals that should be forwarded to
// the child process.
func notifySignals(ch chan<- os.Signal) {
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
}
