// Package notify defines the notification model and delivery pipeline: message
// construction, a pluggable transport interface (Pushover is the default
// implementation), and a Dispatcher that centrally applies ANSI-stripping and
// redaction, retries with backoff, and falls back loudly on total failure.
package notify

import (
	"context"
	"errors"
	"sync/atomic"
	"time"
)

// Priority mirrors Pushover's five priority levels.
type Priority int

const (
	PriorityLowest    Priority = -2
	PriorityLow       Priority = -1
	PriorityNormal    Priority = 0
	PriorityHigh      Priority = 1
	PriorityEmergency Priority = 2
)

// String renders a priority for logs and diagnostics.
func (p Priority) String() string {
	switch p {
	case PriorityLowest:
		return "lowest"
	case PriorityLow:
		return "low"
	case PriorityHigh:
		return "high"
	case PriorityEmergency:
		return "emergency"
	default:
		return "normal"
	}
}

// Kind classifies a message so transports can style it (e.g. a red header on
// failures). It does not affect delivery, only presentation.
type Kind int

const (
	KindInfo    Kind = iota // routine / success
	KindFailure             // command exited non-zero, or a watchdog tripped
	KindAlert               // a --alert pattern matched
)

// Message is a single notification prior to transport-specific rendering. Title
// and Body are plain text; the Dispatcher strips ANSI and applies redaction to
// both before any transport sees them.
type Message struct {
	Title     string
	Body      string
	Priority  Priority
	Kind      Kind
	Timestamp time.Time
}

// Transport delivers a Message to an end user. Implementations must be safe for
// sequential use and should respect the provided context's deadline.
type Transport interface {
	// Name returns a short identifier for logs (e.g. "pushover").
	Name() string
	// Send delivers m, returning an error if delivery failed. It should return
	// a non-nil error only when a retry might help or the caller should fall
	// back; permanent misconfiguration should also error so the user learns.
	Send(ctx context.Context, m *Message) error
}

// permanentError marks a failure that retrying cannot fix (bad credentials,
// malformed request). The Dispatcher stops retrying when it sees one.
type permanentError struct{ err error }

func (p permanentError) Error() string { return p.err.Error() }
func (p permanentError) Unwrap() error { return p.err }

// Permanent wraps err to signal that delivery should not be retried.
func Permanent(err error) error { return permanentError{err} }

func isPermanent(err error) bool {
	var p permanentError
	return errors.As(err, &p)
}

// DeliveryResult reports the outcome of a Notify call for logging.
type DeliveryResult struct {
	Transport string
	Delivered bool
	Attempts  int
	Err       error
}

// RetryPolicy controls delivery retry behavior.
type RetryPolicy struct {
	// MaxAttempts is the total number of send attempts (>=1).
	MaxAttempts int
	// BaseDelay is the first backoff delay; each subsequent delay doubles.
	BaseDelay time.Duration
	// MaxDelay caps the backoff delay.
	MaxDelay time.Duration
}

// DefaultRetryPolicy retries a few times over roughly ten seconds, short enough
// that a down network does not make the wrapper linger noticeably.
func DefaultRetryPolicy() RetryPolicy {
	return RetryPolicy{MaxAttempts: 3, BaseDelay: 2 * time.Second, MaxDelay: 8 * time.Second}
}

// Dispatcher wraps a Transport with the cross-cutting concerns that must apply
// to every notification regardless of transport: ANSI stripping, redaction,
// retry with backoff, a loud local fallback, and a delivery-result hook.
type Dispatcher struct {
	transport Transport
	redactor  *Redactor
	retry     RetryPolicy

	// Fallback is invoked when all delivery attempts fail. It must not block for
	// long; typically it writes a banner to stderr and appends to a local log.
	Fallback func(m *Message, err error)
	// OnResult, if set, is invoked after every Notify with the outcome.
	OnResult func(m *Message, r DeliveryResult)
	// Sleep is overridable for tests; defaults to time.Sleep.
	Sleep func(time.Duration)

	// degraded records that the previous delivery failed all attempts. While
	// set, subsequent deliveries make a single attempt (no backoff) so that a
	// down network does not multiply the wrapper's tail latency by the number of
	// queued notifications. It clears on the next success.
	degraded atomic.Bool
}

// NewDispatcher constructs a Dispatcher. A nil redactor is treated as a no-op.
func NewDispatcher(t Transport, r *Redactor, retry RetryPolicy) *Dispatcher {
	return &Dispatcher{transport: t, redactor: r, retry: retry, Sleep: time.Sleep}
}

// TransportName returns the underlying transport's name.
func (d *Dispatcher) TransportName() string { return d.transport.Name() }

// Notify sanitizes and delivers m, retrying per the policy. It reports whether
// delivery ultimately succeeded, but never disrupts the caller: total failure is
// also surfaced via Fallback and OnResult. The provided context bounds the whole
// operation.
func (d *Dispatcher) Notify(ctx context.Context, m *Message) bool {
	if m.Timestamp.IsZero() {
		m.Timestamp = time.Now()
	}
	// Central, always-on sanitization: strip escape sequences, then redact.
	m.Title = d.redactor.Apply(StripANSI(m.Title))
	m.Body = d.redactor.Apply(StripANSI(m.Body))

	maxAttempts := d.retry.MaxAttempts
	if d.degraded.Load() {
		maxAttempts = 1 // fail fast while the transport looks unreachable
	}

	var lastErr error
	attempts := 0
	for i := 0; i < maxAttempts; i++ {
		attempts++
		if ctx.Err() != nil {
			lastErr = ctx.Err()
			break
		}
		err := d.transport.Send(ctx, m)
		if err == nil {
			d.degraded.Store(false)
			d.report(m, DeliveryResult{Transport: d.transport.Name(), Delivered: true, Attempts: attempts})
			return true
		}
		lastErr = err
		if isPermanent(err) {
			break // retrying cannot help
		}
		if i < maxAttempts-1 {
			d.Sleep(d.backoff(i))
		}
	}
	d.degraded.Store(true)
	if lastErr == nil {
		lastErr = errors.New("delivery failed")
	}
	d.report(m, DeliveryResult{Transport: d.transport.Name(), Delivered: false, Attempts: attempts, Err: lastErr})
	if d.Fallback != nil {
		d.Fallback(m, lastErr)
	}
	return false
}

func (d *Dispatcher) report(m *Message, r DeliveryResult) {
	if d.OnResult != nil {
		d.OnResult(m, r)
	}
}

// backoff returns the exponential delay for attempt i (0-based), capped.
func (d *Dispatcher) backoff(i int) time.Duration {
	delay := d.retry.BaseDelay << i
	if delay > d.retry.MaxDelay || delay <= 0 {
		delay = d.retry.MaxDelay
	}
	return delay
}
