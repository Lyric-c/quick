package program

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestScanShortcutsMergeAndSearch(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "Visual Studio Code")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "Visual Studio Code.lnk"), []byte("lnk"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Ignore.txt"), []byte("txt"), 0o644); err != nil {
		t.Fatal(err)
	}

	shortcuts := ScanShortcutDirs([]string{dir})
	if len(shortcuts) != 1 || shortcuts[0].Name != "Visual Studio Code" {
		t.Fatalf("ScanShortcutDirs = %+v, want Visual Studio Code", shortcuts)
	}

	uwp := []Entry{
		{Name: "Visual Studio Code", Path: "shell:AppsFolder\\Microsoft.VSCode", Source: SourceUWP, IsUWP: true},
		{Name: "Windows Terminal", Path: "shell:AppsFolder\\Microsoft.WindowsTerminal", Source: SourceUWP, IsUWP: true},
	}
	pathItems := []Entry{
		{Name: "code.cmd", Path: `C:\VSCode\bin\code.cmd`, Ext: ".cmd", Source: SourcePATH},
	}

	merged := MergeEntries(shortcuts, uwp, pathItems)
	// Visual Studio Code UWP duplicate should be skipped because shortcut already exists.
	if len(merged) != 3 {
		t.Fatalf("MergeEntries len = %d, want 3: %+v", len(merged), merged)
	}

	idx := NewIndex(nil)
	idx.SetEntries(merged)

	if got := idx.Search("", 10); got != nil {
		t.Fatalf("empty search = %v, want nil", got)
	}

	res := idx.Search("term", 10)
	if len(res) != 1 || res[0].Title != "Windows Terminal" || !res[0].IsUWP {
		t.Fatalf("term search = %+v, want Windows Terminal (UWP)", res)
	}

	vsc := idx.Search("visual", 10)
	if len(vsc) != 1 || vsc[0].IsUWP {
		t.Fatalf("visual search = %+v, want shortcut entry (non-UWP)", vsc)
	}

	// MRU boost should promote a frequently launched program above an otherwise equal match.
	idx.SetEntries([]Entry{
		{Name: "App Alpha", Path: `C:\Apps\alpha.exe`, Ext: ".exe", Source: SourceAppPath, Order: 0},
		{Name: "App Beta", Path: `C:\Apps\beta.exe`, Ext: ".exe", Source: SourceAppPath, Order: 1},
	})
	mruPath := filepath.Join(t.TempDir(), "program-mru.json")
	if err := idx.LoadMRU(mruPath); err != nil {
		t.Fatal(err)
	}
	idx.RecordLaunch(`C:\Apps\beta.exe`)
	idx.RecordLaunch(`C:\Apps\beta.exe`)
	ranked := idx.Search("app", 10)
	if len(ranked) != 2 || ranked[0].Title != "App Beta" {
		t.Fatalf("expected MRU-boosted App Beta first, got %+v", ranked)
	}
	if err := idx.SaveMRU(); err != nil {
		t.Fatal(err)
	}
}

func TestProgramPinyinSearch(t *testing.T) {
	idx := NewIndex(nil)
	idx.SetEntries([]Entry{
		{Name: "微信", Path: `C:\Apps\weixin.exe`, Ext: ".exe", Source: SourceAppPath, Order: 0},
	})
	res := idx.Search("weixin", 10)
	if len(res) != 1 || res[0].Title != "微信" {
		t.Fatalf("pinyin search weixin = %+v, want 微信", res)
	}
	res2 := idx.Search("wx", 10)
	if len(res2) != 1 || res2[0].Title != "微信" {
		t.Fatalf("pinyin initials search wx = %+v, want 微信", res2)
	}
}

func BenchmarkProgramSearch(b *testing.B) {
	idx := NewIndex(nil)
	entries := make([]Entry, 10000)
	for i := range entries {
		name := fmt.Sprintf("App%d", i)
		entries[i] = Entry{Name: name, Path: "C:/Apps/" + name + ".exe", Order: i}
	}
	idx.SetEntries(entries)
	for _, q := range []string{"a", "app9876", "zzz"} {
		b.Run(q, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				idx.Search(q, 50)
			}
		})
	}
}
