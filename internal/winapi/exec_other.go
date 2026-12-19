//go:build !windows

package winapi

import (
	"errors"
	"time"
)

var errUnsupported = errors.New("winapi: supported on Windows only")

func ShellExecute(verb, file, args, dir string) error { return errUnsupported }
func OpenProgram(path string) error                   { return errUnsupported }
func RunAsAdmin(path, args string) error              { return errUnsupported }
func RunAsAdminWait(path, args string, timeout time.Duration) error {
	return errUnsupported
}
func OpenContainingFolder(path string) error  { return errUnsupported }
func OpenNewExplorerWindow(path string) error { return errUnsupported }
func OpenServicesMSC() error                  { return errUnsupported }
func IsElevated() bool                        { return false }
