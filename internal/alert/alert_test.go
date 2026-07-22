package alert

import (
	"testing"
	"time"

	"github.com/kevinafarrow/notifier/internal/notify"
)

func TestFeedFiresOnMatch(t *testing.T) {
	m, err := NewMatcher([]Spec{{Expr: `\[LOCKED\]`, Priority: notify.PriorityEmergency}}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	evs := m.Feed("user@corp [LOCKED] account disabled")
	if len(evs) != 1 {
		t.Fatalf("expected 1 event, got %d", len(evs))
	}
	if evs[0].Priority != notify.PriorityEmergency {
		t.Fatalf("wrong priority: %v", evs[0].Priority)
	}
	if m.Feed("nothing here") != nil {
		t.Fatalf("non-matching line should not fire")
	}
}

func TestCooldownCoalesces(t *testing.T) {
	m, err := NewMatcher([]Spec{{Expr: `X`, Priority: notify.PriorityHigh}}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	// Drive time manually.
	base := time.Now()
	m.now = func() time.Time { return base }

	if got := m.Feed("X1"); len(got) != 1 {
		t.Fatalf("first match should fire, got %d", len(got))
	}
	// Within cooldown: suppressed and counted.
	for i := 0; i < 5; i++ {
		if got := m.Feed("X2"); got != nil {
			t.Fatalf("within cooldown should be suppressed")
		}
	}
	// Flush before cooldown elapses: nothing yet.
	if got := m.Flush(); got != nil {
		t.Fatalf("flush before cooldown should yield nothing")
	}
	// Advance past cooldown and flush: one coalesced event with count 5.
	m.now = func() time.Time { return base.Add(2 * time.Minute) }
	got := m.Flush()
	if len(got) != 1 || !got[0].Coalesced || got[0].Count != 5 {
		t.Fatalf("expected 1 coalesced event count=5, got %+v", got)
	}
}

func TestCooldownDisabled(t *testing.T) {
	m, _ := NewMatcher([]Spec{{Expr: `Y`, Priority: notify.PriorityHigh}}, 0)
	total := 0
	for i := 0; i < 4; i++ {
		total += len(m.Feed("Y"))
	}
	if total != 4 {
		t.Fatalf("cooldown=0 should fire every match, got %d", total)
	}
}
