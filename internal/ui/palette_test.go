package ui

import (
	"errors"
	"strings"
	"testing"

	mui "github.com/egoist/mygo/ui"
	"quick/internal/config"
	"quick/internal/i18n"
	"quick/internal/launcher"
	"quick/internal/provider/program"
	"quick/internal/provider/service"
)

func TestPaletteViewRendersAllModes(t *testing.T) {
	app := NewApp(config.Config{Language: "zh"})
	app.programs = program.NewIndex(nil)
	app.programs.SetEntries([]program.Entry{
		{Name: "Notepad", Path: `C:\Windows\System32\notepad.exe`, Ext: ".exe", Source: program.SourceAppPath},
		{Name: "cmd.exe", Path: `C:\Windows\System32\cmd.exe`, Ext: ".exe", Source: program.SourcePATH},
	})
	app.services.SetServices([]service.Info{
		{Name: "Spooler", DisplayName: "Print Spooler", State: "running", StartType: "automatic"},
		{Name: "wuauserv", DisplayName: "Windows Update", State: "stopped", StartType: "manual"},
	})
	app.folders.Record("/c/code/quick")

	tt := mui.NewTester(app.view, panelWidth, maxPanelHeight)
	tt.Frame()

	// Empty query should render blank (no results).
	if len(app.results) != 0 {
		t.Fatalf("empty query results = %d, want 0", len(app.results))
	}

	// Program search without prefix (default Chinese labels).
	app.query = "note"
	app.filter()
	tt.Frame()
	if len(app.results) != 1 || app.results[0].Title != "Notepad" {
		t.Fatalf("program search results = %+v, want Notepad", app.results)
	}
	if !tt.HasText("打开") || !tt.HasText("管理员") || !tt.HasText("目录") || !tt.HasText("复制") {
		t.Fatalf("expected Chinese action button labels, got texts: %v", tt.Texts())
	}
	// Footer shortcut hints live at bottom-right; the left toggle hint stays.
	if !tt.HasText("运行   Ctrl+Shift+↵ 管理员") || !tt.HasText("Tab 按钮") {
		t.Fatalf("expected bottom-right footer shortcut hints, got texts: %v", tt.Texts())
	}
	if !tt.HasText("托盘菜单") {
		t.Fatalf("expected left footer hint (toggle/tray menu) to remain, got texts: %v", tt.Texts())
	}

	// Program search with "." prefix.
	app.query = ". cmd"
	app.filter()
	tt.Frame()
	if len(app.results) != 1 || app.results[0].Title != "cmd.exe" {
		t.Fatalf("dot search results = %+v, want cmd.exe", app.results)
	}

	// Bare "/s", "/f", "/d" without space enter ModeCommand suggestion list (NOT ModeProgram).
	for _, raw := range []string{"/", "/s", "/f", "/d", "/help"} {
		app.query = raw
		app.filter()
		tt.Frame()
		if app.parsed.Mode != launcher.ModeCommand {
			t.Fatalf("query %q without space activated mode %v, want ModeCommand", raw, app.parsed.Mode)
		}
		if len(app.results) == 0 {
			t.Fatalf("query %q expected command suggestions, got 0", raw)
		}
	}

	// Executing a command suggestion ("/f") fills "/f " and switches to ModeFile.
	app.query = "/f"
	app.filter()
	app.runSelectedAction(launcher.ActionPrimary)
	if app.query != "/f " || app.parsed.Mode != launcher.ModeFile {
		t.Fatalf("completing command suggestion yielded query=%q mode=%v, want \"/f \" / ModeFile", app.query, app.parsed.Mode)
	}

	// LRU iconCache should evict oldest entry cleanly when capacity is exceeded.
	cache := newIconCache(2)
	cache.put("a", nil)
	cache.put("b", nil)
	cache.get("a") // touch "a" so "b" is oldest
	cache.put("c", nil)
	if _, ok := cache.get("b"); ok {
		t.Errorf("expected oldest key \"b\" to be evicted")
	}
	if _, ok := cache.get("a"); !ok {
		t.Errorf("expected recently accessed key \"a\" to remain")
	}

	// Service search with default "/s " prefix in Chinese.
	app.query = "/s status:running"
	app.filter()
	tt.Frame()
	if len(app.results) != 1 || app.results[0].ServiceName != "Spooler" {
		t.Fatalf("service search results = %+v, want Spooler", app.results)
	}
	if !tt.HasText("运行中") || !tt.HasText("停止") || !tt.HasText("重启") {
		t.Fatalf("expected Chinese service state/action labels, got texts: %v", tt.Texts())
	}
	if !tt.HasText("Ctrl+R 重启") {
		t.Fatalf("expected bottom-right service restart shortcut hint, got texts: %v", tt.Texts())
	}

	// Escape with a non-empty query clears the input to the blank page
	// without hiding (hide is a no-op without a panel in tests, so the
	// blank-mode assertion is what distinguishes the two stages).
	app.handleEscape()
	if app.query != "" || app.parsed.Mode != launcher.ModeBlank {
		t.Fatalf("escape should clear query to blank, got query=%q mode=%v", app.query, app.parsed.Mode)
	}

	// File search with default "/f" prefix when Everything is not running (on Linux).
	app.query = "/f main.go"
	app.filter()
	tt.Frame()
	if len(app.results) != 1 || app.results[0].Kind != launcher.KindNotice {
		t.Fatalf("everything offline result = %+v, want KindNotice", app.results)
	}
	if !tt.HasText("未检测到 Everything 正在运行") {
		t.Fatalf("expected Everything offline notice in zh, got texts: %v", tt.Texts())
	}

	// Folder search with default "/d" prefix using /c/ style path and history lookup.
	app.query = "/d /d/work"
	app.filter()
	tt.Frame()
	if len(app.results) < 1 || app.results[0].Path != `D:\work` {
		t.Fatalf("folder search direct result = %+v, want D:\\work", app.results)
	}

	app.query = "/d quick"
	app.filter()
	tt.Frame()
	if len(app.results) != 1 || app.results[0].Path != `C:\code\quick` {
		t.Fatalf("folder history search = %+v, want C:\\code\\quick", app.results)
	}

	// Simulate selecting a folder and pressing "/" to autocomplete into "/d /c/code/quick/".
	app.prevQuery = "/d quick"
	app.query = "/d quick/"
	app.handleQueryChanged()
	if app.query != "/d /c/code/quick/" {
		t.Fatalf("slash autocomplete query = %q, want %q", app.query, "/d /c/code/quick/")
	}

	// Switch to English and verify immediate UI update.
	app.lang = i18n.LangEN
	tt.Frame()
	if !tt.HasText("Open") || !tt.HasText("Copy") {
		t.Fatalf("expected English folder action labels, got texts: %v", tt.Texts())
	}

	// Custom prefixes from config should route accordingly.
	customApp := NewApp(config.Config{
		Language: "zh",
		Prefixes: config.Prefixes{File: "/file", Folder: "/dir", Service: "/svc", Program: ".", Help: "/h"},
	})
	customApp.services.SetServices([]service.Info{
		{Name: "Spooler", DisplayName: "Print Spooler", State: "running", StartType: "automatic"},
	})
	customApp.query = "/svc spool"
	customApp.filter()
	if len(customApp.results) != 1 || customApp.results[0].ServiceName != "Spooler" {
		t.Fatalf("custom service prefix results = %+v, want Spooler", customApp.results)
	}

	// "/help " route lists commands and pressing primary action activates the chosen command.
	app.lang = i18n.LangZH
	app.query = "/help "
	app.filter()
	tt.Frame()
	if len(app.results) < 4 {
		t.Fatalf("help results = %d, want at least 4", len(app.results))
	}
	if !tt.HasText("帮助 (/help)") {
		t.Fatalf("expected help mode badge in texts: %v", tt.Texts())
	}
	// Select File search help item (index 1) and run primary action -> switches query to "/f ".
	app.choose(1)
	app.runSelectedAction(launcher.ActionPrimary)
	if app.query != "/f " || app.parsed.Mode != launcher.ModeFile {
		t.Fatalf("executing help command row yielded query=%q mode=%v, want \"/f \" / ModeFile", app.query, app.parsed.Mode)
	}
}

