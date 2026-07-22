//go:build windows

package runner

import (
	"errors"
	"os/exec"
)

// interpretExit converts a Wait error into an exit code on Windows, which has no
// Unix-style signal semantics.
func interpretExit(err error) (int, bool) {
	if err == nil {
		return 0, false
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code := ee.ExitCode()
		return code, code == -1
	}
	return -1, false
}
