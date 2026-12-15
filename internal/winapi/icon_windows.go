//go:build windows

package winapi

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	shgfiIcon              = 0x000000100
	shgfiLargeIcon         = 0x000000000
	shgfiUseFileAttributes = 0x000000010

	fileAttrDirectory = 0x00000010
	fileAttrNormal    = 0x00000080
)

var (
	shell32 = windows.NewLazySystemDLL("shell32.dll")
	user32  = windows.NewLazySystemDLL("user32.dll")
	gdi32   = windows.NewLazySystemDLL("gdi32.dll")

	procSHGetFileInfoW = shell32.NewProc("SHGetFileInfoW")
	procGetIconInfo    = user32.NewProc("GetIconInfo")
	procDestroyIcon    = user32.NewProc("DestroyIcon")
	procGetDC          = user32.NewProc("GetDC")
	procReleaseDC      = user32.NewProc("ReleaseDC")
	procGetObjectW     = gdi32.NewProc("GetObjectW")
	procGetDIBits      = gdi32.NewProc("GetDIBits")
	procDeleteObject   = gdi32.NewProc("DeleteObject")
)

type shFileInfoW struct {
	hIcon         uintptr
	iIcon         int32
	dwAttributes  uint32
	szDisplayName [260]uint16
	szTypeName    [80]uint16
}

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

type winBitmap struct {
	bmType       int32
	bmWidth      int32
	bmHeight     int32
	bmWidthBytes int32
	bmPlanes     uint16
	bmBitsPixel  uint16
	bmBits       uintptr
}

type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

// ExtractShellIconPNG returns the Windows Explorer/Everything icon for path (or by extension) as PNG bytes.
func ExtractShellIconPNG(path string, isDir bool) ([]byte, error) {
	if isDir {
		// Try real path first to preserve special folder icons (Desktop/Downloads/etc.).
		if pngBytes, err := getFileInfoIconPNG(path, 0, shgfiIcon|shgfiLargeIcon); err == nil {
			return pngBytes, nil
		}
		return getFileInfoIconPNG("folder", fileAttrDirectory, shgfiIcon|shgfiLargeIcon|shgfiUseFileAttributes)
	}

	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".exe", ".lnk", ".ico", ".url":
		if pngBytes, err := getFileInfoIconPNG(path, 0, shgfiIcon|shgfiLargeIcon); err == nil {
			return pngBytes, nil
		}
	}

	if ext != "" {
		pngBytes, err := getFileInfoIconPNG("file"+ext, fileAttrNormal, shgfiIcon|shgfiLargeIcon|shgfiUseFileAttributes)
		if err == nil {
			return pngBytes, nil
		}
		if realBytes, realErr := getFileInfoIconPNG(path, 0, shgfiIcon|shgfiLargeIcon); realErr == nil {
			return realBytes, nil
		}
		return nil, err
	}

	if pngBytes, err := getFileInfoIconPNG(path, 0, shgfiIcon|shgfiLargeIcon); err == nil {
		return pngBytes, nil
	}
	return getFileInfoIconPNG("file", fileAttrNormal, shgfiIcon|shgfiLargeIcon|shgfiUseFileAttributes)
}

func getFileInfoIconPNG(target string, attrs, flags uint32) ([]byte, error) {
	ptr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return nil, err
	}
	var shfi shFileInfoW
	r, _, callErr := procSHGetFileInfoW.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(attrs),
		uintptr(unsafe.Pointer(&shfi)),
		unsafe.Sizeof(shfi),
		uintptr(flags),
	)
	if r == 0 || shfi.hIcon == 0 {
		return nil, fmt.Errorf("SHGetFileInfoW(%q): %v", target, callErr)
	}
	defer procDestroyIcon.Call(shfi.hIcon)
	return hiconToPNG(shfi.hIcon)
}

func hiconToPNG(hIcon uintptr) ([]byte, error) {
	var ii iconInfo
	if r, _, err := procGetIconInfo.Call(hIcon, uintptr(unsafe.Pointer(&ii))); r == 0 {
		return nil, fmt.Errorf("GetIconInfo: %v", err)
	}
	if ii.hbmMask != 0 {
		defer procDeleteObject.Call(ii.hbmMask)
	}
	if ii.hbmColor != 0 {
		defer procDeleteObject.Call(ii.hbmColor)
	}
	if ii.hbmColor == 0 {
		return nil, fmt.Errorf("monochrome icon without color bitmap")
	}

	var bm winBitmap
	if r, _, _ := procGetObjectW.Call(ii.hbmColor, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); r == 0 || bm.bmWidth <= 0 || bm.bmHeight <= 0 {
		return nil, fmt.Errorf("GetObjectW failed")
	}

	w, h := int(bm.bmWidth), int(bm.bmHeight)
	hdr := bitmapInfoHeader{
		biSize:     uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		biWidth:    bm.bmWidth,
		biHeight:   -bm.bmHeight, // top-down
		biPlanes:   1,
		biBitCount: 32,
	}

	dc, _, _ := procGetDC.Call(0)
	if dc == 0 {
		return nil, fmt.Errorf("GetDC failed")
	}
	defer procReleaseDC.Call(0, dc)

	px := make([]byte, w*h*4)
	if r, _, _ := procGetDIBits.Call(dc, ii.hbmColor, 0, uintptr(h), uintptr(unsafe.Pointer(&px[0])), uintptr(unsafe.Pointer(&hdr)), 0); int(r) != h {
		return nil, fmt.Errorf("GetDIBits color failed: %d", r)
	}

	hasAlpha := false
	for i := 3; i < len(px); i += 4 {
		if px[i] != 0 {
			hasAlpha = true
			break
		}
	}

	if !hasAlpha {
		appliedMask := false
		if ii.hbmMask != 0 {
			mask := make([]byte, w*h*4)
			maskHdr := bitmapInfoHeader{
				biSize:     uint32(unsafe.Sizeof(bitmapInfoHeader{})),
				biWidth:    bm.bmWidth,
				biHeight:   -bm.bmHeight,
				biPlanes:   1,
				biBitCount: 32,
			}
			if r, _, _ := procGetDIBits.Call(dc, ii.hbmMask, 0, uintptr(h), uintptr(unsafe.Pointer(&mask[0])), uintptr(unsafe.Pointer(&maskHdr)), 0); int(r) == h {
				for i := 0; i < len(px); i += 4 {
					if mask[i] == 0 {
						px[i+3] = 255
						appliedMask = true
					} else {
						px[i+3] = 0
					}
				}
			}
		}
		if !appliedMask {
			for i := 3; i < len(px); i += 4 {
				px[i] = 255
			}
		}
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(px); i += 4 {
		img.Pix[i+0] = px[i+2] // R
		img.Pix[i+1] = px[i+1] // G
		img.Pix[i+2] = px[i+0] // B
		img.Pix[i+3] = px[i+3] // A
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
