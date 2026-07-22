// Package runner wraps a child command: it launches the process, tees output to
// the terminal while scanning each line, captures a bounded tail of stdout and
// stderr, forwards signals, and enforces optional wall-clock and idle-output
// watchdogs. It is transparent — the caller can reproduce the child's exit code.
package runner

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Stream identifies which standard stream a line came from.
type Stream int

const (
	StreamStdout Stream = iota
	StreamStderr
)

// Options configures a run.
type Options struct {
	// PTY requests a pseudo-terminal so the child believes it is interactive
	// (preserves color/progress). Unix-only; unsupported elsewhere returns an
	// error before the command starts.
	PTY bool

	// OnLine is called for every output line (both streams) as it arrives, for
	// pattern scanning. It may be called concurrently from two goroutines in
	// pipe mode, so implementations must be safe for concurrent use.
	OnLine func(stream Stream, line string)

	// OnTick is called roughly once per second while the child runs, allowing
	// the caller to flush time-based state (e.g. coalesced alerts).
	OnTick func()

	// OnWatchdog is called when a watchdog trips ("timeout" or "idle").
	OnWatchdog func(kind string)

	// TailLines is how many trailing lines of each stream to retain.
	TailLines int

	// Timeout is a wall-clock cap (0 disables).
	Timeout time.Duration
	// IdleTimeout fires when no output appears for this long (0 disables).
	IdleTimeout time.Duration
	// KillOnTimeout kills the child when a watchdog trips.
	KillOnTimeout bool

	// Stdout/Stderr/Stdin default to the process's own when nil.
	Stdout io.Writer
	Stderr io.Writer
	Stdin  io.Reader
}

// Result reports the outcome of a run.
type Result struct {
	ExitCode     int
	Signaled     bool // terminated by a signal rather than a normal exit
	Duration     time.Duration
	StdoutTail   []string
	StderrTail   []string
	TimedOut     bool
	IdleTimedOut bool
	Killed       bool
}

// Run launches argv and blocks until it completes or a watchdog kills it. A
// non-nil error indicates the command could not be started; a command that runs
// and exits non-zero is reported via Result.ExitCode with a nil error.
func Run(ctx context.Context, argv []string, opts Options) (Result, error) {
	if len(argv) == 0 {
		return Result{}, errors.New("no command specified")
	}
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	if opts.Stdin == nil {
		opts.Stdin = os.Stdin
	}
	if opts.PTY {
		return runPTY(ctx, argv, opts)
	}
	return runPipe(ctx, argv, opts)
}

func runPipe(ctx context.Context, argv []string, opts Options) (Result, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin = opts.Stdin
	setProcAttr(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return Result{}, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return Result{}, err
	}

	start := time.Now()
	if err := cmd.Start(); err != nil {
		return Result{}, err
	}

	mon := newMonitor(cmd, opts, true)
	mon.begin()

	var wg sync.WaitGroup
	outTail := newTailBuffer(opts.TailLines)
	errTail := newTailBuffer(opts.TailLines)
	wg.Add(2)
	go pump(&wg, stdout, opts.Stdout, StreamStdout, outTail, opts, mon)
	go pump(&wg, stderr, opts.Stderr, StreamStderr, errTail, opts, mon)
	wg.Wait()

	waitErr := cmd.Wait()
	mon.stop()

	code, signaled := interpretExit(waitErr)
	return Result{
		ExitCode:     code,
		Signaled:     signaled,
		Duration:     time.Since(start),
		StdoutTail:   outTail.snapshot(),
		StderrTail:   errTail.snapshot(),
		TimedOut:     mon.timedOut.Load(),
		IdleTimedOut: mon.idleTimedOut.Load(),
		Killed:       mon.killed.Load(),
	}, nil
}

// pump reads a stream line by line, writing bytes through verbatim (preserving
// any ANSI the child emitted), recording the tail, marking activity, and
// invoking OnLine for scanning.
func pump(wg *sync.WaitGroup, r io.Reader, w io.Writer, stream Stream, tail *tailBuffer, opts Options, mon *monitor) {
	defer wg.Done()
	br := bufio.NewReader(r)
	for {
		chunk, err := br.ReadString('\n')
		if len(chunk) > 0 {
			_, _ = io.WriteString(w, chunk)
			mon.markActivity()
			line := strings.TrimRight(chunk, "\r\n")
			tail.add(line)
			if opts.OnLine != nil {
				opts.OnLine(stream, line)
			}
		}
		if err != nil {
			return
		}
	}
}

// monitor runs the signal forwarding and watchdog loop for a running command.
type monitor struct {
	cmd            *exec.Cmd
	opts           Options
	forwardSignals bool

	start        time.Time
	lastActivity atomic.Int64 // unix nanos
	timedOut     atomic.Bool
	idleTimedOut atomic.Bool
	killed       atomic.Bool

	done chan struct{}
	wg   sync.WaitGroup
}

func newMonitor(cmd *exec.Cmd, opts Options, forwardSignals bool) *monitor {
	m := &monitor{cmd: cmd, opts: opts, forwardSignals: forwardSignals, start: time.Now(), done: make(chan struct{})}
	m.markActivity()
	return m
}

func (m *monitor) markActivity() { m.lastActivity.Store(time.Now().UnixNano()) }

func (m *monitor) begin() {
	m.wg.Add(1)
	go m.loop()
}

func (m *monitor) stop() {
	close(m.done)
	m.wg.Wait()
}

func (m *monitor) loop() {
	defer m.wg.Done()

	sigCh := make(chan os.Signal, 1)
	if m.forwardSignals {
		notifySignals(sigCh)
		defer signal.Stop(sigCh)
	}

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-m.done:
			return
		case s := <-sigCh:
			// Forward the terminal signal to the child's whole process group.
			signalGroup(m.cmd, s)
		case <-ticker.C:
			if m.opts.OnTick != nil {
				m.opts.OnTick()
			}
			m.checkWatchdogs()
		}
	}
}

func (m *monitor) checkWatchdogs() {
	now := time.Now()
	if m.opts.Timeout > 0 && now.Sub(m.start) >= m.opts.Timeout && m.timedOut.CompareAndSwap(false, true) {
		m.fire("timeout")
	}
	if m.opts.IdleTimeout > 0 {
		last := time.Unix(0, m.lastActivity.Load())
		if now.Sub(last) >= m.opts.IdleTimeout && m.idleTimedOut.CompareAndSwap(false, true) {
			m.fire("idle")
		}
	}
}

func (m *monitor) fire(kind string) {
	if m.opts.OnWatchdog != nil {
		m.opts.OnWatchdog(kind)
	}
	if m.opts.KillOnTimeout && m.cmd.Process != nil {
		m.killed.Store(true)
		killGroup(m.cmd)
	}
}
