package cli

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/kevinafarrow/notifier/internal/config"
	"github.com/kevinafarrow/notifier/internal/eventlog"
	"github.com/kevinafarrow/notifier/internal/notify"
	"github.com/kevinafarrow/notifier/internal/ui"
)

// commonOpts are the settings shared by the wrap and send commands.
type commonOpts struct {
	configPath string
	color      string
	name       string
	noHostname bool
	redact     stringSlice
	noLog      bool
	// debugEndpoint opts in to honoring a non-default Pushover API endpoint
	// (PUSHOVER_ENDPOINT or `endpoint` in the config file). Testing only.
	debugEndpoint bool
}

// app bundles the resolved runtime dependencies for a command.
type app struct {
	cfg        *config.Config
	logger     *eventlog.Logger
	dispatcher *notify.Dispatcher
	host       string
	name       string
	ctx        context.Context

	queue chan *notify.Message
	wg    sync.WaitGroup
}

// buildApp resolves configuration and constructs the notification pipeline. The
// color mode is decided here (flag overrides config), so it must run before any
// colored output.
func buildApp(ctx context.Context, c commonOpts) (*app, error) {
	cfg, err := config.Load(c.configPath)
	if err != nil {
		return nil, err
	}

	colorMode := cfg.Defaults.Color
	if c.color != "" {
		colorMode = c.color
	}
	ui.Configure(ui.ParseMode(colorMode))

	// Event log.
	logPath, _ := config.EventLogPath()
	logEnabled := cfg.LogEnabled() && !c.noLog
	logger := eventlog.New(logPath, cfg.Defaults.LogMaxBytes, logEnabled)

	// Redaction: config defaults plus any per-invocation patterns.
	redactExprs := append(append([]string{}, cfg.Defaults.Redact...), c.redact...)
	redactor, err := notify.NewRedactor(redactExprs)
	if err != nil {
		return nil, err
	}

	// An overridden API endpoint redirects credentials and message contents to
	// an arbitrary URL, so a PUSHOVER_ENDPOINT/config `endpoint` value is
	// ignored — with a loud warning — unless --debug-endpoint opts in.
	endpoint := cfg.Pushover.Endpoint
	if endpoint != "" && !c.debugEndpoint {
		fmt.Fprintln(os.Stderr, ui.Yellow("warning: ")+"ignoring Pushover endpoint override "+endpoint+" (pass --debug-endpoint to honor it)")
		endpoint = ""
	}

	transport := notify.NewPushover(notify.PushoverConfig{
		Token:           cfg.Pushover.Token,
		User:            cfg.Pushover.User,
		Device:          cfg.Pushover.Device,
		HTML:            cfg.HTMLEnabled(),
		EmergencyRetry:  time.Duration(cfg.Pushover.EmergencyRetrySeconds) * time.Second,
		EmergencyExpire: time.Duration(cfg.Pushover.EmergencyExpireSeconds) * time.Second,
		Endpoint:        endpoint,
	})

	d := notify.NewDispatcher(transport, redactor, notify.DefaultRetryPolicy())

	host := ""
	if cfg.ShowHostname() && !c.noHostname {
		if h, herr := os.Hostname(); herr == nil {
			host = h
		}
	}

	a := &app{
		cfg:        cfg,
		logger:     logger,
		dispatcher: d,
		host:       host,
		name:       c.name,
		ctx:        ctx,
		queue:      make(chan *notify.Message, 256),
	}

	// Wire delivery outcomes to the event log and a loud local fallback.
	d.OnResult = a.onDeliveryResult
	d.Fallback = a.fallback

	return a, nil
}

// identityPrefix builds the "host · name" prefix for notification titles,
// omitting empty parts.
func (a *app) identityPrefix() string {
	var parts []string
	if a.host != "" {
		parts = append(parts, a.host)
	}
	if a.name != "" {
		parts = append(parts, a.name)
	}
	return strings.Join(parts, " · ")
}

// title composes a notification title from the identity prefix and a status.
func (a *app) title(status string) string {
	prefix := a.identityPrefix()
	if prefix == "" {
		return status
	}
	return prefix + " — " + status
}

// startQueue launches the background delivery worker so that notification I/O
// (which may retry over ~30s) never blocks the wrapped command's output pump.
func (a *app) startQueue() {
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		for m := range a.queue {
			mctx, cancel := context.WithTimeout(a.ctx, 60*time.Second)
			a.dispatcher.Notify(mctx, m)
			cancel()
		}
	}()
}

// enqueue submits a message for asynchronous delivery.
func (a *app) enqueue(m *notify.Message) {
	a.queue <- m
}

// drain closes the queue and waits for all pending deliveries to complete.
func (a *app) drain() {
	close(a.queue)
	a.wg.Wait()
}

func (a *app) onDeliveryResult(m *notify.Message, r notify.DeliveryResult) {
	e := eventlog.Event{
		Type:      eventlog.TypeDelivery,
		Host:      a.host,
		Name:      a.name,
		Priority:  m.Priority.String(),
		Transport: r.Transport,
		Delivered: eventlog.BoolPtr(r.Delivered),
		Attempts:  r.Attempts,
		Title:     m.Title,
	}
	if r.Err != nil {
		e.Error = r.Err.Error()
	}
	a.logger.Log(e)
}

// fallback is invoked when every delivery attempt fails. It prints a loud banner
// to stderr and appends the full intended notification to the undelivered log so
// the alert is never silently lost.
func (a *app) fallback(m *notify.Message, err error) {
	banner := ui.BoldRed("⚠ notifier: notification NOT delivered")
	fmt.Fprintln(os.Stderr, banner)
	fmt.Fprintln(os.Stderr, ui.Red("  reason: ")+err.Error())
	fmt.Fprintln(os.Stderr, ui.Red("  title:  ")+m.Title)
	if strings.TrimSpace(m.Body) != "" {
		fmt.Fprintln(os.Stderr, ui.Red("  body:   ")+firstLine(m.Body))
	}

	if path, perr := config.UndeliveredLogPath(); perr == nil {
		appendUndelivered(path, m, err)
		fmt.Fprintln(os.Stderr, ui.Dim("  saved to: "+path))
	}

	a.logger.Log(eventlog.Event{
		Type:     eventlog.TypeUndeliver,
		Host:     a.host,
		Name:     a.name,
		Priority: m.Priority.String(),
		Title:    m.Title,
		Error:    err.Error(),
	})
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i] + " …"
	}
	return s
}
