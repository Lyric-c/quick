package winapi

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	coCreateInstance = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	oleAut32         = windows.NewLazySystemDLL("oleaut32.dll")
	sysAllocString   = oleAut32.NewProc("SysAllocString")
	sysFreeString    = oleAut32.NewProc("SysFreeString")

	// Windows Shell COM identifiers. Keep them as native GUIDs to avoid parsing during startup.
	clsidShellWindows  = windows.GUID{Data1: 0x9ba05972, Data2: 0xf6a8, Data3: 0x11cf, Data4: [8]byte{0xa4, 0x42, 0x00, 0xa0, 0xc9, 0x0a, 0x8f, 0x39}}
	iidShellWindows    = windows.GUID{Data1: 0x85cb6900, Data2: 0x4d95, Data3: 0x11cf, Data4: [8]byte{0x96, 0x0c, 0x00, 0x80, 0xc7, 0xf4, 0xee, 0x85}}
	iidServiceProvider = windows.GUID{Data1: 0x6d5140c1, Data2: 0x7436, Data3: 0x11ce, Data4: [8]byte{0x80, 0x34, 0x00, 0xaa, 0x00, 0x60, 0x09, 0xfa}}
	sidTopLevelBrowser = windows.GUID{Data1: 0x4c96be40, Data2: 0x915c, Data3: 0x11cf, Data4: [8]byte{0x99, 0xd3, 0x00, 0xaa, 0x00, 0x4a, 0xe8, 0x37}}
	iidShellBrowser    = windows.GUID{Data1: 0x000214e2, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidDispatch        = windows.GUID{Data1: 0x00020400, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidFolderViewDual  = windows.GUID{Data1: 0xe7a1af80, Data2: 0x4d96, Data3: 0x11cf, Data4: [8]byte{0x96, 0x0c, 0x00, 0x80, 0xc7, 0xf4, 0xee, 0x85}}
	iidShellDispatch2  = windows.GUID{Data1: 0xa4c6892c, Data2: 0x3ba9, Data3: 0x11d2, Data4: [8]byte{0x9d, 0xea, 0x00, 0xc0, 0x4f, 0xb1, 0x61, 0x62}}
)

type shellInterface struct{ vtable *[32]uintptr }

func (obj *shellInterface) release() {
	syscall.SyscallN(obj.vtable[2], uintptr(unsafe.Pointer(obj)))
}

// Each lookup returns an owned COM reference in the final argument.
//
//go:uintptrescapes
func (obj *shellInterface) lookup(name string, slot int, args ...uintptr) (*shellInterface, error) {
	var result *shellInterface
	// The output pointer travels through a uintptr slice before SyscallN.
	var pin runtime.Pinner
	pin.Pin(&result)
	defer pin.Unpin()
	params := append([]uintptr{uintptr(unsafe.Pointer(obj))}, args...)
	params = append(params, uintptr(unsafe.Pointer(&result)))
	hr, _, _ := syscall.SyscallN(obj.vtable[slot], params...)
	if int32(hr) < 0 || result == nil {
		return nil, fmt.Errorf("Explorer %s: HRESULT %#x", name, uint32(hr))
	}
	return result, nil
}

// Use the desktop's automation object so that Explorer executes the request.
// Creating Shell.Application in Quick would still launch from Quick.
func desktopShell() (*shellInterface, error) {
	var collection *shellInterface
	const clsctxLocalServer = 4
	hr, _, _ := coCreateInstance.Call(uintptr(unsafe.Pointer(&clsidShellWindows)), 0, clsctxLocalServer,
		uintptr(unsafe.Pointer(&iidShellWindows)), uintptr(unsafe.Pointer(&collection)))
	if int32(hr) < 0 || collection == nil {
		return nil, fmt.Errorf("Explorer ShellWindows: HRESULT %#x", uint32(hr))
	}
	defer collection.release()

	var location, root shellVariant
	var hwnd int32
	const swcDesktop, swfoNeedDispatch = 8, 1
	desktop, err := collection.lookup("FindWindowSW", 15, uintptr(unsafe.Pointer(&location)),
		uintptr(unsafe.Pointer(&root)), swcDesktop, uintptr(unsafe.Pointer(&hwnd)), swfoNeedDispatch)
	if err != nil {
		return nil, err
	}
	defer desktop.release()
	provider, err := desktop.lookup("IServiceProvider", 0, uintptr(unsafe.Pointer(&iidServiceProvider)))
	if err != nil {
		return nil, err
	}
	defer provider.release()
	browser, err := provider.lookup("QueryService", 3, uintptr(unsafe.Pointer(&sidTopLevelBrowser)), uintptr(unsafe.Pointer(&iidShellBrowser)))
	if err != nil {
		return nil, err
	}
	defer browser.release()
	view, err := browser.lookup("QueryActiveShellView", 15)
	if err != nil {
		return nil, err
	}
	defer view.release()
	const svgioBackground = 0
	background, err := view.lookup("GetItemObject", 15, svgioBackground, uintptr(unsafe.Pointer(&iidDispatch)))
	if err != nil {
		return nil, err
	}
	defer background.release()
	folder, err := background.lookup("IShellFolderViewDual", 0, uintptr(unsafe.Pointer(&iidFolderViewDual)))
	if err != nil {
		return nil, err
	}
	defer folder.release()
	app, err := folder.lookup("get_Application", 7)
	if err != nil {
		return nil, err
	}
	defer app.release()
	return app.lookup("IShellDispatch2", 0, uintptr(unsafe.Pointer(&iidShellDispatch2)))
}

// Win64 passes 24-byte VARIANT values indirectly.
type shellVariant struct {
	vt    uint16
	_     [6]byte
	value uintptr
	_     uintptr
}

func openViaExplorer(file, args, dir string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded)
	if int32(hr) < 0 {
		return fmt.Errorf("CoInitializeEx: HRESULT %#x", uint32(hr))
	}
	defer procCoUninitialize.Call()

	shell, err := desktopShell()
	if err != nil {
		return err
	}
	defer shell.release()

	const vtI4, vtBSTR = 3, 8
	var params [4]shellVariant
	for i, s := range []string{file, args, dir, "open"} {
		if i != 0 && s == "" {
			continue
		}
		p, err := windows.UTF16PtrFromString(s)
		if err != nil {
			return err
		}
		bstr, _, _ := sysAllocString.Call(uintptr(unsafe.Pointer(p)))
		if bstr == 0 {
			return windows.ERROR_OUTOFMEMORY
		}
		defer sysFreeString.Call(bstr)
		params[i] = shellVariant{vt: vtBSTR, value: bstr}
	}
	show := shellVariant{vt: vtI4, value: windows.SW_SHOWNORMAL}
	// IShellDispatch2::ShellExecute(BSTR, VARIANT, VARIANT, VARIANT, VARIANT)
	hr, _, _ = syscall.SyscallN(shell.vtable[31], uintptr(unsafe.Pointer(shell)), params[0].value,
		uintptr(unsafe.Pointer(&params[1])), uintptr(unsafe.Pointer(&params[2])),
		uintptr(unsafe.Pointer(&params[3])), uintptr(unsafe.Pointer(&show)))
	if int32(hr) < 0 {
		return fmt.Errorf("Explorer ShellExecute: HRESULT %#x", uint32(hr))
	}
	return nil
}
