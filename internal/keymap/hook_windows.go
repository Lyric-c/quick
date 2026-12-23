//go:build windows

package keymap

import (
	"fmt"
	"os"
	"runtime"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"quick/internal/applog"
	"quick/internal/config"
)

const (
	whKeyboardLL = 13

	wmKeyDown          = 0x0100
	wmKeyUp            = 0x0101
	wmSysKeyDown       = 0x0104
	wmSysKeyUp         = 0x0105
	wmClose            = 0x0010
	wmInput            = 0x00FF
	wmPowerBroadcast   = 0x0218
	wmWtsSessionChange = 0x02B1
	wmAppReload        = 0x8000 + 1
	wmAppStop          = 0x8000 + 2
	wmAppRehook        = 0x8000 + 3

	pbtApmResumeSuspend   = 0x0007
	pbtApmResumeAutomatic = 0x0012

	wtsConsoleConnect = 0x0002
	wtsRemoteConnect  = 0x0005
	wtsSessionUnlock  = 0x0008

	ridevInputSink       = 0x00000100
	notifyForThisSession = 0

	msgfltAllow          = 1
	llkhfLowerILInjected = 0x02
	llkhfInjected        = 0x10

	inputKeyboard        = 1
	keyEventfExtendedKey = 0x0001
	keyEventfKeyUp       = 0x0002
	mapvkToVsc           = 0

	keymapExtraInfo = 0x51554B4D // "QUKM"

	engineWindowClass = "QuickKeymapEngine"
	engineMutexName   = `Local\QuickKeymapEngine`
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	wtsapi32 = windows.NewLazySystemDLL("wtsapi32.dll")

	procSetWindowsHookExW           = user32.NewProc("SetWindowsHookExW")
	procCallNextHookEx              = user32.NewProc("CallNextHookEx")
	procUnhookWindowsHookEx         = user32.NewProc("UnhookWindowsHookEx")
	procGetMessageW                 = user32.NewProc("GetMessageW")
	procTranslateMessage            = user32.NewProc("TranslateMessage")
	procDispatchMessageW            = user32.NewProc("DispatchMessageW")
	procDefWindowProcW              = user32.NewProc("DefWindowProcW")
	procRegisterClassExW            = user32.NewProc("RegisterClassExW")
	procCreateWindowExW             = user32.NewProc("CreateWindowExW")
	procDestroyWindow               = user32.NewProc("DestroyWindow")
	procPostQuitMessage             = user32.NewProc("PostQuitMessage")
	procSendInput                   = user32.NewProc("SendInput")
	procMapVirtualKeyW              = user32.NewProc("MapVirtualKeyW")
	procGetAsyncKeyState            = user32.NewProc("GetAsyncKeyState")
	procFindWindowW                 = user32.NewProc("FindWindowW")
	procPostMessageW                = user32.NewProc("PostMessageW")
	procGetWindowThreadProcessID    = user32.NewProc("GetWindowThreadProcessId")
	procGetForegroundWindow         = user32.NewProc("GetForegroundWindow")
	procGetShellWindow              = user32.NewProc("GetShellWindow")
	procChangeWindowMessageFilterEx = user32.NewProc("ChangeWindowMessageFilterEx")
	procRegisterRawInputDevices     = user32.NewProc("RegisterRawInputDevices")
	procGetLastInputInfo            = user32.NewProc("GetLastInputInfo")

	procWTSRegisterSessionNotification   = wtsapi32.NewProc("WTSRegisterSessionNotification")
	procWTSUnRegisterSessionNotification = wtsapi32.NewProc("WTSUnRegisterSessionNotification")

	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
)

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

type kbdLLHookStruct struct {
	vkCode      uint32
	scanCode    uint32
	flags       uint32
	time        uint32
	dwExtraInfo uintptr
}

// rawInputDevice mirrors RAWINPUTDEVICE (16 bytes on 64-bit Windows).
type rawInputDevice struct {
	usUsagePage uint16
	usUsage     uint16
	dwFlags     uint32
	hwndTarget  uintptr
}

// lastInputInfo mirrors LASTINPUTINFO.
type lastInputInfo struct {
	cbSize uint32
	dwTime uint32
}

