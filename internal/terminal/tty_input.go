package terminal

import (
	"os"
	"runtime"
)

// openInteractiveInput opens the controlling terminal for reading interactive confirmations,
// even when stdin was consumed by a pipe (`cmd 2>&1 | wtf fix`).
// Returns nil and a noop closer if no interactive terminal is available.
func openInteractiveInput() (*os.File, func()) {
	if isTerminalFile(os.Stdin) {
		return os.Stdin, func() {}
	}
	ttyPath := "/dev/tty"
	if runtime.GOOS == "windows" {
		ttyPath = "CONIN$"
	}
	f, err := os.OpenFile(ttyPath, os.O_RDWR, 0)
	if err != nil {
		// Fall back to read-only open if RW fails
		f, err = os.Open(ttyPath)
		if err != nil {
			return nil, func() {}
		}
	}
	return f, func() { _ = f.Close() }
}
