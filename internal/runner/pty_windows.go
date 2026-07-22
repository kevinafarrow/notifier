//go:build windows

package runner

import (
	"context"
	"errors"
)

// runPTY is unsupported on Windows in v1 (ConPTY support is planned). Callers
// should fall back to pipe mode.
func runPTY(ctx context.Context, argv []string, opts Options) (Result, error) {
	return Result{}, errors.New("--pty is not supported on Windows yet; run without it")
}
