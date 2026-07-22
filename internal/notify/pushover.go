package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Pushover length limits (see https://pushover.net/api#limits).
const (
	pushoverTitleMax = 250
	pushoverMsgMax   = 1024
)

const pushoverEndpoint = "https://api.pushover.net/1/messages.json"

// PushoverConfig holds the credentials and behavior knobs for the Pushover
// transport.
type PushoverConfig struct {
	Token  string // application API token
	User   string // user or group key
	Device string // optional target device name

	// HTML enables light HTML styling of the message body (bold/colored header).
	HTML bool

	// Emergency (priority 2) requires a retry interval and an expiry.
	EmergencyRetry  time.Duration
	EmergencyExpire time.Duration

	// Endpoint overrides the API URL (for tests). Empty uses the real endpoint.
	Endpoint string
	// Client overrides the HTTP client (for tests). Nil uses a default.
	Client *http.Client
}

// Pushover is the default Transport, delivering via the Pushover push service.
type Pushover struct {
	cfg    PushoverConfig
	client *http.Client
}

// NewPushover constructs a Pushover transport, applying sensible defaults for
// any unset emergency parameters.
func NewPushover(cfg PushoverConfig) *Pushover {
	if cfg.EmergencyRetry <= 0 {
		cfg.EmergencyRetry = 30 * time.Second
	}
	if cfg.EmergencyExpire <= 0 {
		cfg.EmergencyExpire = time.Hour
	}
	if cfg.Endpoint == "" {
		cfg.Endpoint = pushoverEndpoint
	}
	client := cfg.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	return &Pushover{cfg: cfg, client: client}
}

// Name identifies this transport.
func (p *Pushover) Name() string { return "pushover" }

// Send delivers m via the Pushover API.
func (p *Pushover) Send(ctx context.Context, m *Message) error {
	if p.cfg.Token == "" || p.cfg.User == "" {
		return Permanent(fmt.Errorf("pushover: missing credentials (set token and user via config file or PUSHOVER_TOKEN/PUSHOVER_USER)"))
	}

	form := url.Values{}
	form.Set("token", p.cfg.Token)
	form.Set("user", p.cfg.User)
	if p.cfg.Device != "" {
		form.Set("device", p.cfg.Device)
	}
	form.Set("title", truncateRunes(m.Title, pushoverTitleMax))
	form.Set("priority", fmt.Sprintf("%d", int(m.Priority)))
	form.Set("timestamp", fmt.Sprintf("%d", m.Timestamp.Unix()))

	if p.cfg.HTML {
		form.Set("html", "1")
		form.Set("message", p.renderHTML(m))
	} else {
		form.Set("message", truncateRunes(nonEmpty(m.Body), pushoverMsgMax))
	}

	if m.Priority == PriorityEmergency {
		form.Set("retry", fmt.Sprintf("%d", int(p.cfg.EmergencyRetry.Seconds())))
		form.Set("expire", fmt.Sprintf("%d", int(p.cfg.EmergencyExpire.Seconds())))
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.cfg.Endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("pushover: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))

	var parsed struct {
		Status int      `json:"status"`
		Errors []string `json:"errors"`
	}
	_ = json.Unmarshal(body, &parsed)

	if resp.StatusCode == http.StatusOK && parsed.Status == 1 {
		return nil
	}
	var rerr error
	if len(parsed.Errors) > 0 {
		rerr = fmt.Errorf("pushover: %s (http %d)", strings.Join(parsed.Errors, "; "), resp.StatusCode)
	} else {
		rerr = fmt.Errorf("pushover: unexpected response (http %d)", resp.StatusCode)
	}
	// 4xx responses indicate a client-side problem (bad token/user, invalid
	// request) that retrying will not fix.
	if resp.StatusCode >= 400 && resp.StatusCode < 500 {
		return Permanent(rerr)
	}
	return rerr
}

// renderHTML builds the HTML message body: a Kind-derived colored bold header
// followed by the escaped, truncated body.
func (p *Pushover) renderHTML(m *Message) string {
	var header string
	switch m.Kind {
	case KindFailure:
		header = `<b><font color="#d33333">✖ ` + "Failed</font></b>"
	case KindAlert:
		if m.Priority == PriorityEmergency {
			header = `<b><font color="#d33333">▲ ` + "Critical alert</font></b>"
		} else {
			header = `<b><font color="#e08000">▲ ` + "Alert</font></b>"
		}
	default:
		header = `<b><font color="#2e8b57">✓ ` + "Done</font></b>"
	}

	body := truncateRunes(m.Body, pushoverMsgMax-len(header)-8)
	escaped := html.EscapeString(body)
	if strings.TrimSpace(body) == "" {
		return header
	}
	return header + "\n" + escaped
}

func nonEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "(no output)"
	}
	return s
}

// truncateRunes shortens s to at most max runes, appending an ellipsis marker
// when it had to cut. It counts runes so multibyte output stays valid.
func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 1 {
		return string(r[:max])
	}
	return string(r[:max-1]) + "…"
}
