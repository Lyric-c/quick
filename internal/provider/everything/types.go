package everything

import (
	"encoding/binary"
	"errors"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"quick/internal/launcher"
	"quick/internal/provider/folder"
)

const (
	everythingIPCFolder = 0x00000001
	everythingIPCDrive  = 0x00000004

	ipcListHeaderSize = 28 // EVERYTHING_IPC_LISTW: 7 DWORDs (totFolders..offset)
	ipcItemSize       = 12 // EVERYTHING_IPC_ITEMW: 3 DWORDs (flags, filenameOffset, pathOffset)
)

// IPCListStats holds the header counters from an Everything WM_COPYDATA reply.
type IPCListStats struct {
	TotFolders uint32
	TotFiles   uint32
	TotItems   uint32
	NumFolders uint32
	NumFiles   uint32
	NumItems   uint32
	Offset     uint32
}

// ErrNotRunning indicates that no running Everything IPC window was detected.
var ErrNotRunning = errors.New("everything is not running")

// Item represents a single file or folder returned by Everything.
type Item struct {
	Name     string
	Dir      string
	FullPath string
	IsDir    bool
}

// NormalizeQuery converts a leading Linux-style path (/c/foo) into Windows format (C:\foo)
// so Everything matches Windows paths cleanly when users type Linux paths after "@".
func NormalizeQuery(q string) string {
	trimmed := strings.TrimSpace(q)
	if strings.HasPrefix(trimmed, "/") {
		if winPath, ok := folder.NormalizePath(trimmed); ok {
			return winPath
		}
	}
	return trimmed
}

// ToResults converts Everything items into launcher results with full paths and PowerToys Run file actions.
func ToResults(items []Item) []launcher.Result {
	results := make([]launcher.Result, 0, len(items))
	for _, it := range items {
		full := it.FullPath
		if full == "" {
			if it.Dir != "" {
				full = filepath.Join(it.Dir, it.Name)
			} else {
				full = it.Name
			}
		}
		results = append(results, launcher.Result{
			ID:       "ev:" + strings.ToLower(full),
			Kind:     launcher.KindFile,
			Title:    it.Name,
			Subtitle: full,
			Path:     full,
			IsDir:    it.IsDir,
			Actions:  fileActions(it.IsDir),
		})
	}
	return results
}

// ParseIPCListBytes parses a raw EVERYTHING_IPC_LISTW payload returned by Everything over WM_COPYDATA.
func ParseIPCListBytes(data []byte) ([]Item, IPCListStats) {
	if len(data) < ipcListHeaderSize {
		return nil, IPCListStats{}
	}
	stats := IPCListStats{
		TotFolders: binary.LittleEndian.Uint32(data[0:4]),
		TotFiles:   binary.LittleEndian.Uint32(data[4:8]),
		TotItems:   binary.LittleEndian.Uint32(data[8:12]),
		NumFolders: binary.LittleEndian.Uint32(data[12:16]),
		NumFiles:   binary.LittleEndian.Uint32(data[16:20]),
		NumItems:   binary.LittleEndian.Uint32(data[20:24]),
		Offset:     binary.LittleEndian.Uint32(data[24:28]),
	}
	if stats.NumItems == 0 {
		return nil, stats
	}

	maxPossible := (len(data) - ipcListHeaderSize) / ipcItemSize
	count := min(int(stats.NumItems), maxPossible)
	items := make([]Item, 0, count)
	for i := 0; i < count; i++ {
		off := ipcListHeaderSize + i*ipcItemSize
		flags := binary.LittleEndian.Uint32(data[off : off+4])
		filenameOff := int(binary.LittleEndian.Uint32(data[off+4 : off+8]))
		pathOff := int(binary.LittleEndian.Uint32(data[off+8 : off+12]))

		var name, dir string
		if filenameOff >= ipcListHeaderSize && filenameOff < len(data) {
			name = readUTF16LE(data[filenameOff:])
		}
		if pathOff >= ipcListHeaderSize && pathOff < len(data) {
			dir = readUTF16LE(data[pathOff:])
		}
		if name == "" && dir == "" {
			continue
		}

		full := joinDirAndName(dir, name)
		isDir := (flags & (everythingIPCFolder | everythingIPCDrive)) != 0
		items = append(items, Item{
			Name:     name,
			Dir:      dir,
			FullPath: full,
			IsDir:    isDir,
		})
	}
	return items, stats
}

func joinDirAndName(dir, name string) string {
	if dir == "" {
		return name
	}
	if name == "" {
		return dir
	}
	if strings.HasSuffix(dir, `\`) {
		return dir + name
	}
	return dir + `\` + name
}

func readUTF16LE(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	u16 := make([]uint16, 0, min(len(b)/2, 512))
	for i := 0; i+1 < len(b); i += 2 {
		v := uint16(b[i]) | uint16(b[i+1])<<8
		if v == 0 {
			break
		}
		u16 = append(u16, v)
	}
	return string(utf16.Decode(u16))
}

func fileActions(isDir bool) []launcher.ActionButton {
	openBtn := launcher.ActionButton{
		ID:       launcher.ActionPrimary,
		Label:    "Open",
		Shortcut: "Enter",
		Tooltip:  "Open (Enter)",
	}
	if isDir {
		return []launcher.ActionButton{
			openBtn,
			{
				ID:       launcher.ActionOpenFolder,
				Label:    "Folder",
				Shortcut: "Ctrl+Shift+E",
				Tooltip:  "Open containing folder (Ctrl+Shift+E)",
			},
			{
				ID:       launcher.ActionCopyPath,
				Label:    "Copy",
				Shortcut: "Ctrl+C",
				Tooltip:  "Copy path (Ctrl+C)",
			},
		}
	}
	return []launcher.ActionButton{
		openBtn,
		{
			ID:       launcher.ActionRunAsAdmin,
			Label:    "Admin",
			Shortcut: "Ctrl+Shift+Enter",
			Tooltip:  "Run as administrator (Ctrl+Shift+Enter)",
		},
		{
			ID:       launcher.ActionOpenFolder,
			Label:    "Folder",
			Shortcut: "Ctrl+Shift+E",
			Tooltip:  "Open containing folder (Ctrl+Shift+E)",
		},
		{
			ID:       launcher.ActionCopyPath,
			Label:    "Copy",
			Shortcut: "Ctrl+C",
			Tooltip:  "Copy path (Ctrl+C)",
		},
	}
}
