package everything

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

func TestNormalizeQueryAndToResults(t *testing.T) {
	if got := NormalizeQuery("/f/co"); got != `F:\co` {
		t.Errorf("NormalizeQuery(\"/f/co\") = %q, want F:\\co", got)
	}
	if got := NormalizeQuery("win-quick"); got != "win-quick" {
		t.Errorf("NormalizeQuery(\"win-quick\") = %q, want win-quick", got)
	}

	res := ToResults([]Item{
		{Name: "main.go", Dir: `F:\code\win-quick`, FullPath: `F:\code\win-quick\main.go`, IsDir: false},
	})
	if len(res) != 1 || res[0].Subtitle != `F:\code\win-quick\main.go` {
		t.Fatalf("ToResults = %+v, want Subtitle = F:\\code\\win-quick\\main.go", res)
	}
}

func encodeUTF16Z(s string) []byte {
	u16 := utf16.Encode([]rune(s))
	out := make([]byte, (len(u16)+1)*2)
	for i, c := range u16 {
		binary.LittleEndian.PutUint16(out[i*2:], c)
	}
	return out
}

func TestParseIPCListBytes(t *testing.T) {
	type rawEntry struct {
		flags uint32
		name  string
		dir   string
	}
	entries := []rawEntry{
		{flags: 0, name: "2026-研发考核进度材料投入一览表十一月.xlsx", dir: `F:\work\docs`},
		{flags: everythingIPCFolder, name: "win-quick", dir: `F:\code`},
		{flags: everythingIPCDrive, name: "F:", dir: ""},
		{flags: everythingIPCFolder, name: "Windows", dir: `C:\`},
	}

	// Build EVERYTHING_IPC_LISTW: 28-byte header + N*12-byte items + UTF-16LE string pool.
	strStart := ipcListHeaderSize + len(entries)*ipcItemSize
	var pool []byte
	type itemOffsets struct {
		flags   uint32
		nameOff uint32
		dirOff  uint32
	}
	offs := make([]itemOffsets, len(entries))
	for i, e := range entries {
		var nameOff, dirOff uint32
		if e.name != "" {
			nameOff = uint32(strStart + len(pool))
			pool = append(pool, encodeUTF16Z(e.name)...)
		}
		if e.dir != "" {
			dirOff = uint32(strStart + len(pool))
			pool = append(pool, encodeUTF16Z(e.dir)...)
		}
		offs[i] = itemOffsets{flags: e.flags, nameOff: nameOff, dirOff: dirOff}
	}

	buf := make([]byte, strStart+len(pool))
	binary.LittleEndian.PutUint32(buf[0:4], 2)                     // totFolders
	binary.LittleEndian.PutUint32(buf[4:8], 2)                     // totFiles
	binary.LittleEndian.PutUint32(buf[8:12], uint32(len(entries))) // totItems
	binary.LittleEndian.PutUint32(buf[12:16], 2)                   // numFolders
	binary.LittleEndian.PutUint32(buf[16:20], 2)                   // numFiles
	binary.LittleEndian.PutUint32(buf[20:24], uint32(len(entries)))
	binary.LittleEndian.PutUint32(buf[24:28], 0) // offset
	for i, o := range offs {
		p := ipcListHeaderSize + i*ipcItemSize
		binary.LittleEndian.PutUint32(buf[p:p+4], o.flags)
		binary.LittleEndian.PutUint32(buf[p+4:p+8], o.nameOff)
		binary.LittleEndian.PutUint32(buf[p+8:p+12], o.dirOff)
	}
	copy(buf[strStart:], pool)

	items, stats := ParseIPCListBytes(buf)
	if stats.NumItems != 4 || len(items) != 4 {
		t.Fatalf("ParseIPCListBytes got %d items (stats=%+v), want 4", len(items), stats)
	}
	want := []Item{
		{Name: "2026-研发考核进度材料投入一览表十一月.xlsx", Dir: `F:\work\docs`, FullPath: `F:\work\docs\2026-研发考核进度材料投入一览表十一月.xlsx`, IsDir: false},
		{Name: "win-quick", Dir: `F:\code`, FullPath: `F:\code\win-quick`, IsDir: true},
		{Name: "F:", Dir: "", FullPath: "F:", IsDir: true},
		{Name: "Windows", Dir: `C:\`, FullPath: `C:\Windows`, IsDir: true},
	}
	for i := range want {
		if items[i] != want[i] {
			t.Errorf("item[%d] = %+v, want %+v", i, items[i], want[i])
		}
	}
}
