//go:build windows

package ui

import (
	"os"

	"golang.org/x/sys/windows"
)

// enableWindowsVT turns on ENABLE_VIRTUAL_TERMINAL_PROCESSING so that ANSI
// escape codes render as color on modern Windows consoles.
func enableWindowsVT() {
	for _, f := range []*os.File{os.Stdout, os.Stderr} {
		handle := windows.Handle(f.Fd())
		var mode uint32
		if err := windows.GetConsoleMode(handle, &mode); err != nil {
			continue
		}
		_ = windows.SetConsoleMode(handle, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING)
	}
}