// keyboardInput matches the Windows KEYBDINPUT layout on 64-bit Windows.
type keyboardInput struct {
	wVK         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

// input matches the Windows INPUT layout (40 bytes on 64-bit Windows:
// DWORD type, padding, 32-byte union whose largest member is MOUSEINPUT).
type input struct {
	typ uint32
	_   uint32
	ki  keyboardInput
	_   [8]byte
}

var (
	_ [40 - unsafe.Sizeof(input{})]byte
	_ [unsafe.Sizeof(input{}) - 40]byte
)

type runtimeConfig struct {
	enabled       bool
	coverElevated bool
	compiled      *Compiled
}

type engineRuntime struct {
	hwnd         uintptr
	hook         uintptr
	engine       *Engine
	taskMode     bool
	elevated     bool
	skipElevated bool
	running      atomic.Bool
	pending      atomic.Pointer[runtimeConfig]
	lastStat     time.Time
	lastSize     int64
}

var (
	activeRuntime *engineRuntime
	activeEngine  *Engine
)

// The following state is only touched on the hook/message-loop thread.
var (
	activeSkipElevated bool // elevated engine with cover_elevated=false: skip elevated foreground windows
	fgSkipActive       bool // currently skipping an elevated foreground window (state was reset)
	fgCacheHwnd        uintptr
	fgCachePID         uint32
	fgCacheElevated    bool
	scanCodeCache      [256]uint16
	scanCodeCached     [256]bool
)

var (
	hookEventCounter   atomic.Uint64 // physical key events delivered to the hook
	rawKeyboardCounter atomic.Uint64 // raw keyboard reports (delivered even if the hook was removed)
)

var (
	lowLevelKeyboardProcCallback = windows.NewCallback(lowLevelKeyboardProc)
	engineWndProcCallback        = windows.NewCallback(engineWndProc)
)

func nativePtr(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

func loadRuntimeConfig(path string) *runtimeConfig {
	cfg := config.LoadFrom(path)
	specs := make([]Spec, 0, len(cfg.Keyboard.Remaps))
	for _, r := range cfg.Keyboard.Remaps {
		specs = append(specs, Spec{From: r.From, To: r.To})
	}
	compiled := Compile(specs)
	for _, w := range compiled.Warnings() {
		applog.Warnf("Quick keymap: %s", w)
	}
	return &runtimeConfig{
		enabled:       cfg.Keyboard.Enabled,
		coverElevated: cfg.Keyboard.CoverElevated,
		compiled:      compiled,
	}
}

func isExtendedVK(vk uint16) bool {
	switch vk {
	case 0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28, 0x2C, 0x2D, 0x2E,
		0x5B, 0x5C, 0xA3, 0xA5:
		return true
	}
	return false
}

func lookupScanCode(vk uint16) uint16 {
	if vk >= 256 {
		scan, _, _ := procMapVirtualKeyW.Call(uintptr(vk), mapvkToVsc)
		return uint16(scan)
	}
	if scanCodeCached[vk] {
		return scanCodeCache[vk]
	}
	scan, _, _ := procMapVirtualKeyW.Call(uintptr(vk), mapvkToVsc)
	sc := uint16(scan)
	scanCodeCache[vk] = sc
	scanCodeCached[vk] = true
	return sc
}

func resetHookCaches() {
	fgCacheHwnd = 0
	fgCachePID = 0
	fgCacheElevated = false
	scanCodeCached = [256]bool{}
}

func injectResult(res *Result) {
	if res == nil || res.OutputCount <= 0 {
		return
	}
	var inputs [MaxOutputs]input
	n := res.OutputCount
	if n > len(inputs) {
		n = len(inputs)
	}
	for i := 0; i < n; i++ {
		out := res.Outputs[i]
		var flags uint32
		if !out.Down {
			flags |= keyEventfKeyUp
		}
		var scan uint16
		if out.VK != DummyVK {
			scan = lookupScanCode(out.VK)
			if isExtendedVK(out.VK) {
				flags |= keyEventfExtendedKey
			}
		}
		inputs[i] = input{
			typ: inputKeyboard,
			ki: keyboardInput{
				wVK:         out.VK,
				wScan:       scan,
				dwFlags:     flags,
				dwExtraInfo: keymapExtraInfo,
			},
		}
	}
	procSendInput.Call(
		uintptr(n),
		uintptr(unsafe.Pointer(&inputs[0])),
		unsafe.Sizeof(input{}),
	)
}

func seedModifiers(e *Engine) {
	// Seed only left/right specific virtual keys; WH_KEYBOARD_LL delivers
	// those exact VKs, so seeding generic VK_MENU/VK_CONTROL/VK_SHIFT would
	// leave them stuck down after the physical key is released.
	candidates := []uint16{
		vkLMenu, vkRMenu, vkLCtrl, vkRCtrl, vkLShift, vkRShift, vkWin, vkRWin,
	}
	for _, raw := range candidates {
		r, _, _ := procGetAsyncKeyState.Call(uintptr(raw))
		if int16(r) < 0 {
			e.SetRawModifierDown(raw, true)
		}
	}
}

func callNextHook(code, wParam, lParam uintptr) uintptr {
	r, _, _ := procCallNextHookEx.Call(0, code, wParam, lParam)
	return r
}

func lowLevelKeyboardProc(code uintptr, wParam, lParam uintptr) uintptr {
	if code != 0 || wParam == 0 || lParam == 0 {
		return callNextHook(code, wParam, lParam)
	}
	switch wParam {
	case wmKeyDown, wmKeyUp, wmSysKeyDown, wmSysKeyUp:
	default:
		return callNextHook(code, wParam, lParam)
	}

	kbd := (*kbdLLHookStruct)(nativePtr(lParam))
	if kbd == nil {
		return callNextHook(code, wParam, lParam)
	}
	if kbd.flags&(llkhfInjected|llkhfLowerILInjected) != 0 || kbd.dwExtraInfo == keymapExtraInfo {
		return callNextHook(code, wParam, lParam)
	}
	hookEventCounter.Add(1)

	eng := activeEngine
	if eng == nil || kbd.vkCode >= 256 {
		return callNextHook(code, wParam, lParam)
	}

	down := wParam == wmKeyDown || wParam == wmSysKeyDown

	// An elevated engine running with cover_elevated=false must leave elevated
	// foreground windows untouched while still remapping normal windows.
	if activeSkipElevated && foregroundIsElevated() {
		if !fgSkipActive {
			res := eng.Reset()
			injectResult(&res)
			fgSkipActive = true
		}
		return callNextHook(code, wParam, lParam)
	}
	if fgSkipActive {
		fgSkipActive = false
		seedModifiers(eng)
	}

	res := eng.Process(KeyEvent{VK: uint16(kbd.vkCode), Down: down})
	if res.OutputCount > 0 {
		injectResult(&res)
	}
	if res.Suppress {
		return 1
	}
	return callNextHook(code, wParam, lParam)
}

func processIsElevated(pid uint32) bool {
	if pid == 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		// Access denied typically means a higher-integrity process; be conservative.
		return true
	}
	defer windows.CloseHandle(h)
	var tok windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_QUERY, &tok); err != nil {
		return true
	}
	defer func() { _ = tok.Close() }()
	return tok.IsElevated()
}

