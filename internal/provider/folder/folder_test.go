package folder

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNormalizePath(t *testing.T) {
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"/c/code/quick", `C:\code\quick`, true},
		{"/c/", `C:\`, true},
		{"/c", `C:\`, true},
		{"/D/Work/Project/", `D:\Work\Project`, true},
		{`C:\Users\Admin`, `C:\Users\Admin`, true},
		{"c:/Users/Admin/", `C:\Users\Admin`, true},
		{"c:", `C:\`, true},
		{"quick", "", false},
		{"/usr/bin", "", false},
	}
	for _, tc := range tests {
		got, ok := NormalizePath(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("NormalizePath(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestLiveDirectoryCompletion(t *testing.T) {
	h := NewHistory("")
	ops := &DirOps{
		Exists: func(p string) bool {
			return p == `F:\` || p == `F:\code` || p == `F:\code\quick`
		},
		Subdirs: func(p string) []string {
			switch p {
			case `F:\`:
				return []string{"code", "config", "Games"}
			case `F:\code`:
				return []string{"quick", "notes"}
			default:
				return nil
			}
		},
	}

	// _ /f/co should match F:\code and F:\config with F:\code ranked first.
	res := h.Search("/f/co", ops, 20)
	if len(res) != 2 || res[0].Path != `F:\code` || res[1].Path != `F:\config` {
		t.Fatalf("Search(/f/co) = %+v, want [F:\\code, F:\\config]", res)
	}
	if res[0].Badge != "open" {
		t.Errorf("F:\\code badge = %q, want open", res[0].Badge)
	}

	// _ /f/ should list F:\ and its subdirectories.
	rootRes := h.Search("/f/", ops, 20)
	if len(rootRes) != 4 || rootRes[0].Path != `F:\` {
		t.Fatalf("Search(/f/) = %+v, want F:\\ + 3 subdirs", rootRes)
	}

	// _ /f/code/qu should match F:\code\quick.
	subRes := h.Search("/f/code/qu", ops, 20)
	if len(subRes) != 1 || subRes[0].Path != `F:\code\quick` {
		t.Fatalf("Search(/f/code/qu) = %+v, want F:\\code\\quick", subRes)
	}

	if got := FormatSlashQuery("/d /f", "/d", `F:\code`); got != "/d /f/code/" {
		t.Errorf("FormatSlashQuery(\"/d /f\", \"/d\", F:\\code) = %q, want /d /f/code/", got)
	}
	if got := FormatSlashQuery("/d quic", "/d", `F:\code\quick`); got != "/d /f/code/quick/" {
		t.Errorf("FormatSlashQuery(\"/d quic\", \"/d\", F:\\code\\quick) = %q, want /d /f/code/quick/", got)
	}
	if got := FormatSlashQuery("_/f", "_", `F:\code`); got != "_/f/code/" {
		t.Errorf("FormatSlashQuery(\"_/f\", \"_\", F:\\code) = %q, want _/f/code/", got)
	}

	// Empty history with empty query lists drives from DirOps.Drives.
	driveOps := &DirOps{
		Exists:  func(string) bool { return false },
		Subdirs: func(string) []string { return nil },
		Drives:  func() []string { return []string{`C:\`, `F:\`} },
	}
	drvRes := h.Search("", driveOps, 10)
	if len(drvRes) != 2 || drvRes[0].Path != `C:\` || drvRes[1].Path != `F:\` {
		t.Fatalf("empty history drives = %+v, want [C:\\, F:\\]", drvRes)
	}
}

func TestDirectoryCompletionRespectsLimit(t *testing.T) {
	subdirs := make([]string, 0, 500)
	for i := 0; i < 500; i++ {
		subdirs = append(subdirs, fmt.Sprintf("dir-%03d", i))
	}
	ops := &DirOps{
		Exists: func(p string) bool { return p == `F:\` },
		Subdirs: func(p string) []string {
			if p == `F:\` {
				return subdirs
			}
			return nil
		},
	}
	h := NewHistory("")

	rootRes := h.Search("/f/", ops, 10)
	if len(rootRes) != 10 {
		t.Fatalf("Search(/f/, limit=10) returned %d results, want 10", len(rootRes))
	}
	if rootRes[0].Path != `F:\` {
		t.Errorf("first result = %q, want F:\\", rootRes[0].Path)
	}

	partialRes := h.Search("/f/dir", ops, 10)
	if len(partialRes) != 10 {
		t.Fatalf("Search(/f/dir, limit=10) returned %d results, want 10", len(partialRes))
	}
}

func TestHistoryLRUAndFzfMatch(t *testing.T) {
	histFile := filepath.Join(t.TempDir(), "folder-history.json")
	h := NewHistory(histFile)
	if err := h.Load(); err != nil {
		t.Fatal(err)
	}

	h.Record(`F:\code\quick`)
	time.Sleep(time.Microsecond)
	h.Record(`D:\docs\notes`)

	// fzf-style query "coquic" should match F:\code\quick.
	noDisk := &DirOps{Exists: func(string) bool { return false }, Subdirs: func(string) []string { return nil }}
	res := h.Search("coquic", noDisk, 10)
	if len(res) != 1 || res[0].Path != `F:\code\quick` {
		t.Fatalf("Search(\"coquic\") = %+v, want F:\\code\\quick", res)
	}

	// Record 105 distinct paths in memory (no disk write yet).
	for i := 1; i <= 105; i++ {
		h.Record(fmt.Sprintf(`/c/dir/%03d`, i))
		time.Sleep(time.Microsecond)
	}

	// File must NOT exist before Save().
	if _, err := os.Stat(histFile); !os.IsNotExist(err) {
		t.Fatalf("history file should not be written before Save(), stat err=%v", err)
	}

	entries := h.Entries()
	if len(entries) != MaxHistory {
		t.Fatalf("entries len = %d, want %d", len(entries), MaxHistory)
	}
	if entries[0].Path != `C:\dir\105` {
		t.Errorf("most recent = %q, want C:\\dir\\105", entries[0].Path)
	}
	if entries[len(entries)-1].Path != `C:\dir\006` {
		t.Errorf("oldest retained = %q, want C:\\dir\\006", entries[len(entries)-1].Path)
	}

	// Re-using 006 promotes it, so adding 106 evicts 007 instead of 006.
	h.Record(`C:\dir\006`)
	h.Record(`C:\dir\106`)
	entries = h.Entries()
	if entries[0].Path != `C:\dir\106` || entries[1].Path != `C:\dir\006` {
		t.Errorf("unexpected top order after promotion: %q, %q", entries[0].Path, entries[1].Path)
	}
	if entries[len(entries)-1].Path != `C:\dir\008` {
		t.Errorf("oldest retained after promotion = %q, want C:\\dir\\008", entries[len(entries)-1].Path)
	}

	// Pinyin matching: a Chinese directory can be found by its pinyin initials.
	ph := NewHistory("")
	ph.Record(`F:\代码\快速`)
	pinyinOps := &DirOps{Exists: func(string) bool { return false }, Subdirs: func(string) []string { return nil }}
	pinyinRes := ph.Search("ks", pinyinOps, 10)
	if len(pinyinRes) != 1 || pinyinRes[0].Path != `F:\代码\快速` {
		t.Fatalf("pinyin search ks = %+v, want F:\\代码\\快速", pinyinRes)
	}

	// Save on clean shutdown, then reload.
	if err := h.Save(); err != nil {
		t.Fatal(err)
	}
	h2 := NewHistory(histFile)
	if err := h2.Load(); err != nil {
		t.Fatal(err)
	}
	if len(h2.Entries()) != MaxHistory || h2.Entries()[0].Path != `C:\dir\106` {
		t.Fatalf("reloaded entries mismatch: len=%d top=%q", len(h2.Entries()), h2.Entries()[0].Path)
	}
}

func TestDirectoryCacheExpiration(t *testing.T) {
	dir := t.TempDir()
	h := NewHistory("")
	if !h.cachedDirExists(dir) || len(h.cachedSubdirs(dir)) != 0 {
		t.Fatal("expected empty test directory")
	}
	if err := os.Mkdir(filepath.Join(dir, "new"), 0755); err != nil {
		t.Fatal(err)
	}

	// Simulate both entries timing out before a trailing-slash query.
	key := strings.ToLower(dir)
	entry := h.dirCache[key]
	entry.existsUntil, entry.subdirsUntil = time.Time{}, time.Time{}
	h.dirCache[key] = entry
	if !h.cachedDirExists(dir) {
		t.Fatal("missing test directory")
	}
	if got := h.cachedSubdirs(dir); len(got) != 1 || got[0] != "new" {
		t.Fatalf("stale listing: %v", got)
	}

	empty := t.TempDir()
	h.cachedSubdirs(empty)
	if !h.cachedDirExists(empty) {
		t.Fatal("empty listing incorrectly cached as missing directory")
	}
}
