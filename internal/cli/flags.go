package cli

import (
	"flag"
	"strings"
)

// registerCommon attaches the flags shared by the wrap and send commands.
func registerCommon(fs *flag.FlagSet, c *commonOpts) {
	fs.StringVar(&c.configPath, "config", "", "path to config file (default: platform config dir)")
	fs.StringVar(&c.color, "color", "", "color output: auto|always|never (default from config)")
	fs.StringVar(&c.name, "name", "", "job label shown in the notification title")
	fs.BoolVar(&c.noHostname, "no-hostname", false, "omit the hostname from the notification title")
	fs.Var(&c.redact, "redact", "regex to mask in outgoing notifications (repeatable)")
	fs.BoolVar(&c.noLog, "no-log", false, "disable the local event log for this run")
	fs.BoolVar(&c.debugEndpoint, "debug-endpoint", false, "honor a PUSHOVER_ENDPOINT/config endpoint override (testing only)")
}

// stringSlice is a flag.Value that accumulates repeated flag occurrences, used
// for repeatable flags like --alert and --redact.
type stringSlice []string

func (s *stringSlice) String() string { return strings.Join(*s, ", ") }

func (s *stringSlice) Set(v string) error {
	*s = append(*s, v)
	return nil
}