func shellSessionElevated() bool {
	r, _, _ := procGetShellWindow.Call()
	if r == 0 {
		return false
	}
	var pid uint32
	procGetWindowThreadProcessID.Call(r, uintptr(unsafe.Pointer(&pid)))
	runtime.KeepAlive(&pid)
	return processIsElevated(pid)
}

// SessionShellElevated reports whether the desktop shell runs elevated
// (typically UAC disabled or the built-in Administrator account), in which
// case all windows have the same integrity level and "cover elevated windows"
// cannot change behavior.
func SessionShellElevated() bool {
	return shellSessionElevated()
}

func foregroundIsElevated() bool {
	r, _, _ := procGetForegroundWindow.Call()
	hwnd := r
	if hwnd == 0 {
		return false
	}
	var pid uint32
	procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	runtime.KeepAlive(&pid)
	if fgCacheHwnd == hwnd && fgCachePID == pid {
		return fgCacheElevated
	}
	elevated := processIsElevated(pid)
	fgCacheHwnd = hwnd
	fgCachePID = pid
	fgCacheElevated = elevated
	return elevated
}

func engineWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmAppReload:
		rt := activeRuntime
		if rt != nil {
			if cfg := rt.pending.Swap(nil); cfg != nil {
				if rt.applyConfig(cfg) {
					rt.shutdown()
					procDestroyWindow.Call(hwnd)
					procPostQuitMessage.Call(0)
				}
			}
		}
		return 0
	case wmAppRehook:
		if rt := activeRuntime; rt != nil {
			rt.rehook()
		}
		return 0
	case wmInput:
		rawKeyboardCounter.Add(1)
	case wmPowerBroadcast:
		if wParam == pbtApmResumeSuspend || wParam == pbtApmResumeAutomatic {
			if rt := activeRuntime; rt != nil {
				rt.rehook()
			}
			return 1
		}
	case wmWtsSessionChange:
		if wParam == wtsSessionUnlock || wParam == wtsConsoleConnect || wParam == wtsRemoteConnect {
			if rt := activeRuntime; rt != nil {
				rt.rehook()
			}
			return 0
		}
	case wmClose, wmAppStop:
		rt := activeRuntime
		if rt != nil {
			rt.shutdown()
		}
		procDestroyWindow.Call(hwnd)
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

