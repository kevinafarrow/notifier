//go:build windows

package runner

import (
	"os"
	"os/exec"
)

// setProcAttr is a no-op on Windows, which lacks Unix process groups.
func setProcAttr(cmd *exec.Cmd) {}

// signalGroup forwards sig to the child process.
func signalGroup(cmd *exec.Cmd, sig os.Signal) {
	if cmd.Process != nil {
		_ = cmd.Process.Signal(sig)
	}
}

// killGroup kills the child process.
func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
