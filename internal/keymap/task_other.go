//go:build !windows

package keymap

import "time"

// LocalEngine represents a launcher-spawned keyboard engine (unsupported on non-Windows).
type LocalEngine struct{}

func (e *LocalEngine) Done() <-chan struct{} {
	ch := make(chan struct{})
	close(ch)
	return ch
}

func (e *LocalEngine) Stop() {}

func StartLocalEngine() (*LocalEngine, error)       { return nil, errUnsupported }
func EngineRunning() bool                           { return false }
func TaskInstalled() bool                           { return false }
func StartTaskEngine() error                        { return errUnsupported }
func RunTaskCommand(string) error                   { return errUnsupported }
func RequestTaskChange(string, time.Duration) error { return errUnsupported }