// rehook re-registers the low-level keyboard hook, releasing any active
// remapped state first. It recovers from hooks silently removed by Windows
// (LowLevelHooksTimeout), sleep/unlock, or later-registered competing hooks.
func (rt *engineRuntime) rehook() {
	if rt.engine == nil {
		return
	}
	if rt.hook != 0 {
		procUnhookWindowsHookEx.Call(rt.hook)
		rt.hook = 0
	}
	res := rt.engine.Reset()
	injectResult(&res)
	seedModifiers(rt.engine)
	activeSkipElevated = rt.skipElevated
	fgSkipActive = false
	resetHookCaches()
	rt.installHook()
	applog.Debugf("Quick keymap: keyboard hook re-registered")
}

func systemLastInputTick() (uint32, bool) {
	li := lastInputInfo{cbSize: uint32(unsafe.Sizeof(lastInputInfo{}))}
	r, _, _ := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&li)))
	runtime.KeepAlive(&li)
	if r == 0 {
		return 0, false
	}
	return li.dwTime, true
}

func (rt *engineRuntime) installHook() {
	hInst, _, _ := procGetModuleHandleW.Call(0)
	hook, _, hookErr := procSetWindowsHookExW.Call(whKeyboardLL, lowLevelKeyboardProcCallback, hInst, 0)
	if hook == 0 {
		applog.Errorf("Quick keymap: SetWindowsHookEx failed: %v", hookErr)
		return
	}
	rt.hook = hook
	applog.Debugf("Quick keymap: keyboard hook installed")
}

func (rt *engineRuntime) shutdown() {
	rt.running.Store(false)
	if rt.engine != nil {
		res := rt.engine.Reset()
		injectResult(&res)
		rt.engine = nil
		activeEngine = nil
	}
	if rt.hook != 0 {
		procUnhookWindowsHookEx.Call(rt.hook)
		rt.hook = 0
	}
	activeSkipElevated = false
	fgSkipActive = false
	resetHookCaches()
}

// applyConfig releases any active remap state and applies cfg. It returns true
// when this task-mode engine should exit because cover_elevated was disabled.
func (rt *engineRuntime) applyConfig(cfg *runtimeConfig) bool {
	rt.running.Store(false)
	if rt.engine != nil {
		res := rt.engine.Reset()
		injectResult(&res)
		rt.engine = nil
		activeEngine = nil
	}
	if rt.hook != 0 {
		procUnhookWindowsHookEx.Call(rt.hook)
		rt.hook = 0
	}
	activeSkipElevated = false
	fgSkipActive = false
	resetHookCaches()
	if rt.taskMode && (cfg == nil || !cfg.enabled || !cfg.coverElevated) {
		applog.Infof("Quick keymap: task engine exiting (enabled=%v cover_elevated=%v)",
			cfg != nil && cfg.enabled, cfg != nil && cfg.coverElevated)
		return true
	}
	if cfg == nil || !cfg.enabled {
		applog.Infof("Quick keymap: engine disabled")
		return false
	}
	rt.skipElevated = rt.elevated && !cfg.coverElevated && !shellSessionElevated()
	activeSkipElevated = rt.skipElevated
	rt.engine = NewEngine(cfg.compiled)
	seedModifiers(rt.engine)
	activeEngine = rt.engine
	rt.installHook()
	rt.running.Store(true)
	return false
}

