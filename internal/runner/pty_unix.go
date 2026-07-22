//go:build !windows

package runner

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/term"
)

// runPTY runs the command attached to a pseudo-terminal so the child behaves as
// if talking to a real terminal (color, progress, interactivity). stdout and
// stderr are merged by the kernel PTY, so only a single combined tail is kept.
func runPTY(ctx context.Context, argv []string, opts Options) (Result, error) {
	cmd := exec.Command(argv[0], argv[1:]...)

	ptmx, err := pty.Start(cmd)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = ptmx.Close() }()

	start := time.Now()

	// Keep the PTY window size in sync with our own terminal.
	winch := make(chan os.Signal, 1)
	signal.Notify(winch, syscall.SIGWINCH)
	go func() {
		for range winch {
			_ = pty.InheritSize(os.Stdin, ptmx)
		}
	}()
	winch <- syscall.SIGWINCH // set the initial size
	defer signal.Stop(winch)

	// Put our stdin into raw mode so keystrokes pass straight through, if it is
	// a terminal.
	if f, ok := opts.Stdin.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		if oldState, serr := term.MakeRaw(int(f.Fd())); serr == nil {
			defer func() { _ = term.Restore(int(f.Fd()), oldState) }()
		}
	}

	go func() { _, _ = io.Copy(ptmx, opts.Stdin) }()

	mon := newMonitor(cmd, opts, false) // PTY line discipline delivers signals
	mon.begin()

	tail := newTailBuffer(opts.TailLines)
	br := bufio.NewReader(ptmx)
	for {
		chunk, rerr := br.ReadString('\n')
		if len(chunk) > 0 {
			_, _ = io.WriteString(opts.Stdout, chunk)
			mon.markActivity()
			line := strings.TrimRight(chunk, "\r\n")
			tail.add(line)
			if opts.OnLine != nil {
				opts.OnLine(StreamStdout, line)
			}
		}
		if rerr != nil {
			break // EOF, or EIO when the child exits
		}
	}

	waitErr := cmd.Wait()
	mon.stop()

	code, signaled := interpretExit(waitErr)
	return Result{
		ExitCode:     code,
		Signaled:     signaled,
		Duration:     time.Since(start),
		StdoutTail:   tail.snapshot(),
		TimedOut:     mon.timedOut.Load(),
		IdleTimedOut: mon.idleTimedOut.Load(),
		Killed:       mon.killed.Load(),
	}, nil
}
