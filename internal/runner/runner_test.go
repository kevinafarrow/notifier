package runner

import (
	"bytes"
	"context"
	"runtime"
	"sync"
	"testing"
)

func TestRunExitCodeAndTail(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	var out, errBuf bytes.Buffer
	var mu sync.Mutex
	var seen []string

	res, err := Run(context.Background(), []string{"sh", "-c", "echo out1; echo err1 1>&2; echo LOCKED 1>&2; exit 3"}, Options{
		Stdout:    &out,
		Stderr:    &errBuf,
		TailLines: 10,
		OnLine: func(_ Stream, line string) {
			mu.Lock()
			seen = append(seen, line)
			mu.Unlock()
		},
	})
	if err != nil {
		t.Fatalf("unexpected start error: %v", err)
	}
	if res.ExitCode != 3 {
		t.Fatalf("expected exit 3, got %d", res.ExitCode)
	}
	if !bytes.Contains(out.Bytes(), []byte("out1")) {
		t.Fatalf("stdout passthrough missing: %q", out.String())
	}
	if !bytes.Contains(errBuf.Bytes(), []byte("err1")) {
		t.Fatalf("stderr passthrough missing: %q", errBuf.String())
	}
	// stderr tail should carry the error lines.
	joined := ""
	for _, l := range res.StderrTail {
		joined += l + "\n"
	}
	if !bytes.Contains([]byte(joined), []byte("LOCKED")) {
		t.Fatalf("stderr tail missing LOCKED: %q", joined)
	}
	// OnLine should have observed every line across both streams.
	found := false
	for _, l := range seen {
		if l == "LOCKED" {
			found = true
		}
	}
	if !found {
		t.Fatalf("OnLine did not observe LOCKED; saw %v", seen)
	}
}

func TestRunStartError(t *testing.T) {
	_, err := Run(context.Background(), []string{"this-command-does-not-exist-xyz"}, Options{})
	if err == nil {
		t.Fatalf("expected start error for missing command")
	}
}
