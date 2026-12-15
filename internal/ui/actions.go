package ui

import (
	"github.com/egoist/mygo"
	"win-quick/internal/applog"
	"win-quick/internal/i18n"
	"win-quick/internal/launcher"
	"win-quick/internal/provider/service"
	"win-quick/internal/winapi"
)

func (a *App) runSelectedAction(action launcher.ActionID) {
	if a.chosen < 0 || a.chosen >= len(a.results) {
		return
	}
	a.executeAction(a.results[a.chosen], action)
}

func (a *App) executeAction(res launcher.Result, action launcher.ActionID) {
	switch res.Kind {
	case launcher.KindProgram:
		a.executeProgramAction(res, action)
	case launcher.KindService:
		a.executeServiceAction(res, action)
	case launcher.KindFile:
		a.executeFileAction(res, action)
	case launcher.KindFolder:
		a.executeFolderAction(res, action)
	case launcher.KindHelp:
		a.executeHelpAction(res, action)
	case launcher.KindCommand:
		a.executeCommandAction(res, action)
	case launcher.KindNotice:
		a.executeNoticeAction(res, action)
	}
}

func (a *App) executeProgramAction(res launcher.Result, action launcher.ActionID) {
	switch action {
	case launcher.ActionPrimary:
		a.hide()
		if res.IsUWP {
			if err := mygo.Shell.LaunchApp(mygo.InstalledApp{Name: res.Title, Path: res.Path}); err != nil {
				applog.Warnf("launch app %s: %v", res.Path, err)
				return
			}
			a.programs.RecordLaunch(res.Path)
			return
		}
		if err := winapi.OpenProgram(res.Path); err != nil {
			applog.Warnf("open %s: %v", res.Path, err)
			return
		}
		a.programs.RecordLaunch(res.Path)
	case launcher.ActionRunAsAdmin:
		if res.IsUWP {
			return
		}
		a.hide()
		if err := winapi.RunAsAdmin(res.Path, ""); err != nil {
			applog.Warnf("runas %s: %v", res.Path, err)
			return
		}
		a.programs.RecordLaunch(res.Path)
	case launcher.ActionOpenFolder:
		if res.IsUWP {
			return
		}
		a.hide()
		if err := winapi.OpenContainingFolder(res.Path); err != nil {
			applog.Warnf("open folder %s: %v", res.Path, err)
		}
	case launcher.ActionCopyPath:
		mygo.Clipboard.WriteText(res.Path)
		a.hide()
	}
}

func (a *App) executeFileAction(res launcher.Result, action launcher.ActionID) {
	switch action {
	case launcher.ActionPrimary:
		a.hide()
		if err := winapi.OpenProgram(res.Path); err != nil {
			applog.Warnf("open file %s: %v", res.Path, err)
		}
	case launcher.ActionRunAsAdmin:
		if res.IsDir {
			return
		}
		a.hide()
		if err := winapi.RunAsAdmin(res.Path, ""); err != nil {
			applog.Warnf("runas file %s: %v", res.Path, err)
		}
	case launcher.ActionOpenFolder:
		a.hide()
		if err := winapi.OpenContainingFolder(res.Path); err != nil {
			applog.Warnf("open containing folder %s: %v", res.Path, err)
		}
	case launcher.ActionCopyPath:
		mygo.Clipboard.WriteText(res.Path)
		a.hide()
	}
}

func (a *App) executeFolderAction(res launcher.Result, action launcher.ActionID) {
	switch action {
	case launcher.ActionPrimary, launcher.ActionOpenFolder:
		a.hide()
		if err := winapi.OpenNewExplorerWindow(res.Path); err != nil {
			applog.Warnf("open folder %s: %v", res.Path, err)
			return
		}
		a.folders.Record(res.Path)
	case launcher.ActionCopyPath:
		mygo.Clipboard.WriteText(res.Path)
		a.hide()
	}
}

func (a *App) executeNoticeAction(res launcher.Result, action launcher.ActionID) {
	if res.Path == "" {
		return
	}
	if action == launcher.ActionPrimary || action == launcher.ActionLaunchEverything {
		a.hide()
		if err := winapi.OpenProgram(res.Path); err != nil {
			applog.Warnf("launch everything %s: %v", res.Path, err)
		}
	}
}

