package pathprog

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanPATHAndSearch(t *testing.T) {
	dir1 := t.TempDir()
	dir2 := t.TempDir()

	writeFile := func(dir, name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("stub"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	writeFile(dir1, "code.cmd")
	writeFile(dir1, "readme.txt")
	writeFile(dir2, "notepad.exe")
	writeFile(dir2, "code.exe")
	writeFile(dir2, "VisualStudioCode.exe")

	// Include dir1 twice and a missing dir to verify deduplication and resilience.
	pathEnv := dir1 + ";" + filepath.Join(dir1, "missing") + ";" + dir2 + ";" + dir1
	progs := ScanPATH(pathEnv, ".EXE;.CMD;.BAT", ';')
	if len(progs) != 4 {
		t.Fatalf("ScanPATH got %d programs, want 4: %+v", len(progs), progs)
	}

	idx := NewIndex()
	idx.SetPrograms(progs)

	if got := idx.Search("", 20); got != nil {
		t.Fatalf("Search(\"\") = %v, want nil", got)
	}

	res := idx.Search("code", 20)
	if len(res) < 2 {
		t.Fatalf("Search(\"code\") got %d results, want >= 2", len(res))
	}
	// Exact base match "code" should rank ahead of "VisualStudioCode.exe".
	if res[0].Title != "code.exe" && res[0].Title != "code.cmd" {
		t.Fatalf("top match = %q, want code.exe or code.cmd", res[0].Title)
	}
	if len(res[0].Actions) != 3 {
		t.Fatalf("program actions len = %d, want 3", len(res[0].Actions))
	}
}
