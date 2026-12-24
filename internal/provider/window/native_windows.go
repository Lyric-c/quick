//go:build windows

package window

import (
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32        = windows.NewLazySystemDLL("user32.dll")
	getText       = user32.NewProc("GetWindowTextW")
	getLong       = user32.NewProc("GetWindowLongW")
	getWindow     = user32.NewProc("GetWindow")
	isIconic      = user32.NewProc("IsIconic")
	showWindow    = user32.NewProc("ShowWindowAsync")
	setForeground = user32.NewProc("SetForegroundWindow")
	postMessage   = user32.NewProc("PostMessageW")
	getAttribute  = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmGetWindowAttribute")
	enumCallback  = windows.NewCallback(collect)
)

type snapshot struct {
	items      []Info
	paths      map[uint32]string
	pathBuffer [32768]uint16
}

func List() ([]Info, error) {
	s := &snapshot{paths: make(map[uint32]string)}
	err := windows.EnumWindows(enumCallback, unsafe.Pointer(s))
	return s.items, err
}

func collect(hwnd windows.HWND, param unsafe.Pointer) uintptr {
	h := uintptr(hwnd)
	if !windows.IsWindowVisible(hwnd) {
		return 1
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(hwnd, &pid); err != nil || pid == 0 || pid == windows.GetCurrentProcessId() {
		return 1
	}
	const (
		exStyle    = 0xffffffec // GWL_EXSTYLE (-20)
		toolWindow = 0x80
		appWindow  = 0x40000
		noActivate = 0x8000000
		gwOwner    = 4
		dwmCloaked = 14
	)
	style, _, _ := getLong.Call(h, exStyle)
	owner, _, _ := getWindow.Call(h, gwOwner)
	if style&noActivate != 0 || (style&appWindow == 0 && (owner != 0 || style&toolWindow != 0)) {
		return 1
	}
	var cloaked uint32
	if hr, _, _ := getAttribute.Call(h, dwmCloaked, uintptr(unsafe.Pointer(&cloaked)), 4); hr == 0 && cloaked != 0 {
		return 1
	}
	var buf [1024]uint16
	n, _, _ := getText.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return 1
	}
	title := strings.TrimSpace(windows.UTF16ToString(buf[:n]))
	if title == "" {
		return 1
	}
	if _, err := windows.GetClassName(hwnd, &buf[0], int32(len(buf))); err == nil {
		switch windows.UTF16ToString(buf[:]) {
		case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd":
			return 1
		}
	}
	s := (*snapshot)(param)
	path, ok := s.paths[pid]
	if !ok {
		path = processPath(pid, s.pathBuffer[:])
		s.paths[pid] = path
	}
	minimized, _, _ := isIconic.Call(h)
	w := Info{Handle: h, PID: pid, Title: title, Path: path, Minimized: minimized != 0}
	if path != "" {
		w.Process = filepath.Base(path)
	}
	s.items = append(s.items, w)
	return 1
}

func processPath(pid uint32, buf []uint16) string {
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(p)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(p, 0, &buf[0], &n) != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

// Reject stale handles that have been reused by another process.
func valid(h uintptr, pid uint32) bool {
	var current uint32
	_, err := windows.GetWindowThreadProcessId(windows.HWND(h), &current)
	return err == nil && pid != 0 && current == pid && windows.IsWindowVisible(windows.HWND(h))
}

func Activate(h uintptr, pid uint32) error {
	if !valid(h, pid) {
		return windows.ERROR_INVALID_WINDOW_HANDLE
	}
	if iconic, _, _ := isIconic.Call(h); iconic != 0 {
		showWindow.Call(h, windows.SW_RESTORE)
	}
	if ok, _, _ := setForeground.Call(h); ok == 0 {
		return windows.ERROR_ACCESS_DENIED
	}
	return nil
}

func Close(h uintptr, pid uint32) error {
	if !valid(h, pid) {
		return windows.ERROR_INVALID_WINDOW_HANDLE
	}
	const wmClose = 0x10
	if ok, _, err := postMessage.Call(h, wmClose, 0, 0); ok == 0 {
		return err
	}
	return nil
}
