// Package config loads and resolves notifier's configuration from a TOML file
// with environment-variable overrides. Precedence (lowest to highest) is:
// file, then environment, then command-line flags (applied by the caller).
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// Config is the on-disk configuration.
type Config struct {
	Pushover Pushover `toml:"pushover"`
	Defaults Defaults `toml:"defaults"`

	// path records where this config was loaded from (or would be saved).
	path string
	// loaded reports whether a config file actually existed.
	loaded bool
}

// Pushover holds Pushover credentials and tuning.
type Pushover struct {
	Token                  string `toml:"token"`
	User                   string `toml:"user"`
	Device                 string `toml:"device"`
	EmergencyRetrySeconds  int    `toml:"emergency_retry_seconds"`
	EmergencyExpireSeconds int    `toml:"emergency_expire_seconds"`
	// Endpoint overrides the Pushover API URL; primarily for testing. Set via
	// the PUSHOVER_ENDPOINT environment variable. Because an override redirects
	// credentials and message contents, the CLI ignores it unless the
	// --debug-endpoint flag is also passed.
	Endpoint string `toml:"endpoint"`
}

// Defaults holds behavior defaults, each overridable per-invocation by a flag.
// Tri-state booleans use pointers so that "unset in file" is distinguishable
// from "explicitly false" and can fall back to the intended default.
type Defaults struct {
	Tail            int      `toml:"tail"`
	CooldownSeconds int      `toml:"cooldown_seconds"`
	Color           string   `toml:"color"`
	Redact          []string `toml:"redact"`
	ShowHostname    *bool    `toml:"show_hostname"`
	HTML            *bool    `toml:"html"`
	Log             *bool    `toml:"log"`
	LogMaxBytes     int64    `toml:"log_max_bytes"`
}

// Default values applied when the corresponding setting is unset.
const (
	DefaultTail        = 10
	DefaultCooldownSec = 60
	DefaultColor       = "auto"
	DefaultLogMaxBytes = 10 * 1024 * 1024 // 10 MiB before rotation
)

// HTMLEnabled reports whether Pushover HTML styling is on (default true).
func (c *Config) HTMLEnabled() bool { return boolOr(c.Defaults.HTML, true) }

// LogEnabled reports whether the local event log is on (default true).
func (c *Config) LogEnabled() bool { return boolOr(c.Defaults.Log, true) }

// ShowHostname reports whether the hostname is shown in notifications
// (default true).
func (c *Config) ShowHostname() bool { return boolOr(c.Defaults.ShowHostname, true) }

// Loaded reports whether a config file was found and read.
func (c *Config) Loaded() bool { return c.loaded }

// Path returns the file path associated with this config.
func (c *Config) Path() string { return c.path }

func boolOr(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

// New returns an empty Config associated with the given file path, for writing a
// fresh configuration (used by `notifier init`).
func New(path string) *Config { return &Config{path: path} }

// DefaultConfigPath returns the platform-appropriate config file location, e.g.
// ~/.config/notifier/config.toml on Linux.
func DefaultConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "notifier", "config.toml"), nil
}

// Load reads the config from path (or the default path when empty), applies
// environment overrides, and fills in defaults. A missing file is not an error:
// a usable default Config is returned with Loaded()==false.
func Load(path string) (*Config, error) {
	if path == "" {
		p, err := DefaultConfigPath()
		if err != nil {
			return nil, err
		}
		path = p
	}
	c := &Config{path: path}

	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := toml.Unmarshal(data, c); err != nil {
			return nil, fmt.Errorf("parsing %s: %w", path, err)
		}
		c.loaded = true
	case errors.Is(err, os.ErrNotExist):
		// fine: use defaults
	default:
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}

	c.path = path
	c.applyEnv()
	c.applyDefaults()
	return c, nil
}

// applyEnv overlays environment variables (higher precedence than the file).
func (c *Config) applyEnv() {
	if v := os.Getenv("PUSHOVER_TOKEN"); v != "" {
		c.Pushover.Token = v
	}
	if v := os.Getenv("PUSHOVER_USER"); v != "" {
		c.Pushover.User = v
	}
	if v := os.Getenv("PUSHOVER_DEVICE"); v != "" {
		c.Pushover.Device = v
	}
	if v := os.Getenv("PUSHOVER_ENDPOINT"); v != "" {
		c.Pushover.Endpoint = v
	}
}

// applyDefaults fills in zero-valued settings.
func (c *Config) applyDefaults() {
	if c.Defaults.Tail == 0 {
		c.Defaults.Tail = DefaultTail
	}
	if c.Defaults.CooldownSeconds == 0 {
		c.Defaults.CooldownSeconds = DefaultCooldownSec
	}
	if c.Defaults.Color == "" {
		c.Defaults.Color = DefaultColor
	}
	if c.Defaults.LogMaxBytes == 0 {
		c.Defaults.LogMaxBytes = DefaultLogMaxBytes
	}
}

// Save writes the config to its path with 0600 permissions, creating the parent
// directory (0700) as needed.
func (c *Config) Save() error {
	dir := filepath.Dir(c.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(c.path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := toml.NewEncoder(f).Encode(c); err != nil {
		return err
	}
	return nil
}
