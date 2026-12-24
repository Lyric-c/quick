package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"quick/internal/applog"
	"quick/internal/i18n"
	"quick/internal/launcher"
	"quick/internal/provider/service"
	"quick/internal/winapi"
)

func (a *App) runSelectedAction(action launcher.ActionID) {
	if a.chosen < 0 || a.chosen >= len(a.results) {
		return
	}
	a.executeAction(a.results[a.chosen], action)
}

func (a *App) executeAction(res launcher.Result, action launcher.ActionID) {
	switch res.Kind {
	case launcher.KindWindow:
		a.executeWindowAction(res, action)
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
				a.notifyFailure(res.Title, err)
				return
			}
			a.programs.RecordLaunch(res.Path)
			return
		}
		if err := winapi.OpenProgram(res.Path); err != nil {
			applog.Warnf("open %s: %v", res.Path, err)
			a.notifyFailure(res.Title, err)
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
			a.notifyFailure(res.Title, err)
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
			a.notifyFailure(res.Title, err)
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
			a.notifyFailure(res.Title, err)
		}
	case launcher.ActionRunAsAdmin:
		if res.IsDir {
			return
		}
		a.hide()
		if err := winapi.RunAsAdmin(res.Path, ""); err != nil {
			applog.Warnf("runas file %s: %v", res.Path, err)
			a.notifyFailure(res.Title, err)
		}
	case launcher.ActionOpenFolder:
		a.hide()
		if err := winapi.OpenContainingFolder(res.Path); err != nil {
			applog.Warnf("open containing folder %s: %v", res.Path, err)
			a.notifyFailure(res.Title, err)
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
			a.notifyFailure(res.Title, err)
			return
		}
		if res.Badge != "missing" {
			a.folders.Record(res.Path)
		}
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
			a.notifyFailure(res.Title, err)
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
				a.notifyFailure(res.Title, err)
			}
		case launcher.ActionOpenFolder:
			a.hide()
			if err := winapi.OpenContainingFolder(res.Path); err != nil {
				applog.Warnf("open config folder %s: %v", res.Path, err)
				a.notifyFailure(res.Title, err)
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
			a.notifyFailure(res.Title, err)
		}
	case launcher.ActionPrimary:
		a.runServiceControl(res, service.OpToggle, false)
	case launcher.ActionRunAsAdmin:
		a.runServiceControl(res, service.OpToggle, true)
	case launcher.ActionRestart:
		a.runServiceControl(res, service.OpRestart, false)
	}
}

func (a *App) runServiceControl(res launcher.Result, op service.Operation, forceAdmin bool) {
	name := res.ServiceName
	display := res.Title
	if strings.TrimSpace(display) == "" {
		display = name
	}
	panel := a.panel
	a.hide()
	go func() {
		state, err := service.Control(name, op, forceAdmin)
		if err != nil {
			applog.Warnf("service %s %s: %v", op, name, err)
		}
		finish := func() {
			a.recordServiceOperation(name, state, err)
			if err == nil && state != "" {
				a.refreshServices(true)
			}
			a.notifyServiceResult(display, name, op, state, err)
		}
		if panel != nil {
			panel.Update(finish)
		} else {
			finish()
		}
	}()
}

// recordServiceOperation remembers only a service operation whose final state
// was confirmed by SCM; failures and unobserved elevated operations do not count.
func (a *App) recordServiceOperation(name, finalState string, err error) {
	if err == nil && finalState != "" {
		a.lastServiceName = name
	}
}

// serviceResultNotify builds the toast title/body for a finished service
// operation. An empty finalState with no error means the operation was
// handed to an elevated helper whose outcome this process cannot observe.
func serviceResultNotify(tr i18n.Strings, display string, op service.Operation, finalState string, err error) (title, body string) {
	title = display
	verb := serviceOpVerb(tr, op, finalState)
	if err != nil {
		body = fmt.Sprintf(tr.NotifySvcFailFmt, verb, err.Error())
		return title, body
	}
	if finalState == "" {
		body = fmt.Sprintf(tr.NotifySvcElevatedFmt, verb)
		return title, body
	}
	body = fmt.Sprintf(tr.NotifySvcSuccessFmt, verb, tr.ServiceState(finalState))
	return title, body
}

func serviceOpVerb(tr i18n.Strings, op service.Operation, finalState string) string {
	switch op {
	case service.OpRestart:
		return tr.ActRestartLabel
	case service.OpStart:
		return tr.ActStartLabel
	case service.OpStop:
		return tr.ActStopLabel
	case service.OpResume:
		return tr.ActResumeLabel
	default: // OpToggle: verb follows the state actually reached.
		if finalState == "stopped" {
			return tr.ActStopLabel
		}
		return tr.ActStartLabel
	}
}

func (a *App) notifyServiceResult(display, name string, op service.Operation, finalState string, err error) {
	title, body := serviceResultNotify(a.tr(), display, op, finalState, err)
	if !mygo.NotificationsSupported() {
		applog.Warnf("service notification unavailable: %s %s", title, body)
		return
	}
	n := mygo.NewNotification(mygo.NotificationOptions{
		ID:    "svc:" + name,
		Title: title,
		Body:  body,
	})
	if err := n.Show(); err != nil {
		applog.Warnf("show service notification: %v", err)
	}
}

func (a *App) notifyInfo(id, title, body string) {
	if !mygo.NotificationsSupported() {
		return
	}
	if strings.TrimSpace(title) == "" {
		title = "Quick"
	}
	n := mygo.NewNotification(mygo.NotificationOptions{
		ID:    id,
		Title: title,
		Body:  body,
	})
	if showErr := n.Show(); showErr != nil {
		applog.Warnf("show notification %q: %v", id, showErr)
	}
}

func (a *App) reportTrayStatus(id, msg string) {
	a.statusMsg = msg
	if a.panel == nil || !a.panel.IsVisible() {
		a.notifyInfo(id, "Quick", msg)
	}
}

func (a *App) notifyFailure(title string, err error) {
	if err == nil {
		return
	}
	a.notifyInfo("fail:"+title, title, fmt.Sprintf(a.tr().NotifyActionFailFmt, err.Error()))
}

func localizedAction(tr i18n.Strings, res launcher.Result, act launcher.ActionButton) (label, tip string) {
	switch act.ID {
	case launcher.ActionCloseWindow:
		return tr.ActCloseWindow, tr.ActCloseWindowTip
	case launcher.ActionNewInstance:
		return tr.ActNewInstance, tr.ActNewInstanceTip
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
		if res.Kind == launcher.KindWindow {
			return tr.ActSwitch, tr.ActSwitchTip
		}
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
				return tr.ActOpenLabel, tr.ActOpenConfigTip
			}
			return tr.ActUseCmdLabel, tr.ActUseCmdTip
		}
		if res.Kind == launcher.KindProgram || res.Kind == launcher.KindFile {
			return tr.ActOpenLabel, tr.ActOpenTip
		}
		if res.Kind == launcher.KindCommand {
			return tr.ActUseCmdLabel, tr.ActUseCmdTip
		}
	}
	return act.Label, act.Tooltip
}
