package notify

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type mockTransport struct {
	calls     int
	failFirst int  // number of leading calls that fail
	permanent bool // failures are permanent
	last      *Message
}

func (m *mockTransport) Name() string { return "mock" }

func (m *mockTransport) Send(_ context.Context, msg *Message) error {
	m.calls++
	m.last = msg
	if m.calls <= m.failFirst {
		err := errors.New("boom")
		if m.permanent {
			return Permanent(err)
		}
		return err
	}
	return nil
}

func TestNotifyRetriesTransientThenSucceeds(t *testing.T) {
	mt := &mockTransport{failFirst: 2}
	d := NewDispatcher(mt, nil, DefaultRetryPolicy())
	d.Sleep = func(_ time.Duration) {}
	if ok := d.Notify(context.Background(), &Message{Title: "t", Body: "b"}); !ok {
		t.Fatalf("expected delivery to succeed")
	}
	if mt.calls != 3 {
		t.Fatalf("expected 3 attempts, got %d", mt.calls)
	}
}

func TestNotifyPermanentDoesNotRetry(t *testing.T) {
	mt := &mockTransport{failFirst: 5, permanent: true}
	var fellBack bool
	d := NewDispatcher(mt, nil, DefaultRetryPolicy())
	d.Sleep = func(_ time.Duration) {}
	d.Fallback = func(_ *Message, _ error) { fellBack = true }
	if ok := d.Notify(context.Background(), &Message{Title: "t"}); ok {
		t.Fatalf("expected delivery to fail")
	}
	if mt.calls != 1 {
		t.Fatalf("permanent error should not retry, got %d calls", mt.calls)
	}
	if !fellBack {
		t.Fatalf("expected fallback to be invoked")
	}
}

func TestNotifyStripsANSIAndRedacts(t *testing.T) {
	mt := &mockTransport{}
	r, err := NewRedactor([]string{`SECRET-\w+`})
	if err != nil {
		t.Fatal(err)
	}
	d := NewDispatcher(mt, r, DefaultRetryPolicy())
	d.Notify(context.Background(), &Message{
		Title: "\x1b[31mred\x1b[0m",
		Body:  "token SECRET-abc123 leaked",
	})
	if strings.Contains(mt.last.Title, "\x1b") {
		t.Fatalf("ANSI not stripped from title: %q", mt.last.Title)
	}
	if strings.Contains(mt.last.Body, "SECRET-abc123") {
		t.Fatalf("secret not redacted: %q", mt.last.Body)
	}
	if !strings.Contains(mt.last.Body, mask) {
		t.Fatalf("expected mask in body: %q", mt.last.Body)
	}
}
