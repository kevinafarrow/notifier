// Package alert scans streamed output lines against user-supplied regex rules
// and emits notification-worthy events, applying a per-pattern cooldown so that
// a burst of matches produces one immediate alert plus a coalesced follow-up
// rather than a storm.
package alert

import (
	"fmt"
	"regexp"
	"sync"
	"time"

	"github.com/kevinafarrow/notifier/internal/notify"
)

// Spec describes one --alert/--alert-critical rule from the command line.
type Spec struct {
	Expr     string
	Priority notify.Priority
}

// Event is an alert to be delivered. A first match is reported immediately with
// the matching Line; suppressed repeats are later reported as a Coalesced event
// carrying the count of matches that were folded together.
type Event struct {
	Pattern   string
	Priority  notify.Priority
	Line      string
	Count     int
	Coalesced bool
}

type rule struct {
	raw         string
	re          *regexp.Regexp
	priority    notify.Priority
	nextAllowed time.Time
	pending     int
}

// Matcher holds the compiled rules and their throttle state.
type Matcher struct {
	mu       sync.Mutex
	rules    []*rule
	cooldown time.Duration
	now      func() time.Time
}

// NewMatcher compiles specs into a Matcher. A cooldown <= 0 disables throttling
// (every match fires). Patterns are Go RE2; use (?i) for case-insensitivity.
func NewMatcher(specs []Spec, cooldown time.Duration) (*Matcher, error) {
	m := &Matcher{cooldown: cooldown, now: time.Now}
	for _, s := range specs {
		if s.Expr == "" {
			continue
		}
		re, err := regexp.Compile(s.Expr)
		if err != nil {
			return nil, fmt.Errorf("invalid --alert pattern %q: %w", s.Expr, err)
		}
		m.rules = append(m.rules, &rule{raw: s.Expr, re: re, priority: s.Priority})
	}
	return m, nil
}

// Active reports whether any rules are configured.
func (m *Matcher) Active() bool { return m != nil && len(m.rules) > 0 }

// Feed tests a single output line against every rule, returning the alerts that
// should fire now. Matches within a rule's cooldown window are counted for a
// later coalesced follow-up instead of firing immediately.
func (m *Matcher) Feed(line string) []Event {
	if !m.Active() {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	var events []Event
	for _, r := range m.rules {
		if !r.re.MatchString(line) {
			continue
		}
		if m.cooldown <= 0 || !now.Before(r.nextAllowed) {
			events = append(events, Event{Pattern: r.raw, Priority: r.priority, Line: line})
			r.nextAllowed = now.Add(m.cooldown)
			r.pending = 0
		} else {
			r.pending++
		}
	}
	return events
}

// Flush emits coalesced follow-ups for any rule whose cooldown has elapsed and
// which has pending (suppressed) matches. Call it periodically during the run.
func (m *Matcher) Flush() []Event {
	return m.flush(false)
}

// FlushAll emits coalesced follow-ups for every rule with pending matches,
// ignoring cooldown timing. Call it once when the run ends so nothing is lost.
func (m *Matcher) FlushAll() []Event {
	return m.flush(true)
}

func (m *Matcher) flush(force bool) []Event {
	if !m.Active() {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	var events []Event
	for _, r := range m.rules {
		if r.pending == 0 {
			continue
		}
		if !force && now.Before(r.nextAllowed) {
			continue
		}
		events = append(events, Event{
			Pattern:   r.raw,
			Priority:  r.priority,
			Count:     r.pending,
			Coalesced: true,
		})
		r.pending = 0
		r.nextAllowed = now.Add(m.cooldown)
	}
	return events
}
