package ui

import (
	"github.com/egoist/mygo"
	"win-quick/internal/applog"
	"win-quick/internal/config"
	"win-quick/internal/i18n"
	"win-quick/internal/winapi"
)

func (a *App) setupTray() {
	var err error
	a.tray, err = mygo.NewTray(mygo.TrayOptions{
		ID:      "win-quick",
		Icon:    trayIcon(),
		ToolTip: "WinQuick",
	})
	if err != nil {
		applog.Warnf("tray setup failed: %v", err)
		return
	}
	a.updateTrayMenu()
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.tray.Destroy() })
}

func (a *App) updateTrayMenu() {
	if a.tray == nil {
		return
	}
	tr := a.tr()
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{
			Label:       tr.TrayOpen,
			Accelerator: a.shortcut,
			Click:       func(*mygo.MenuItem, *mygo.Window) { a.Show() },
		},
		{
			Label: tr.TrayRefresh,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.refreshPrograms()
				a.refreshServices(true)
			},
		},
		mygo.Separator(),
		{
			Label: tr.TrayOpenConfig,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				cfgPath := config.Path("win-quick.json")
				_ = config.EnsureFile()
				if err := winapi.OpenProgram(cfgPath); err != nil {
					applog.Warnf("open config %s: %v", cfgPath, err)
				}
			},
		},
		{
			Label: tr.TrayReloadConfig,
			Click: func(*mygo.MenuItem, *mygo.Window) { a.ReloadConfig() },
		},
		{
			Label: tr.TrayOpenLog,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				logPath := config.Path("win-quick.log")
				if err := winapi.OpenProgram(logPath); err != nil {
					applog.Warnf("open log %s: %v", logPath, err)
				}
			},
		},
		{
			Label: tr.TrayOpenAppDir,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if err := winapi.OpenNewExplorerWindow(config.ExeDir()); err != nil {
					applog.Warnf("open app dir: %v", err)
				}
			},
		},
		mygo.Separator(),
		{
			Label: tr.TrayLanguage,
			Submenu: []*mygo.MenuItem{
				{
					Label:   tr.TrayLangZH,
					Type:    mygo.MenuItemRadio,
					Checked: a.lang == i18n.LangZH,
					Click:   func(*mygo.MenuItem, *mygo.Window) { a.SetLanguage(i18n.LangZH) },
				},
				{
					Label:   tr.TrayLangEN,
					Type:    mygo.MenuItemRadio,
					Checked: a.lang == i18n.LangEN,
					Click:   func(*mygo.MenuItem, *mygo.Window) { a.SetLanguage(i18n.LangEN) },
				},
			},
		},
		{
			Label:   tr.TrayLogin,
			Type:    mygo.MenuItemCheckbox,
			ID:      "login",
			Checked: mygo.App.OpenAtLogin(),
			Click: func(it *mygo.MenuItem, _ *mygo.Window) {
				if err := mygo.App.SetOpenAtLogin(it.Checked); err != nil {
					applog.Warnf("set open at login: %v", err)
				}
			},
		},
		mygo.Separator(),
		{
			Label: tr.TrayQuit,
			Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() },
		},
	})
	a.tray.SetMenu(menu)
}

// ReloadConfig reloads win-quick.json, updates language/log level/prefixes/hotkeys, and refreshes the UI.
func (a *App) ReloadConfig() {
	cfg := config.EnsureFile()
	a.lang = i18n.Normalize(cfg.Language)
	a.logLevel = applog.NormalizeLevel(cfg.LogLevel)
	applog.SetLevelString(a.logLevel)
	a.hotkeys = config.NormalizeHotkeys(cfg.Hotkeys)
	a.prefixes = toLauncherPrefixes(cfg.Prefixes)
	a.everythingExeChecked = false

	if a.panel != nil {
		a.registerHotkeys()
	}
	a.updateTrayMenu()
	a.filter()
	a.statusMsg = a.tr().StatusConfigReloaded
	applog.Infof("WinQuick: configuration reloaded (lang=%s, log_level=%s)", a.lang, a.logLevel)
	if a.panel != nil {
		a.panel.Update(func() {})
	}
}
