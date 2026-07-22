//go:build !windows

package runner

import (
	"errors"
	"os/exec"
	"syscall"
)

// interpretExit converts a Wait error into a shell-style exit code. On Unix a
// command killed by signal N conventionally exits 128+N, which is what a shell
// would report, preserving transparency.
func interpretExit(err error) (int, bool) {
	if err == nil {
		return 0, false
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok {
			if ws.Signaled() {
				return 128 + int(ws.Signal()), true
			}
			return ws.ExitStatus(), false
		}
		return ee.ExitCode(), false
	}
	return -1, false
}
