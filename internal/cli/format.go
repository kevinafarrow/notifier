package cli

import (
	"strings"
	"time"
)

// shellJoin renders argv roughly as it would be typed, quoting args that contain
// whitespace. It is for display only, not for re-execution.
func shellJoin(argv []string) string {
	parts := make([]string, len(argv))
	for i, a := range argv {
		if a == "" || strings.ContainsAny(a, " \t\"'") {
			parts[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		} else {
			parts[i] = a
		}
	}
	return strings.Join(parts, " ")
}

// humanDuration formats a duration compactly: milliseconds under a second,
// whole seconds otherwise.
func humanDuration(d time.Duration) string {
	if d < time.Second {
		return d.Round(time.Millisecond).String()
	}
	return d.Round(time.Second).String()
}