func (rt *engineRuntime) pollConfig(path string, hwnd uintptr, done <-chan struct{}, rawWatchdog bool) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	var (
		lastRaw       uint64
		lastHook      uint64
		suspicious    int
		lastRehook    time.Time
		lastInputTick uint32
		inputInit     bool
		inputMisses   int
	)
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			if st, err := os.Stat(path); err == nil {
				mod := st.ModTime()
				size := st.Size()
				if !mod.Equal(rt.lastStat) || size != rt.lastSize {
					rt.lastStat = mod
					rt.lastSize = size
					rt.pending.Store(loadRuntimeConfig(path))
					procPostMessageW.Call(hwnd, wmAppReload, 0, 0)
				}
			}
			if !rt.running.Load() {
				lastRaw = rawKeyboardCounter.Load()
				lastHook = hookEventCounter.Load()
				suspicious = 0
				inputMisses = 0
				continue
			}
			raw := rawKeyboardCounter.Load()
			hookCnt := hookEventCounter.Load()
			if rawWatchdog {
				if raw != lastRaw {
					if hookCnt == lastHook {
						suspicious++
					} else {
						suspicious = 0
					}
					lastRaw = raw
					lastHook = hookCnt
				} else if hookCnt != lastHook {
					suspicious = 0
					lastHook = hookCnt
				}
				if suspicious >= 2 && time.Since(lastRehook) >= 3*time.Second {
					procPostMessageW.Call(hwnd, wmAppRehook, 0, 0)
					lastRehook = time.Now()
					suspicious = 0
					lastRaw = raw
					lastHook = hookCnt
				}
			} else {
				if hookCnt != lastHook {
					lastHook = hookCnt
					inputMisses = 0
				}
				if tick, ok := systemLastInputTick(); ok {
					if !inputInit {
						lastInputTick = tick
						inputInit = true
					} else if tick != lastInputTick {
						lastInputTick = tick
						inputMisses++
						if inputMisses >= 8 && time.Since(lastRehook) >= 10*time.Second {
							procPostMessageW.Call(hwnd, wmAppRehook, 0, 0)
							lastRehook = time.Now()
							inputMisses = 0
						}
					}
				}
			}
		}
	}
}

func engineWindowExists() bool {
	classPtr, err := windows.UTF16PtrFromString(engineWindowClass)
	if err != nil {
		return false
	}
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(classPtr)), 0)
	runtime.KeepAlive(classPtr)
	return hwnd != 0
}

// ShutdownRunningEngine asks any running keyboard engine (normal or elevated)
// to release held keys and exit. Used when the launcher quits.
func ShutdownRunningEngine() {
	classPtr, err := windows.UTF16PtrFromString(engineWindowClass)
	if err != nil {
		return
	}
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(classPtr)), 0)
	runtime.KeepAlive(classPtr)
	if hwnd != 0 {
		procPostMessageW.Call(hwnd, wmAppStop, 0, 0)
	}
}

func engineProcessID() (uint32, bool) {
	classPtr, err := windows.UTF16PtrFromString(engineWindowClass)
	if err != nil {
		return 0, false
	}
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(classPtr)), 0)
	runtime.KeepAlive(classPtr)
	if hwnd == 0 {
		return 0, false
	}
	var pid uint32
	procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	runtime.KeepAlive(&pid)
	if pid == 0 {
		return 0, false
	}
	return pid, true
}