func TestServiceMemoryAndHelpTexts(t *testing.T) {
	app := NewApp(config.Config{Language: "zh"})
	app.programs = program.NewIndex(nil)
	app.services.SetServices([]service.Info{
		{Name: "Spooler", DisplayName: "Print Spooler", State: "running", StartType: "automatic"},
		{Name: "wuauserv", DisplayName: "Windows Update", State: "stopped", StartType: "manual"},
	})

	// Failures and unobserved elevated operations must not become remembered.
	app.recordServiceOperation("Spooler", "running", errors.New("access denied"))
	if app.lastServiceName != "" {
		t.Fatalf("failed operation recorded %q, want empty", app.lastServiceName)
	}
	app.recordServiceOperation("Spooler", "", nil)
	if app.lastServiceName != "" {
		t.Fatalf("unobserved elevated operation recorded %q, want empty", app.lastServiceName)
	}
	app.recordServiceOperation("wuauserv", "stopped", nil)
	if app.lastServiceName != "wuauserv" {
		t.Fatalf("confirmed operation recorded %q, want wuauserv", app.lastServiceName)
	}

	// Entering the empty service list re-selects the remembered service.
	app.query = "/s "
	app.filter()
	if len(app.results) < 2 {
		t.Fatalf("service results = %d, want at least 2", len(app.results))
	}
	if app.chosen < 0 || app.chosen >= len(app.results) || app.results[app.chosen].ServiceName != "wuauserv" {
		t.Fatalf("remembered service not selected: chosen=%d results=%+v", app.chosen, app.results)
	}

	// A non-empty keyword query keeps normal ranking.
	app.query = "/s spool"
	app.filter()
	if len(app.results) == 0 || app.results[app.chosen].ServiceName != "Spooler" {
		t.Fatalf("non-empty service query selected %+v, want Spooler", app.results)
	}

	// Help with the program prefix disabled must not advertise "." or offer a Use action.
	disabled := NewApp(config.Config{
		Language: "zh",
		Prefixes: config.Prefixes{File: "/f", Folder: "/d", Service: "/s", Program: "", Help: "/help"},
	})
	tr := disabled.tr()
	helpAll := disabled.helpResults("")
	var progRes, cfgRes *launcher.Result
	for i := range helpAll {
		switch helpAll[i].ID {
		case "help:program":
			progRes = &helpAll[i]
		case "help:config":
			cfgRes = &helpAll[i]
		}
	}
	if progRes == nil || cfgRes == nil {
		t.Fatalf("helpResults missing program/config entries: %+v", helpAll)
	}
	if progRes.Title != tr.HelpProgTitleNoPrefix || progRes.Path != "" || len(progRes.Actions) != 0 {
		t.Fatalf("disabled program prefix help entry = %+v", progRes)
	}
	if len(cfgRes.Actions) == 0 || cfgRes.Actions[0].Tooltip != tr.ActOpenConfigTip {
		t.Fatalf("config primary tooltip = %+v, want %q", cfgRes.Actions, tr.ActOpenConfigTip)
	}
	if !strings.Contains(cfgRes.Subtitle, "Alt+Space") {
		t.Fatalf("config help subtitle should show active hotkey fallback chain, got %q", cfgRes.Subtitle)
	}
}

