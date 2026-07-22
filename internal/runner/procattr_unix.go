//go:build !windows

package runner

import (
	"os"
	"os/exec"
	"syscall"
)

// setProcAttr puts the child in its own process group so that signals and kills
// can target the entire tree (child plus any grandchildren), not just the direct
// child. Without this, killing a shell leaves its children holding the output
// pipes open, delaying EOF.
func setProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// signalGroup forwards sig to the child's process group.
func signalGroup(cmd *exec.Cmd, sig os.Signal) {
	if cmd.Process == nil {
		return
	}
	ssig, ok := sig.(syscall.Signal)
	if !ok {
		_ = cmd.Process.Signal(sig)
		return
	}
	// Negative pid targets the whole group. Fall back to the process on error.
	if err := syscall.Kill(-cmd.Process.Pid, ssig); err != nil {
		_ = cmd.Process.Signal(sig)
	}
}

// killGroup force-kills the child's process group.
func killGroup(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
		_ = cmd.Process.Kill()
	}
}
