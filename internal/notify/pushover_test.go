package notify

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestPushoverSendFormFields(t *testing.T) {
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		got = r.PostForm
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":1,"request":"x"}`))
	}))
	defer srv.Close()

	p := NewPushover(PushoverConfig{
		Token:    "tok",
		User:     "usr",
		HTML:     true,
		Endpoint: srv.URL,
		Client:   srv.Client(),
	})

	err := p.Send(context.Background(), &Message{
		Title:    "host — ✗ failed",
		Body:     "line1\nline2",
		Priority: PriorityEmergency,
		Kind:     KindFailure,
	})
	if err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if got.Get("token") != "tok" || got.Get("user") != "usr" {
		t.Fatalf("missing credentials in form: %v", got)
	}
	if got.Get("priority") != "2" {
		t.Fatalf("expected priority 2, got %q", got.Get("priority"))
	}
	if got.Get("retry") == "" || got.Get("expire") == "" {
		t.Fatalf("emergency requires retry+expire, got retry=%q expire=%q", got.Get("retry"), got.Get("expire"))
	}
	if got.Get("html") != "1" {
		t.Fatalf("expected html=1")
	}
	if !strings.Contains(got.Get("message"), "Failed") {
		t.Fatalf("expected failure header in message, got %q", got.Get("message"))
	}
}

func TestPushoverPermanentOn4xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"status":0,"errors":["application token is invalid"]}`))
	}))
	defer srv.Close()

	p := NewPushover(PushoverConfig{Token: "bad", User: "usr", Endpoint: srv.URL, Client: srv.Client()})
	err := p.Send(context.Background(), &Message{Title: "t"})
	if err == nil {
		t.Fatal("expected error")
	}
	if !isPermanent(err) {
		t.Fatalf("4xx should be permanent, got %v", err)
	}
}

func TestPushoverMissingCredsPermanent(t *testing.T) {
	p := NewPushover(PushoverConfig{})
	err := p.Send(context.Background(), &Message{Title: "t"})
	if !isPermanent(err) {
		t.Fatalf("missing creds should be permanent, got %v", err)
	}
}

func TestPushoverDefaultsEmergency(t *testing.T) {
	p := NewPushover(PushoverConfig{Token: "a", User: "b"})
	if p.cfg.EmergencyRetry != 30*time.Second || p.cfg.EmergencyExpire != time.Hour {
		t.Fatalf("unexpected emergency defaults: %v %v", p.cfg.EmergencyRetry, p.cfg.EmergencyExpire)
	}
}
