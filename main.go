package main

import (
	"fmt"
	"os"
	"runtime/debug"

	"github.com/egoist/mygo"
	"quick/internal/applog"
	"quick/internal/config"
	"quick/internal/i18n"
	"quick/internal/keymap"
	"quick/internal/provider/service"
	app "quick/internal/ui"
)

func main() {
	exeDir := config.ExeDir()
	logPath := config.Path("quick.log")
	cleanupLog, _ := applog.Init(logPath, applog.LevelWarn)
	defer cleanupLog()

	cfg := config.EnsureFile()
	applog.SetLevelString(cfg.LogLevel)
	applog.Infof("Quick: log initialized at %s (level=%s, args=%v)", logPath, applog.GetLevel(), os.Args)

	tr := i18n.Text(i18n.Normalize(cfg.Language))

	defer func() {
		if r := recover(); r != nil {
			applog.Errorf("fatal panic: %v\n%s", r, debug.Stack())
			mygo.Dialog.Error(tr.DialogErrTitle, fmt.Sprintf("%v", r))
		}
	}()

	// Elevated helper mode triggered via UAC when modifying a protected Windows service.
	if len(os.Args) >= 4 && os.Args[1] == "--svc-action" {
		if err := service.RunElevatedAction(os.Args[3], service.Operation(os.Args[2])); err != nil {
			applog.Errorf("elevated service action failed: %v", err)
			os.Exit(1)
		}
		return
	}

	// Background keyboard remapping engine (spawned by Quick or the elevated logon task).
	if len(os.Args) >= 2 && os.Args[1] == "--keymap-engine" {
		taskMode := false
		for _, arg := range os.Args[2:] {
			if arg == "--cover-elevated" {
				taskMode = true
				break
			}
		}
		if err := keymap.RunEngine(config.Path("quick.json"), taskMode); err != nil {
			applog.Errorf("keymap engine failed: %v", err)
			os.Exit(1)
		}
		return
	}

	// Elevated helper mode for installing/removing the keymap scheduled task.
	if len(os.Args) >= 3 && os.Args[1] == "--keymap-task" {
		if err := keymap.RunTaskCommand(os.Args[2]); err != nil {
			applog.Errorf("keymap task command %q failed: %v", os.Args[2], err)
			os.Exit(1)
		}
		return
	}

	// Keep all app-managed logs, user data, and cache files inside the executable directory.
	mygo.App.SetPath(mygo.PathLogs, exeDir)
	mygo.App.SetPath(mygo.PathUserData, exeDir)
	mygo.App.SetPath(mygo.PathAppData, exeDir)
	mygo.App.SetPath(mygo.PathCache, exeDir)
	mygo.App.SetName("Quick")

	if !mygo.App.RequestSingleInstanceLock() {
		applog.Infof("Quick: another instance is already running; forwarded activation")
		return
	}

	launcherApp := app.NewApp(cfg)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnSecondInstance(func([]string, string) {
		applog.Infof("Quick: second instance activated")
		launcherApp.Show()
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		launcherApp.SetQuitting(true)
		launcherApp.SaveState()
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		launcherApp.SaveState()
	})
	mygo.App.OnQuitCanceled(func() { launcherApp.SetQuitting(false) })
	mygo.App.WhenReady(launcherApp.Ready)

	applog.Infof("Quick: starting event loop")
	if err := mygo.App.Run(); err != nil {
		applog.Errorf("Quick: App.Run failed: %v", err)
		mygo.Dialog.Error(tr.DialogErrTitle, err.Error())
		os.Exit(1)
	}
	launcherApp.SaveState()
}
