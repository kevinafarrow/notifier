package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/kevinafarrow/notifier/internal/notify"
)

// appendUndelivered records a notification that could not be delivered, so the
// user can recover it. Best-effort: errors are ignored (the banner already
// warned the user).
func appendUndelivered(path string, m *notify.Message, deliverErr error) {
	rec := struct {
		Time     string `json:"time"`
		Priority string `json:"priority"`
		Title    string `json:"title"`
		Body     string `json:"body"`
		Error    string `json:"error"`
	}{
		Time:     time.Now().Format(time.RFC3339),
		Priority: m.Priority.String(),
		Title:    m.Title,
		Body:     m.Body,
		Error:    deliverErr.Error(),
	}
	line, err := json.Marshal(rec)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(line, '\n'))
}
