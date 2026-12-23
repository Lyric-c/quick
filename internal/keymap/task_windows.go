//go:build windows

package keymap

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"quick/internal/applog"
	"quick/internal/winapi"
)

const taskName = "QuickKeymapEngine"

// LocalEngine represents a launcher-spawned non-elevated keyboard engine.
type LocalEngine struct {
	cmd  *exec.Cmd
	done chan struct{}
}

// Done reports when the engine process exits.
func (e *LocalEngine) Done() <-chan struct{} { return e.done }

// Stop asks the engine to release active keys and exit gracefully,
// falling back to Kill if it does not terminate in time.
func (e *LocalEngine) Stop() {
	if e == nil || e.cmd == nil || e.cmd.Process == nil {
		return
	}
	select {
	case <-e.done:
		return
	default:
	}
	ShutdownRunningEngine()
	timer := time.NewTimer(250 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-e.done:
		return
	case <-timer.C:
		_ = e.cmd.Process.Kill()
	}
}

// StartLocalEngine starts quick.exe --keymap-engine as a hidden child process.
func StartLocalEngine() (*LocalEngine, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(exe, "--keymap-engine")
	cmd.Dir = filepath.Dir(exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	e := &LocalEngine{cmd: cmd, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		close(e.done)
	}()
	return e, nil
}

// EngineRunning reports whether a keyboard engine hidden window currently exists.
func EngineRunning() bool {
	return engineWindowExists()
}

func runHidden(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("%s %s: %w (%s)", name, strings.Join(args, " "), err, msg)
		}
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

// TaskInstalled reports whether the elevated-logon scheduled task exists.
func TaskInstalled() bool {
	return runHidden("schtasks.exe", "/Query", "/TN", taskName) == nil
}

// StartTaskEngine triggers the scheduled task if installed.
func StartTaskEngine() error {
	return runHidden("schtasks.exe", "/Run", "/TN", taskName)
}

func InstallElevatedTask() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		return err
	}
	taskCmd := fmt.Sprintf(`"%s" --keymap-engine --cover-elevated`, exe)
	if err := runHidden(
		"schtasks.exe", "/Create", "/F",
		"/TN", taskName,
		"/TR", taskCmd,
		"/SC", "ONLOGON",
		"/RL", "HIGHEST",
	); err != nil {
		return err
	}
	if err := StartTaskEngine(); err != nil {
		applog.Warnf("Quick keymap: start scheduled engine failed: %v", err)
	}
	return nil
}

func waitForEngineExit(timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for engineWindowExists() {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
	return true
}

func RemoveElevatedTask() error {
	installed := TaskInstalled()
	if installed {
		if err := runHidden("schtasks.exe", "/End", "/TN", taskName); err != nil {
			applog.Warnf("Quick keymap: end scheduled task failed: %v", err)
		}
	}
	// The task engine may have been started independently or survive /End briefly;
	// it runs elevated, so this elevated helper is the right place to terminate it.
	if engineWindowExists() && !waitForEngineExit(1500*time.Millisecond) {
		if pid, ok := engineProcessID(); ok {
			if err := runHidden("taskkill.exe", "/F", "/PID", fmt.Sprintf("%d", pid)); err != nil {
				applog.Warnf("Quick keymap: stop engine pid %d failed: %v", pid, err)
			}
		}
		waitForEngineExit(2 * time.Second)
	}
	var delErr error
	if installed {
		delErr = runHidden("schtasks.exe", "/Delete", "/TN", taskName, "/F")
	}
	if engineWindowExists() {
		return fmt.Errorf("keymap engine still running after task removal")
	}
	return delErr
}

// RunTaskCommand implements the elevated helper mode --keymap-task install|remove.
func RunTaskCommand(action string) error {
	switch action {
	case "install":
		return InstallElevatedTask()
	case "remove":
		return RemoveElevatedTask()
	default:
		return fmt.Errorf("unknown keymap task action %q", action)
	}
}

// RequestTaskChange launches the elevated helper and waits for it to finish.
func RequestTaskChange(action string, timeout time.Duration) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		return err
	}
	return winapi.RunAsAdminWait(exe, "--keymap-task "+action, timeout)
}
