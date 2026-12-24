package ui

import (
	"testing"

	mui "github.com/egoist/mygo/ui"
	"quick/internal/config"
	"quick/internal/launcher"
	"quick/internal/provider/window"
)

func TestWindowCommand(t *testing.T) {
	app := NewApp(config.Config{Prefixes: config.Prefixes{Window: "/win"}})
	app.query = "/wi"
	app.filter()
	if len(app.results) != 1 || app.results[0].ID != "cmd:window" {
		t.Fatal(app.results)
	}
	app.runSelectedAction(launcher.ActionPrimary)
	if app.parsed.Mode != launcher.ModeWindow || app.query != "/win " {
		t.Fatal(app.parsed)
	}
	app.windows.items = []window.Info{{Title: "work", Process: "Code.exe", Path: "Code.exe", Handle: 123, PID: 2, Minimized: true}}
	app.query = "/win code"
	app.filter()
	if len(app.results) != 1 || app.results[0].Kind != launcher.KindWindow {
		t.Fatal(app.results)
	}
	tt := mui.NewTester(app.view, panelWidth, maxPanelHeight)
	tt.Frame()
	for _, label := range []string{"窗口切换 (/win)", "切换", "新开", "关闭", "已最小化"} {
		if !tt.HasText(label) {
			t.Errorf("missing %s: %v", label, tt.Texts())
		}
	}
	app.query = "/help /win"
	app.filter()
	if app.windows != nil || len(app.results) != 1 || app.results[0].Path != "/win " {
		t.Fatal(app.results)
	}
}
