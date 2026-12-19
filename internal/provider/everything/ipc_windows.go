//go:build windows

package everything

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"quick/internal/applog"
)

const (
	wmCopyData = 0x004A
	wmQuit     = 0x0012

	msgfltAllow     = 1
	smtoAbortIfHung = 0x0002

	everythingIPCWndClass      = "EVERYTHING_TASKBAR_NOTIFICATION"
	everythingIPCWndClass15a   = "EVERYTHING_TASKBAR_NOTIFICATION_(1.5a)"
	everythingIPCCopyDataQuery = 2 // EVERYTHING_IPC_COPYDATAQUERYW

	everythingIPCTimeout = 1500 * time.Millisecond
)

var (
	user32                          = windows.NewLazySystemDLL("user32.dll")
	procFindWindowW                 = user32.NewProc("FindWindowW")
	procSendMessageTimeoutW         = user32.NewProc("SendMessageTimeoutW")
	procRegisterClassExW            = user32.NewProc("RegisterClassExW")
	procCreateWindowExW             = user32.NewProc("CreateWindowExW")
	procDefWindowProcW              = user32.NewProc("DefWindowProcW")
	procGetMessageW                 = user32.NewProc("GetMessageW")
	procTranslateMessage            = user32.NewProc("TranslateMessage")
	procDispatchMessageW            = user32.NewProc("DispatchMessageW")
	procChangeWindowMessageFilterEx = user32.NewProc("ChangeWindowMessageFilterEx")
	procGetModuleHandleW            = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW")
)

type copyDataStruct struct {
	dwData uintptr
	cbData uint32
	lpData uintptr
}

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
}

// everythingIPCQueryWHeader matches EVERYTHING_IPC_QUERYW (five 32-bit DWORDs = 20 bytes).
type everythingIPCQueryWHeader struct {
	replyHwnd            uint32
	replyCopydataMessage uint32
	searchFlags          uint32
	offset               uint32
	maxResults           uint32
}

var (
	ipcOnce   sync.Once
	ipcClient *client
)

type client struct {
	hwnd      uintptr
	ready     chan error
	mu        sync.Mutex
	waiters   map[uint32]chan []Item
	nextMsgID atomic.Uint32
}

func getClient() (*client, error) {
	ipcOnce.Do(func() {
		c := &client{
			ready:   make(chan error, 1),
			waiters: make(map[uint32]chan []Item),
		}
		c.nextMsgID.Store(100)
		ipcClient = c
		go c.runMessageWindow()
	})
	err := <-ipcClient.ready
	// Re-push nil so subsequent callers don't block.
	select {
	case ipcClient.ready <- err:
	default:
	}
	return ipcClient, err
}

func (c *client) runMessageWindow() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	className, _ := windows.UTF16PtrFromString("QuickEverythingIPC")
	hInst, _, _ := procGetModuleHandleW.Call(0)
	cb := windows.NewCallback(c.wndProc)

	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   cb,
		hInstance:     hInst,
		lpszClassName: className,
	}
	if atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		c.ready <- fmt.Errorf("register ipc window class: %w", err)
		return
	}

	hwnd, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		0,
		0,
		0, 0, 0, 0,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		c.ready <- fmt.Errorf("create ipc window: %w", err)
		return
	}
	c.hwnd = hwnd
	if procChangeWindowMessageFilterEx.Find() == nil {
		procChangeWindowMessageFilterEx.Call(hwnd, wmCopyData, msgfltAllow, 0)
	}
	c.ready <- nil

	var m winMsg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func nativePtr(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

func (c *client) wndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	if msg == wmCopyData && lParam != 0 {
		cds := (*copyDataStruct)(nativePtr(lParam))
		msgID := uint32(cds.dwData)
		c.mu.Lock()
		ch := c.waiters[msgID]
		c.mu.Unlock()
		if ch != nil {
			items := parseIPCList(cds.lpData, cds.cbData)
			select {
			case ch <- items:
			default:
			}
			return 1
		}
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

func parseIPCList(lpData uintptr, cbData uint32) []Item {
	if lpData == 0 || cbData < ipcListHeaderSize {
		if cbData > 0 {
			applog.Warnf("everything IPC reply too small: cbData=%d", cbData)
		}
		return nil
	}
	raw := unsafe.Slice((*byte)(nativePtr(lpData)), int(cbData))
	items, stats := ParseIPCListBytes(raw)
	if stats.NumItems > 0 && len(items) == 0 {
		applog.Warnf("everything IPC parsed 0 items from cbData=%d stats=%+v", cbData, stats)
	}
	return items
}

var (
	everythingWndCacheMu  sync.Mutex
	everythingWndCached   uintptr
	everythingWndCachedAt time.Time
)

const (
	everythingWndCacheTTL         = 2 * time.Second
	everythingWndNegativeCacheTTL = 500 * time.Millisecond
)

func findEverythingWindow() uintptr {
	everythingWndCacheMu.Lock()
	if !everythingWndCachedAt.IsZero() {
		ttl := everythingWndCacheTTL
		if everythingWndCached == 0 {
			ttl = everythingWndNegativeCacheTTL
		}
		if time.Since(everythingWndCachedAt) < ttl {
			h := everythingWndCached
			everythingWndCacheMu.Unlock()
			return h
		}
	}
	everythingWndCacheMu.Unlock()

	var found uintptr
	for _, cls := range []string{everythingIPCWndClass, everythingIPCWndClass15a} {
		ptr, err := windows.UTF16PtrFromString(cls)
		if err != nil {
			continue
		}
		if hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(ptr)), 0); hwnd != 0 {
			found = hwnd
			break
		}
	}

	everythingWndCacheMu.Lock()
	everythingWndCached = found
	everythingWndCachedAt = time.Now()
	everythingWndCacheMu.Unlock()
	return found
}

