//go:build !windows

package keymap

import "errors"

var errUnsupported = errors.New("keymap: supported on Windows only")

// RunEngine is a no-op stub on non-Windows platforms.
func RunEngine(string, bool) error {
	return errUnsupported
}

// ShutdownRunningEngine is a no-op stub on non-Windows platforms.
func ShutdownRunningEngine() {}

// SessionShellElevated is false on non-Windows platforms.
func SessionShellElevated() bool { return false }
