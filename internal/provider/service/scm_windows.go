//go:build windows

package service

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"quick/internal/winapi"
)

const startTypeCacheTTL = 5 * time.Minute

var (
	startTypeCacheMu sync.Mutex
	startTypeCache   map[string]string
	startTypeCacheAt time.Time
)

// alignedBuffer allocates a zeroed, 16-byte aligned buffer on the heap of at least minBytes.
// Keeping the backing slice alive prevents premature GC while Windows writes into it.
func alignedBuffer(minBytes int) ([]uint64, unsafe.Pointer, uint32) {
	words := (minBytes+7)/8 + 2
	backing := make([]uint64, words)
	addr := uintptr(unsafe.Pointer(&backing[0]))
	skip := int(((16 - (addr & 15)) & 15) / 8)
	ptr := unsafe.Pointer(&backing[skip])
	usableBytes := uint32((len(backing) - skip) * 8)
	return backing, ptr, usableBytes
}

// ListServices enumerates all Win32 services via Windows SCM without requiring admin rights.
func ListServices() ([]Info, error) {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT|windows.SC_MANAGER_ENUMERATE_SERVICE)
	if err != nil {
		return nil, fmt.Errorf("open service manager: %w", err)
	}
	defer windows.CloseServiceHandle(scm)

	var out []Info
	var bytesNeeded, servicesReturned, resumeHandle uint32
	bufSize := 128 * 1024

	for {
		backing, ptr, usableBytes := alignedBuffer(bufSize)
		servicesReturned = 0
		bytesNeeded = 0
		err = windows.EnumServicesStatusEx(
			scm,
			windows.SC_ENUM_PROCESS_INFO,
			windows.SERVICE_WIN32,
			windows.SERVICE_STATE_ALL,
			(*byte)(ptr),
			usableBytes,
			&bytesNeeded,
			&servicesReturned,
			&resumeHandle,
			nil,
		)
		if servicesReturned > 0 {
			entries := unsafe.Slice((*windows.ENUM_SERVICE_STATUS_PROCESS)(ptr), servicesReturned)
			for _, entry := range entries {
				out = append(out, Info{
					Name:        windows.UTF16PtrToString(entry.ServiceName),
					DisplayName: windows.UTF16PtrToString(entry.DisplayName),
					State:       stateString(entry.ServiceStatusProcess.CurrentState),
					StartType:   "unknown",
				})
			}
		}
		runtime.KeepAlive(backing)

		if err == nil {
			break
		}
		if !errors.Is(err, windows.ERROR_MORE_DATA) {
			return nil, fmt.Errorf("enumerate services: %w", err)
		}
		if int(bytesNeeded) > bufSize {
			bufSize = int(bytesNeeded)
		}
	}

	startTypeCacheMu.Lock()
	var cached map[string]string
	if startTypeCache != nil && time.Since(startTypeCacheAt) < startTypeCacheTTL {
		cached = startTypeCache
	}
	startTypeCacheMu.Unlock()

	fresh := make(map[string]string, len(out))
	cfgBacking, cfgPtr, cfgBytes := alignedBuffer(8192)
	for i := range out {
		if cached != nil {
			if st, ok := cached[out[i].Name]; ok && st != "unknown" {
				out[i].StartType = st
				fresh[out[i].Name] = st
				continue
			}
		}
		st, newBacking, newPtr, newBytes := queryStartType(scm, out[i].Name, cfgBacking, cfgPtr, cfgBytes)
		cfgBacking, cfgPtr, cfgBytes = newBacking, newPtr, newBytes
		out[i].StartType = st
		fresh[out[i].Name] = st
	}
	runtime.KeepAlive(cfgBacking)

	startTypeCacheMu.Lock()
	if cached == nil {
		startTypeCacheAt = time.Now()
	}
	startTypeCache = fresh
	startTypeCacheMu.Unlock()
	return out, nil
}

func queryStartType(scm windows.Handle, name string, backing []uint64, ptr unsafe.Pointer, capBytes uint32) (string, []uint64, unsafe.Pointer, uint32) {
	namePtr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return "unknown", backing, ptr, capBytes
	}
	h, err := windows.OpenService(scm, namePtr, windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		return "unknown", backing, ptr, capBytes
	}
	defer windows.CloseServiceHandle(h)

	var needed uint32
	cfg := (*windows.QUERY_SERVICE_CONFIG)(ptr)
	err = windows.QueryServiceConfig(h, cfg, capBytes, &needed)
	if errors.Is(err, windows.ERROR_INSUFFICIENT_BUFFER) && needed > capBytes {
		backing, ptr, capBytes = alignedBuffer(int(needed))
		cfg = (*windows.QUERY_SERVICE_CONFIG)(ptr)
		err = windows.QueryServiceConfig(h, cfg, capBytes, &needed)
	}
	runtime.KeepAlive(backing)
	if err != nil {
		return "unknown", backing, ptr, capBytes
	}
	return startTypeString(cfg.StartType), backing, ptr, capBytes
}

func stateString(state uint32) string {
	switch state {
	case windows.SERVICE_RUNNING:
		return "running"
	case windows.SERVICE_STOPPED:
		return "stopped"
	case windows.SERVICE_PAUSED:
		return "paused"
	case windows.SERVICE_START_PENDING, windows.SERVICE_STOP_PENDING,
		windows.SERVICE_CONTINUE_PENDING, windows.SERVICE_PAUSE_PENDING:
		return "pending"
	default:
		return "unknown"
	}
}

func startTypeString(st uint32) string {
	switch st {
	case windows.SERVICE_AUTO_START, windows.SERVICE_BOOT_START, windows.SERVICE_SYSTEM_START:
		return "automatic"
	case windows.SERVICE_DEMAND_START:
		return "manual"
	case windows.SERVICE_DISABLED:
		return "disabled"
	default:
		return "unknown"
	}
}

