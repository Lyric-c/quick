package window

import (
	"quick/internal/launcher"
	"testing"
)

func TestSearch(t *testing.T) {
	items := []Info{
		{Handle: 11, PID: 42, Title: "Quick project", Process: "Code.exe", Path: "Code.exe"},
		{Handle: 22, PID: 42, Title: "Second workspace", Process: "Code.exe", Path: "Code.exe", Minimized: true},
		{Handle: 33, PID: 55, Title: "记事本"},
	}
	all := Search(items, "", 0)
	if len(all) != 3 || all[0].WindowHandle != 11 || all[1].WindowHandle != 22 || all[0].ID == all[1].ID {
		t.Fatalf("lost window identity or order: %+v", all)
	}
	if all[1].Badge != "minimized" || len(all[1].Actions) != 3 || all[1].Actions[1].ID != launcher.ActionNewInstance {
		t.Fatal(all[1])
	}
	if len(all[2].Actions) != 2 || all[2].Actions[1].ID != launcher.ActionCloseWindow {
		t.Fatal(all[2])
	}
	for term, want := range map[string]uintptr{"CODE.EXE": 11, "workspace": 22, "jsb": 33, "记事": 33} {
		got := Search(items, term, 1)
		if len(got) != 1 || got[0].WindowHandle != want {
			t.Errorf("%q: %+v", term, got)
		}
	}
	if got := Search(items, "unmatched", 50); len(got) != 0 {
		t.Fatal(got)
	}
}
