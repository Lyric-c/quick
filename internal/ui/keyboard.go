package ui

import (
	"time"

	"quick/internal/applog"
	"quick/internal/config"
	"quick/internal/keymap"
	"quick/internal/winapi"
)

const (
	keymapSyncDelay         = 500 * time.Millisecond
	keymapWatchdogInterval  = 5 * time.Second
	keymapTaskChangeTimeout = 60 * time.Second
)

func (a *App) saveConfig() {
	cfg := config.Config{
		Language: string(a.lang),
		LogLevel: a.logLevel,
		Hotkeys:  a.hotkeys,
		Prefixes: config.Prefixes{
			File:    a.prefixes.File,
			Folder:  a.prefixes.Folder,
			Service: a.prefixes.Service,
			Window:  a.prefixes.Window,
			Program: a.prefixes.Program,
			Help:    a.prefixes.Help,
		},
		Keyboard: a.keyboard,
	}
	if err := config.Save(cfg); err != nil {
		applog.Errorf("save config: %v", err)
	}
}

func (a *App) syncKeymapEngine() {
	if a.quitting || a.keymapElevatePending {
		return
	}
	if !a.keyboard.Enabled {
		return
	}
	if keymap.EngineRunning() {
		return
	}
	if a.keyboard.CoverElevated {
		a.syncElevatedKeymapAsync()
		return
	}
	if a.localKeymap != nil {
		return
	}
	a.startLocalKeymapEngine()
}

func (a *App) syncElevatedKeymapAsync() {
	if a.keymapTaskCheckPending {
		return
	}
	a.keymapTaskCheckPending = true
	panel := a.panel
	go func() {
		installed := keymap.TaskInstalled()
		var startErr error
		if installed {
			startErr = keymap.StartTaskEngine()
		}
		finish := func() {
			a.keymapTaskCheckPending = false
			if a.quitting || a.keymapElevatePending || !a.keyboard.Enabled {
				return
			}
			if keymap.EngineRunning() {
				return
			}
			if installed && startErr == nil {
				return
			}
			if startErr != nil {
				applog.Warnf("start elevated keymap task: %v", startErr)
			}
			if a.localKeymap == nil {
				a.startLocalKeymapEngine()
			}
		}
		if panel != nil {
			panel.Update(finish)
		} else {
			finish()
		}
	}()
}

func (a *App) startKeymapWatchdog() {
	if a.keymapWatchdogScheduled || a.panel == nil {
		return
	}
	a.keymapWatchdogScheduled = true
	panel := a.panel
	time.AfterFunc(keymapWatchdogInterval, func() {
		panel.Update(func() {
			a.keymapWatchdogScheduled = false
			if a.quitting {
				return
			}
			a.syncKeymapEngine()
			a.startKeymapWatchdog()
		})
	})
}

func (a *App) startLocalKeymapEngine() {
	if winapi.IsElevated() {
		if a.keyboard.CoverElevated {
			applog.Infof("Quick is running elevated; local keymap engine inherits admin privileges")
		} else {
			applog.Infof("Quick is running elevated; local keymap engine will skip elevated foreground windows")
		}
	}
	eng, err := keymap.StartLocalEngine()
	if err != nil {
		applog.Warnf("start local keymap engine: %v", err)
		return
	}
	a.localKeymap = eng
	done := eng.Done()
	panel := a.panel
	go func() {
		<-done
		finish := func() {
			if a.localKeymap == eng {
				a.localKeymap = nil
			}
			if !a.quitting && a.keyboard.Enabled {
				a.scheduleKeymapSync(keymapSyncDelay)
			}
		}
		if panel != nil {
			panel.Update(finish)
		} else {
			finish()
		}
	}()
}

func (a *App) stopLocalKeymapEngine() {
	if a.localKeymap != nil {
		a.localKeymap.Stop()
		a.localKeymap = nil
		return
	}
	keymap.ShutdownRunningEngine()
}

func (a *App) scheduleKeymapSync(delay time.Duration) {
	if a.keymapSyncScheduled {
		return
	}
	panel := a.panel
	if panel == nil {
		return
	}
	a.keymapSyncScheduled = true
	time.AfterFunc(delay, func() {
		panel.Update(func() {
			a.keymapSyncScheduled = false
			if !a.quitting {
				a.syncKeymapEngine()
			}
		})
	})
}

func (a *App) toggleKeyboardEnabled() {
	a.keyboard.Enabled = !a.keyboard.Enabled
	a.saveConfig()
	a.updateTrayMenu()
	if a.keyboard.Enabled {
		a.reportTrayStatus("keymap-toggle", a.tr().StatusKeyboardOn)
		a.syncKeymapEngine()
	} else {
		a.stopLocalKeymapEngine()
		a.reportTrayStatus("keymap-toggle", a.tr().StatusKeyboardOff)
	}
	a.syncWindowHeight()
	if a.panel != nil {
		a.panel.Update(func() {})
	}
}

func (a *App) toggleKeyboardElevated() {
	if a.keymapElevatePending || keymap.SessionShellElevated() {
		a.updateTrayMenu()
		return
	}
	enable := !a.keyboard.CoverElevated
	a.keymapElevatePending = true
	a.updateTrayMenu()
	if enable {
		a.stopLocalKeymapEngine()
	} else {
		// Ask any running (possibly elevated) engine to exit before the helper
		// removes the task, keeping process overlap minimal.
		keymap.ShutdownRunningEngine()
	}
	panel := a.panel
	go func() {
		action := "remove"
		if enable {
			action = "install"
		}
		err := keymap.RequestTaskChange(action, keymapTaskChangeTimeout)
		finish := func() {
			a.keymapElevatePending = false
			if err != nil {
				applog.Warnf("keymap task %s failed: %v", action, err)
				a.notifyFailure(a.tr().TrayKeyboardElevated, err)
				a.syncKeymapEngine()
				a.updateTrayMenu()
				if a.panel != nil {
					a.panel.Update(func() {})
				}
				return
			}
			a.keyboard.CoverElevated = enable
			a.saveConfig()
			a.updateTrayMenu()
			a.scheduleKeymapSync(keymapSyncDelay)
			if a.panel != nil {
				a.panel.Update(func() {})
			}
		}
		if panel != nil {
			panel.Update(finish)
		} else {
			finish()
		}
	}()
}