func TestServiceResultNotify(t *testing.T) {
	zh := i18n.Text(i18n.LangZH)
	en := i18n.Text(i18n.LangEN)
	errBoom := errors.New("access denied")

	cases := []struct {
		name       string
		tr         i18n.Strings
		display    string
		op         service.Operation
		finalState string
		err        error
		wantTitle  string
		wantBody   string
	}{
		{"toggle started", zh, "Print Spooler", service.OpToggle, "running", nil, "Print Spooler", "启动成功，当前状态：运行中"},
		{"toggle stopped", zh, "Print Spooler", service.OpToggle, "stopped", nil, "Print Spooler", "停止成功，当前状态：已停止"},
		{"restart", zh, "Print Spooler", service.OpRestart, "running", nil, "Print Spooler", "重启成功，当前状态：运行中"},
		{"elevated pending", zh, "Print Spooler", service.OpToggle, "", nil, "Print Spooler", "启动已以管理员身份发起，正在执行…"},
		{"failure", zh, "Print Spooler", service.OpToggle, "", errBoom, "Print Spooler", "启动失败：access denied"},
		{"english success", en, "Print Spooler", service.OpToggle, "running", nil, "Print Spooler", "Start succeeded, current state: Running"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			title, body := serviceResultNotify(tc.tr, tc.display, tc.op, tc.finalState, tc.err)
			if title != tc.wantTitle || body != tc.wantBody {
				t.Fatalf("serviceResultNotify = (%q, %q), want (%q, %q)", title, body, tc.wantTitle, tc.wantBody)
			}
		})
	}
}

func TestRenderAppIcon(t *testing.T) {
	iconImg := RenderAppIcon(32)
	nonZero := 0
	for i := 3; i < len(iconImg.Pix); i += 4 {
		if iconImg.Pix[i] > 0 {
			nonZero++
		}
	}
	if nonZero == 0 || iconImg.NRGBAAt(0, 0).A != 0 {
		t.Fatalf("unexpected RenderAppIcon(32): nonZero=%d cornerAlpha=%d", nonZero, iconImg.NRGBAAt(0, 0).A)
	}
}