// Control executes a service lifecycle operation and reports the state the
// service reached. If forceAdmin is true or SCM returns ERROR_ACCESS_DENIED,
// it triggers an elevated self-invocation via UAC and reports an empty state:
// the elevated helper's outcome is not observable by this process.
func Control(name string, op Operation, forceAdmin bool) (string, error) {
	if forceAdmin && !winapi.IsElevated() {
		if err := elevateServiceAction(name, op); err != nil {
			return "", err
		}
		return "", nil
	}

	state, err := controlDirect(name, op)
	if err != nil && errors.Is(err, windows.ERROR_ACCESS_DENIED) && !winapi.IsElevated() {
		if err := elevateServiceAction(name, op); err != nil {
			return "", err
		}
		return "", nil
	}
	return state, err
}

// RunElevatedAction executes a service operation directly (used by --svc-action).
func RunElevatedAction(name string, op Operation) error {
	_, err := controlDirect(name, op)
	return err
}

func elevateServiceAction(name string, op Operation) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	args := "--svc-action " + quoteArg(string(op)) + " " + quoteArg(name)
	return winapi.RunAsAdmin(exe, args)
}

func controlDirect(name string, op Operation) (string, error) {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return "", err
	}
	defer windows.CloseServiceHandle(scm)

	namePtr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return "", err
	}

	access := uint32(windows.SERVICE_QUERY_STATUS)
	switch op {
	case OpToggle:
		access |= windows.SERVICE_START | windows.SERVICE_STOP | windows.SERVICE_PAUSE_CONTINUE
	case OpStart:
		access |= windows.SERVICE_START
	case OpStop:
		access |= windows.SERVICE_STOP
	case OpRestart:
		access |= windows.SERVICE_START | windows.SERVICE_STOP
	case OpResume:
		access |= windows.SERVICE_PAUSE_CONTINUE
	}

	svc, err := windows.OpenService(scm, namePtr, access)
	if err != nil {
		return "", err
	}
	defer windows.CloseServiceHandle(svc)

	var status windows.SERVICE_STATUS_PROCESS
	var needed uint32
	if err := windows.QueryServiceStatusEx(svc, windows.SC_STATUS_PROCESS_INFO, (*byte)(unsafe.Pointer(&status)), uint32(unsafe.Sizeof(status)), &needed); err != nil {
		return "", err
	}

	if op == OpToggle {
		switch status.CurrentState {
		case windows.SERVICE_RUNNING:
			op = OpStop
		case windows.SERVICE_PAUSED:
			op = OpResume
		default:
			op = OpStart
		}
	}

	switch op {
	case OpStart:
		if err := windows.StartService(svc, 0, nil); err != nil {
			return "", err
		}
		if err := waitForState(svc, windows.SERVICE_RUNNING, 10*time.Second); err != nil {
			return "", err
		}
		return "running", nil
	case OpStop:
		var s windows.SERVICE_STATUS
		if err := windows.ControlService(svc, windows.SERVICE_CONTROL_STOP, &s); err != nil {
			return "", err
		}
		if err := waitForState(svc, windows.SERVICE_STOPPED, 10*time.Second); err != nil {
			return "", err
		}
		return "stopped", nil
	case OpResume:
		var s windows.SERVICE_STATUS
		if err := windows.ControlService(svc, windows.SERVICE_CONTROL_CONTINUE, &s); err != nil {
			return "", err
		}
		if err := waitForState(svc, windows.SERVICE_RUNNING, 10*time.Second); err != nil {
			return "", err
		}
		return "running", nil
	case OpRestart:
		if status.CurrentState != windows.SERVICE_STOPPED {
			var s windows.SERVICE_STATUS
			if err := windows.ControlService(svc, windows.SERVICE_CONTROL_STOP, &s); err != nil {
				return "", err
			}
			if err := waitForState(svc, windows.SERVICE_STOPPED, 10*time.Second); err != nil {
				return "", err
			}
		}
		if err := windows.StartService(svc, 0, nil); err != nil {
			return "", err
		}
		if err := waitForState(svc, windows.SERVICE_RUNNING, 10*time.Second); err != nil {
			return "", err
		}
		return "running", nil
	default:
		return "", fmt.Errorf("unknown service operation %q", op)
	}
}

// quoteArg quotes a single command-line argument following CommandLineToArgvW rules.
func quoteArg(s string) string {
	if s == "" {
		return `""`
	}
	if !strings.ContainsAny(s, " \t\n\v\"") {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	i := 0
	for i < len(s) {
		n := 0
		for i < len(s) && s[i] == '\\' {
			n++
			i++
		}
		if i == len(s) {
			for j := 0; j < n*2; j++ {
				b.WriteByte('\\')
			}
			break
		}
		if s[i] == '"' {
			for j := 0; j < n*2+1; j++ {
				b.WriteByte('\\')
			}
			b.WriteByte('"')
			i++
		} else {
			for j := 0; j < n; j++ {
				b.WriteByte('\\')
			}
			b.WriteByte(s[i])
			i++
		}
	}
	b.WriteByte('"')
	return b.String()
}

func waitForState(svc windows.Handle, target uint32, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		var status windows.SERVICE_STATUS_PROCESS
		var needed uint32
		if err := windows.QueryServiceStatusEx(svc, windows.SC_STATUS_PROCESS_INFO, (*byte)(unsafe.Pointer(&status)), uint32(unsafe.Sizeof(status)), &needed); err != nil {
			return err
		}
		if status.CurrentState == target {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out waiting for service state %d (current %d)", target, status.CurrentState)
		}
		time.Sleep(150 * time.Millisecond)
	}
}
