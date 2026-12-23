package service

import (
	"testing"

	"quick/internal/launcher"
)

func TestParseFilter(t *testing.T) {
	f := ParseFilter("status:running startup:auto print spool")
	if f.Status != "running" {
		t.Errorf("Status = %q, want running", f.Status)
	}
	if f.Startup != "automatic" {
		t.Errorf("Startup = %q, want automatic", f.Startup)
	}
	if f.Keyword != "print spool" {
		t.Errorf("Keyword = %q, want %q", f.Keyword, "print spool")
	}
}

func TestFilterServices(t *testing.T) {
	items := []Info{
		{Name: "Spooler", DisplayName: "Print Spooler", State: "running", StartType: "automatic"},
		{Name: "wuauserv", DisplayName: "Windows Update", State: "stopped", StartType: "manual"},
		{Name: "WSearch", DisplayName: "Windows Search", State: "paused", StartType: "automatic"},
		{Name: "RemoteRegistry", DisplayName: "Remote Registry", State: "stopped", StartType: "disabled"},
	}

	all := FilterServices(items, "", 10)
	if len(all) != 4 {
		t.Fatalf("FilterServices(\"\") got %d, want 4", len(all))
	}
	if all[0].ServiceName != "Spooler" {
		t.Errorf("running service should rank first when keyword empty, got %q", all[0].ServiceName)
	}

	running := FilterServices(items, "status:running", 10)
	if len(running) != 1 || running[0].ServiceName != "Spooler" {
		t.Fatalf("status:running got %+v, want Spooler", running)
	}

	auto := FilterServices(items, "startup:auto", 10)
	if len(auto) != 2 {
		t.Fatalf("startup:auto got %d, want 2", len(auto))
	}

	byKey := FilterServices(items, "update", 10)
	if len(byKey) != 1 || byKey[0].ServiceName != "wuauserv" {
		t.Fatalf("keyword update got %+v, want wuauserv", byKey)
	}
	if byKey[0].Actions[0].Label != "Start" || byKey[0].Actions[0].ID != launcher.ActionPrimary {
		t.Errorf("stopped service primary action = %+v, want Start", byKey[0].Actions[0])
	}
	if len(running[0].Actions) != 3 || running[0].Actions[1].ID != launcher.ActionRestart {
		t.Errorf("running service actions = %+v, want Stop + Restart + Services", running[0].Actions)
	}

	zhItems := []Info{
		{Name: "Spooler", DisplayName: "打印后台处理程序", State: "running", StartType: "automatic"},
	}
	if got := FilterServices(zhItems, "dayin", 10); len(got) != 1 || got[0].ServiceName != "Spooler" {
		t.Fatalf("pinyin keyword dayin got %+v, want Spooler", got)
	}
	if got := FilterServices(zhItems, "dy", 10); len(got) != 1 || got[0].ServiceName != "Spooler" {
		t.Fatalf("pinyin initials dy got %+v, want Spooler", got)
	}
}
