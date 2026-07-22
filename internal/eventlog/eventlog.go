// Package eventlog writes notifier's local, structured JSONL event log: a
// timeline of runs, alert matches, and delivery outcomes used for engagement
// records and delivery debugging. Writes are best-effort and never disrupt the
// wrapped command.
package eventlog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Event is a single log record. Fields are omitted when empty to keep lines
// compact and readable.
type Event struct {
	Time      string   `json:"time"`
	Type      string   `json:"type"`
	Host      string   `json:"host,omitempty"`
	Name      string   `json:"name,omitempty"`
	Command   []string `json:"command,omitempty"`
	ExitCode  *int     `json:"exit_code,omitempty"`
	Duration  string   `json:"duration,omitempty"`
	Pattern   string   `json:"pattern,omitempty"`
	Line      string   `json:"line,omitempty"`
	Count     int      `json:"count,omitempty"`
	Priority  string   `json:"priority,omitempty"`
	Watchdog  string   `json:"watchdog,omitempty"`
	Transport string   `json:"transport,omitempty"`
	Delivered *bool    `json:"delivered,omitempty"`
	Attempts  int      `json:"attempts,omitempty"`
	Title     string   `json:"title,omitempty"`
	Error     string   `json:"error,omitempty"`
}

// Event type constants.
const (
	TypeRunStart  = "run_start"
	TypeRunEnd    = "run_end"
	TypeAlert     = "alert"
	TypeWatchdog  = "watchdog"
	TypeDelivery  = "delivery"
	TypeSend      = "send"
	TypeUndeliver = "undelivered"
)

// Logger appends events to a JSONL file, rotating it when it grows too large.
type Logger struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	enabled  bool
}

// New returns a Logger. When enabled is false, all writes are no-ops.
func New(path string, maxBytes int64, enabled bool) *Logger {
	return &Logger{path: path, maxBytes: maxBytes, enabled: enabled}
}

// Log appends e to the log. It is best-effort: any error (including a disabled
// logger) is silently ignored so logging can never interfere with the run.
func (l *Logger) Log(e Event) {
	if l == nil || !l.enabled || l.path == "" {
		return
	}
	if e.Time == "" {
		e.Time = time.Now().Format(time.RFC3339)
	}
	line, err := json.Marshal(e)
	if err != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(l.path), 0o700); err != nil {
		return
	}
	l.rotateIfNeeded()

	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(line, '\n'))
}

// rotateIfNeeded renames the log to a single ".1" backup once it exceeds the
// size cap. Caller must hold the mutex.
func (l *Logger) rotateIfNeeded() {
	if l.maxBytes <= 0 {
		return
	}
	info, err := os.Stat(l.path)
	if err != nil || info.Size() < l.maxBytes {
		return
	}
	_ = os.Rename(l.path, l.path+".1")
}

// IntPtr is a helper for setting the optional ExitCode field.
func IntPtr(i int) *int { return &i }

// BoolPtr is a helper for setting the optional Delivered field.
func BoolPtr(b bool) *bool { return &b }