// RunEngine runs the background keyboard remapping engine until WM_CLOSE/WM_QUIT.
// Only one engine instance may run per session; additional starts exit quietly.
// taskMode identifies the elevated logon-task engine, which exits if
// cover_elevated is disabled in config (e.g. a stale task left from an upgrade).
func RunEngine(configPath string, taskMode bool) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	namePtr, err := windows.UTF16PtrFromString(engineMutexName)
	if err != nil {
		return err
	}
	mutex, mutexErr := windows.CreateMutex(nil, false, namePtr)
	runtime.KeepAlive(namePtr)
	if mutex == 0 {
		return fmt.Errorf("create keymap mutex: %w", mutexErr)
	}
	if mutexErr == windows.ERROR_ALREADY_EXISTS {
		_ = windows.CloseHandle(mutex)
		return nil
	}
	defer windows.CloseHandle(mutex)

	elevated := windows.GetCurrentProcessToken().IsElevated()
	initial := loadRuntimeConfig(configPath)
	if taskMode && (!initial.enabled || !initial.coverElevated) {
		applog.Infof("Quick keymap: task engine exiting (enabled=%v cover_elevated=%v)",
			initial.enabled, initial.coverElevated)
		return nil
	}

	rt := &engineRuntime{taskMode: taskMode, elevated: elevated}
	activeRuntime = rt

	if st, statErr := os.Stat(configPath); statErr == nil {
		rt.lastStat = st.ModTime()
		rt.lastSize = st.Size()
	}
	if rt.applyConfig(initial) {
		activeRuntime = nil
		return nil
	}

	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, err := windows.UTF16PtrFromString(engineWindowClass)
	if err != nil {
		activeRuntime = nil
		return err
	}
	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   engineWndProcCallback,
		hInstance:     hInst,
		lpszClassName: className,
	}
	atom, _, regErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	runtime.KeepAlive(className)
	if atom == 0 {
		rt.shutdown()
		activeRuntime = nil
		return fmt.Errorf("register keymap window class: %v", regErr)
	}
	titlePtr, err := windows.UTF16PtrFromString("Quick Keymap Engine")
	if err != nil {
		rt.shutdown()
		activeRuntime = nil
		return err
	}
	hwnd, _, createErr := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(titlePtr)),
		0,
		0, 0, 0, 0,
		0, 0, hInst, 0,
	)
	runtime.KeepAlive(className)
	runtime.KeepAlive(titlePtr)
	if hwnd == 0 {
		rt.shutdown()
		activeRuntime = nil
		return fmt.Errorf("create keymap window: %v", createErr)
	}
	rt.hwnd = hwnd
	if procChangeWindowMessageFilterEx.Find() == nil {
		if ok, _, filterErr := procChangeWindowMessageFilterEx.Call(hwnd, wmAppStop, msgfltAllow, 0); ok == 0 {
			applog.Warnf("Quick keymap: allow shutdown message failed: %v", filterErr)
		}
	}
	rawWatchdog := false
	if procRegisterRawInputDevices.Find() == nil {
		rid := rawInputDevice{usUsagePage: 1, usUsage: 6, dwFlags: ridevInputSink, hwndTarget: hwnd}
		if ok, _, rawErr := procRegisterRawInputDevices.Call(uintptr(unsafe.Pointer(&rid)), 1, unsafe.Sizeof(rawInputDevice{})); ok == 0 {
			applog.Warnf("Quick keymap: raw input watchdog unavailable: %v", rawErr)
		} else {
			rawWatchdog = true
		}
		runtime.KeepAlive(&rid)
	}
	wtsRegistered := false
	if procWTSRegisterSessionNotification.Find() == nil {
		if ok, _, _ := procWTSRegisterSessionNotification.Call(hwnd, notifyForThisSession); ok != 0 {
			wtsRegistered = true
		}
	}

	done := make(chan struct{})
	go rt.pollConfig(configPath, hwnd, done, rawWatchdog)

	applog.Infof("Quick keymap: engine started")
	var msg winMsg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}

	close(done)
	rt.shutdown()
	activeRuntime = nil
	if wtsRegistered {
		procWTSUnRegisterSessionNotification.Call(hwnd)
	}
	procDestroyWindow.Call(hwnd)
	applog.Infof("Quick keymap: engine stopped")
	return nil
}
