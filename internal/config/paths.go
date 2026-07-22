package config

import (
	"os"
	"path/filepath"
	"runtime"
)

// StateDir returns the directory for notifier's local state (event log,
// undelivered-notification log). It follows XDG_STATE_HOME when set, falls back
// to ~/.local/state on Unix and LocalAppData on Windows, and ultimately to the
// config directory.
func StateDir() (string, error) {
	if v := os.Getenv("XDG_STATE_HOME"); v != "" {
		return filepath.Join(v, "notifier"), nil
	}
	home, err := os.UserHomeDir()
	if err == nil {
		switch runtime.GOOS {
		case "windows":
			if v := os.Getenv("LocalAppData"); v != "" {
				return filepath.Join(v, "notifier", "state"), nil
			}
		default:
			return filepath.Join(home, ".local", "state", "notifier"), nil
		}
	}
	// Fall back to the config directory's parent scheme.
	dir, cerr := os.UserConfigDir()
	if cerr != nil {
		return "", cerr
	}
	return filepath.Join(dir, "notifier", "state"), nil
}

// EventLogPath returns the path to the structured event log.
func EventLogPath() (string, error) {
	d, err := StateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "events.log"), nil
}

// UndeliveredLogPath returns the path to the undelivered-notification log.
func UndeliveredLogPath() (string, error) {
	d, err := StateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "undelivered.log"), nil
}