func invalidateEverythingWindowCache() {
	everythingWndCacheMu.Lock()
	everythingWndCached = 0
	everythingWndCachedAt = time.Time{}
	everythingWndCacheMu.Unlock()
}

// IsRunning reports whether an Everything IPC window is currently active.
func IsRunning() bool {
	return findEverythingWindow() != 0
}

// Search queries running Everything via WM_COPYDATA IPC. Returns ErrNotRunning if Everything is closed.
func Search(query string, maxResults int) ([]Item, error) {
	targetHwnd := findEverythingWindow()
	if targetHwnd == 0 {
		return nil, ErrNotRunning
	}

	c, err := getClient()
	if err != nil {
		return nil, err
	}

	if maxResults <= 0 {
		maxResults = 50
	}

	msgID := c.nextMsgID.Add(1)
	replyCh := make(chan []Item, 1)
	c.mu.Lock()
	c.waiters[msgID] = replyCh
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.waiters, msgID)
		c.mu.Unlock()
	}()

	query = NormalizeQuery(query)
	u16Query, err := windows.UTF16FromString(query)
	if err != nil {
		return nil, err
	}

	hdrSize := unsafe.Sizeof(everythingIPCQueryWHeader{})
	buf := make([]byte, hdrSize+uintptr(len(u16Query))*2)
	hdr := (*everythingIPCQueryWHeader)(unsafe.Pointer(&buf[0]))
	hdr.replyHwnd = uint32(c.hwnd)
	hdr.replyCopydataMessage = msgID
	hdr.searchFlags = 0
	hdr.offset = 0
	hdr.maxResults = uint32(maxResults)

	dst := unsafe.Slice((*uint16)(unsafe.Add(unsafe.Pointer(&buf[0]), hdrSize)), len(u16Query))
	copy(dst, u16Query)

	cds := copyDataStruct{
		dwData: everythingIPCCopyDataQuery,
		cbData: uint32(len(buf)),
		lpData: uintptr(unsafe.Pointer(&buf[0])),
	}

	var sendResult uintptr
	timeoutMS := uintptr(everythingIPCTimeout / time.Millisecond)
	r, _, sendErr := procSendMessageTimeoutW.Call(
		targetHwnd,
		wmCopyData,
		c.hwnd,
		uintptr(unsafe.Pointer(&cds)),
		smtoAbortIfHung,
		timeoutMS,
		uintptr(unsafe.Pointer(&sendResult)),
	)
	runtime.KeepAlive(buf)
	runtime.KeepAlive(&cds)
	if r == 0 {
		invalidateEverythingWindowCache()
		if findEverythingWindow() == 0 {
			return nil, ErrNotRunning
		}
		return nil, fmt.Errorf("everything IPC send failed: %v", sendErr)
	}

	select {
	case items := <-replyCh:
		return items, nil
	case <-time.After(everythingIPCTimeout):
		return nil, fmt.Errorf("everything IPC query timed out")
	}
}

// FindExecutable locates an installed Everything executable on disk if available.
func FindExecutable() string {
	for _, hive := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		for _, sub := range []string{`SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\Everything.exe`, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\Everything64.exe`} {
			k, err := registry.OpenKey(hive, sub, registry.READ)
			if err != nil {
				continue
			}
			val, _, err := k.GetStringValue("")
			_ = k.Close()
			if err == nil {
				p := strings.TrimSpace(strings.Trim(val, `"`))
				if p != "" {
					if _, err := os.Stat(p); err == nil {
						return p
					}
				}
			}
		}
	}

	var candidates []string
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
		if base := os.Getenv(env); base != "" {
			candidates = append(candidates,
				filepath.Join(base, "Everything", "Everything.exe"),
				filepath.Join(base, "Everything 1.5a", "Everything64.exe"),
				filepath.Join(base, "Everything 1.5a", "Everything.exe"),
			)
		}
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if p, err := exec.LookPath("Everything.exe"); err == nil {
		return p
	}
	return ""
}
