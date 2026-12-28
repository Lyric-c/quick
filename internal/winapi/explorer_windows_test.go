package winapi

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// Run on an interactive Windows desktop with Explorer running.
func TestExplorerLaunch(t *testing.T) {
	if hwnd, _, _ := windows.NewLazySystemDLL("user32.dll").NewProc("GetShellWindow").Call(); hwnd == 0 {
		t.Skip("no desktop shell")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "Quick 启动")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := openViaExplorer(exe, "-test.run=^TestExplorerChild$ -- quick-child", dir); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(filepath.Join(dir, "parent.txt"))
		if err == nil && len(data) > 0 {
			parent, err := strconv.Atoi(string(data))
			if err != nil || parent <= 0 || parent == os.Getpid() {
				t.Fatalf("unexpected parent %q (launcher PID %d)", data, os.Getpid())
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("no parent PID received in requested working directory")
}

func TestExplorerChild(t *testing.T) {
	if os.Args[len(os.Args)-1] != "quick-child" {
		t.Skip("Explorer helper")
	}
	dir, err := os.Getwd()
	if err != nil || filepath.Base(dir) != "Quick 启动" {
		t.Fatalf("unexpected working directory %q: %v", dir, err)
	}
	// Release the working directory before the parent cleans it up.
	if err := os.Chdir(os.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "parent.txt"), []byte(strconv.Itoa(os.Getppid())), 0600); err != nil {
		t.Fatal(err)
	}
}
