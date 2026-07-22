package notify

import "regexp"

// ansiPattern matches ANSI/VT100 escape sequences (CSI sequences, OSC sequences,
// and lone escapes) so they can be stripped from text before it is placed into a
// notification body. Sending raw escape codes to Pushover would render as garbage.
var ansiPattern = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\a\x1b]*(?:\a|\x1b\\)|\x1b[@-Z\\-_]`)

// StripANSI removes ANSI escape sequences from s.
func StripANSI(s string) string {
	if s == "" {
		return s
	}
	return ansiPattern.ReplaceAllString(s, "")
}
