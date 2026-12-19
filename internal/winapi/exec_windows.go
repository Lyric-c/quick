//go:build windows

package winapi

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	seeMaskNoCloseProcess   = 0x00000040
	seeMaskFlagNoUI         = 0x00000400
	coinitApartmentThreaded = 0x2
)

var (
	procShellExecuteExW = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")
	procCoInitializeEx  = windows.NewLazySystemDLL("ole32.dll").NewProc("CoInitializeEx")
	procCoUninitialize  = windows.NewLazySystemDLL("ole32.dll").NewProc("CoUninitialize")
)

type shellExecuteInfoW struct {
	cbSize         uint32
	fMask          uint32
	hwnd           uintptr
	lpVerb         *uint16
	lpFile         *uint16
	lpParameters   *uint16
	lpDirectory    *uint16
	nShow          int32
	hInstApp       uintptr
	lpIDList       uintptr
	lpClass        *uint16
	hkeyClass      uintptr
	dwHotKey       uint32
	hIconOrMonitor uintptr
	hProcess       uintptr
}

var (
	_ [112 - unsafe.Sizeof(shellExecuteInfoW{})]byte
	_ [unsafe.Sizeof(shellExecuteInfoW{}) - 112]byte
)

// ShellExecute invokes Windows ShellExecuteW with optional verb, args, and working directory.
func ShellExecute(verb, file, args, dir string) error {
	var verbPtr, filePtr, argsPtr, dirPtr *uint16
	var err error
	if verb != "" {
		if verbPtr, err = windows.UTF16PtrFromString(verb); err != nil {
			return err
		}
	}
	if filePtr, err = windows.UTF16PtrFromString(file); err != nil {
		return err
	}
	if args != "" {
		if argsPtr, err = windows.UTF16PtrFromString(args); err != nil {
			return err
		}
	}
	if dir != "" {
		if dirPtr, err = windows.UTF16PtrFromString(dir); err != nil {
			return err
		}
	}
	return windows.ShellExecute(0, verbPtr, filePtr, argsPtr, dirPtr, windows.SW_SHOWNORMAL)
}

// OpenProgram launches an executable, shortcut, document, or shell item.
func OpenProgram(path string) error {
	dir := ""
	if !strings.HasPrefix(strings.ToLower(path), "shell:") {
		dir = filepath.Dir(path)
	}
	return ShellExecute("open", path, "", dir)
}

// RunAsAdmin launches an executable or shortcut with UAC elevation ("runas" verb).
func RunAsAdmin(path, args string) error {
	dir := ""
	if !strings.HasPrefix(strings.ToLower(path), "shell:") {
		dir = filepath.Dir(path)
	}
	return ShellExecute("runas", path, args, dir)
}

// RunAsAdminWait launches path elevated via the runas verb and waits for the
// helper process to exit. It returns an error when elevation is declined,
// times out, or the helper exits non-zero.
func RunAsAdminWait(path, args string, timeout time.Duration) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded); hr == 0 || hr == 1 {
		defer procCoUninitialize.Call()
	}

	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	filePtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	var paramsPtr *uint16
	if args != "" {
		paramsPtr, err = windows.UTF16PtrFromString(args)
		if err != nil {
			return err
		}
	}
	info := shellExecuteInfoW{
		cbSize:       uint32(unsafe.Sizeof(shellExecuteInfoW{})),
		fMask:        seeMaskNoCloseProcess | seeMaskFlagNoUI,
		lpVerb:       verb,
		lpFile:       filePtr,
		lpParameters: paramsPtr,
		nShow:        windows.SW_SHOWNORMAL,
	}
	r, _, callErr := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
	runtime.KeepAlive(&info)
	runtime.KeepAlive(verb)
	runtime.KeepAlive(filePtr)
	runtime.KeepAlive(paramsPtr)
	if r == 0 {
		if callErr != nil && callErr.Error() != "The operation completed successfully." {
			return fmt.Errorf("elevate helper: %w", callErr)
		}
		return fmt.Errorf("elevate helper: request was canceled or failed")
	}
	if info.hProcess == 0 {
		return fmt.Errorf("elevate helper: no process handle")
	}
	h := windows.Handle(info.hProcess)
	defer windows.CloseHandle(h)

	waitMS := uint32(windows.INFINITE)
	if timeout > 0 {
		waitMS = uint32(timeout / time.Millisecond)
	}
	event, waitErr := windows.WaitForSingleObject(h, waitMS)
	if waitErr != nil {
		return fmt.Errorf("wait helper: %w", waitErr)
	}
	if event != windows.WAIT_OBJECT_0 {
		return fmt.Errorf("wait helper: timed out")
	}
	var exitCode uint32
	if err := windows.GetExitCodeProcess(h, &exitCode); err != nil {
		return fmt.Errorf("helper exit code: %w", err)
	}
	if exitCode != 0 {
		return fmt.Errorf("helper exited with code %d", exitCode)
	}
	return nil
}

// OpenContainingFolder opens Windows Explorer and selects the target file.
func OpenContainingFolder(path string) error {
	return ShellExecute("open", "explorer.exe", fmt.Sprintf(`/select,"%s"`, path), "")
}

// OpenNewExplorerWindow opens a directory in a new Windows Explorer window.
func OpenNewExplorerWindow(path string) error {
	return ShellExecute("open", "explorer.exe", fmt.Sprintf(`/n,"%s"`, path), "")
}

// OpenServicesMSC opens the Windows Services management console.
func OpenServicesMSC() error {
	return ShellExecute("open", "services.msc", "", "")
}

// IsElevated reports whether the current process is running with elevated UAC privileges.
func IsElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}