func (a *App) executeHelpAction(res launcher.Result, action launcher.ActionID) {
	if res.Badge == "config" {
		switch action {
		case launcher.ActionPrimary:
			a.hide()
			if err := winapi.OpenProgram(res.Path); err != nil {
				applog.Warnf("open config %s: %v", res.Path, err)
			}
		case launcher.ActionOpenFolder:
			a.hide()
			if err := winapi.OpenContainingFolder(res.Path); err != nil {
				applog.Warnf("open config folder %s: %v", res.Path, err)
			}
		case launcher.ActionCopyPath:
			mygo.Clipboard.WriteText(res.Path)
			a.hide()
		}
		return
	}
	a.executeCommandAction(res, action)
}

func (a *App) executeCommandAction(res launcher.Result, action launcher.ActionID) {
	if action == launcher.ActionPrimary && res.Path != "" {
		a.query = res.Path
		a.pendingCaretEnd = true
		a.handleQueryChanged()
	} else if action == launcher.ActionCopyPath && res.Path != "" {
		mygo.Clipboard.WriteText(res.Path)
		a.hide()
	}
}

func (a *App) executeServiceAction(res launcher.Result, action launcher.ActionID) {
	switch action {
	case launcher.ActionCopyPath:
		mygo.Clipboard.WriteText(res.ServiceName)
		a.hide()
	case launcher.ActionOpenServices:
		a.hide()
		if err := winapi.OpenServicesMSC(); err != nil {
			applog.Warnf("open services.msc: %v", err)
		}
	case launcher.ActionPrimary:
		a.runServiceControl(res.ServiceName, service.OpToggle, false)
	case launcher.ActionRunAsAdmin:
		a.runServiceControl(res.ServiceName, service.OpToggle, true)
	case launcher.ActionRestart:
		a.runServiceControl(res.ServiceName, service.OpRestart, false)
	}
}

func (a *App) runServiceControl(name string, op service.Operation, forceAdmin bool) {
	a.hide()
	go func() {
		if err := service.Control(name, op, forceAdmin); err != nil {
			applog.Warnf("service %s %s: %v", op, name, err)
			if a.panel != nil {
				a.panel.Update(func() {
					a.statusMsg = err.Error()
				})
			}
			return
		}
		a.refreshServices(true)
	}()
}

func localizedAction(tr i18n.Strings, res launcher.Result, act launcher.ActionButton) (label, tip string) {
	switch act.ID {
	case launcher.ActionRunAsAdmin:
		return tr.ActAdminLabel, tr.ActAdminTip
	case launcher.ActionOpenFolder:
		return tr.ActFolderLabel, tr.ActFolderTip
	case launcher.ActionCopyPath:
		return tr.ActCopyLabel, tr.ActCopyTip
	case launcher.ActionRestart:
		return tr.ActRestartLabel, tr.ActRestartTip
	case launcher.ActionOpenServices:
		return tr.ActServicesLab, tr.ActServicesTip
	case launcher.ActionLaunchEverything:
		return tr.ActLaunchEverythingLabel, tr.ActLaunchEverythingTip
	case launcher.ActionPrimary:
		if res.Kind == launcher.KindService {
			switch res.ServiceState {
			case "running":
				return tr.ActStopLabel, tr.ActStopTip
			case "paused":
				return tr.ActResumeLabel, tr.ActResumeTip
			default:
				return tr.ActStartLabel, tr.ActStartTip
			}
		}
		if res.Kind == launcher.KindFolder {
			return tr.ActOpenDirLabel, tr.ActOpenDirTip
		}
		if res.Kind == launcher.KindHelp {
			if res.Badge == "config" {
				return tr.ActOpenDirLabel, tr.ActFolderTip
			}
			return tr.ActUseCmdLabel, tr.ActUseCmdTip
		}
		if res.Kind == launcher.KindCommand {
			return tr.ActUseCmdLabel, tr.ActUseCmdTip
		}
	}
	return act.Label, act.Tooltip
}
