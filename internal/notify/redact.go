package notify

import (
	"fmt"
	"regexp"
)

// mask is the replacement written in place of a redacted match. It is a fixed
// visual marker rather than a length-preserving blot so the reader can tell that
// redaction occurred.
const mask = "▓▓▓"

// Redactor masks matches of user-supplied patterns in outbound text. It is the
// last line of defense before client-derived data leaves the machine, so it is
// applied centrally to every notification title and body.
type Redactor struct {
	patterns []*regexp.Regexp
}

// NewRedactor compiles the given regular expressions. An error is returned for
// the first pattern that fails to compile, identifying it so the user can fix it.
func NewRedactor(exprs []string) (*Redactor, error) {
	r := &Redactor{}
	for _, e := range exprs {
		if e == "" {
			continue
		}
		re, err := regexp.Compile(e)
		if err != nil {
			return nil, fmt.Errorf("invalid --redact pattern %q: %w", e, err)
		}
		r.patterns = append(r.patterns, re)
	}
	return r, nil
}

// Apply returns s with every match of every configured pattern replaced by the
// mask. With no patterns configured it returns s unchanged.
func (r *Redactor) Apply(s string) string {
	if r == nil || len(r.patterns) == 0 || s == "" {
		return s
	}
	for _, re := range r.patterns {
		s = re.ReplaceAllString(s, mask)
	}
	return s
}
