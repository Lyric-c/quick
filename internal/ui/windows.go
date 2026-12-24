package ui

import (
	"fmt"

	"quick/internal/launcher"
	"quick/internal/provider/window"
	"quick/internal/winapi"
)

type windowSnapshot struct {
	items   []window.Info
	loading bool
	err     error
}

// Enumerate once per visit. Keystrokes re-filter the snapshot, including
// those typed while EnumWindows is still running.
func (a *App) searchWindows() {
	if a.windows == nil {
		snapshot := &windowSnapshot{}
		a.windows = snapshot
		if panel := a.panel; panel != nil {
			snapshot.loading = true
			go func() {
				items, err := window.List()
				panel.Update(func() {
					if a.windows != snapshot {
						return
					}
					snapshot.loading = false
					snapshot.items, snapshot.err = items, err
					a.filter()
				})
			}()
		}
	}
	if a.windows.err != nil {
		a.statusMsg = fmt.Sprintf(a.tr().WindowErrorFmt, a.windows.err)
	}
	a.results = window.Search(a.windows.items, a.parsed.Term, maxResults)
}

func (a *App) executeWindowAction(r launcher.Result, action launcher.ActionID) {
	if a.windows == nil {
		return
	}
	var err error
	switch action {
	case launcher.ActionPrimary:
		err = window.Activate(r.WindowHandle, r.ProcessID)
	case launcher.ActionCloseWindow:
		err = window.Close(r.WindowHandle, r.ProcessID)
	case launcher.ActionNewInstance:
		if r.Path == "" {
			return
		}
		err = winapi.OpenProgram(r.Path)
	default:
		return
	}
	if err != nil {
		a.notifyFailure(r.Title, err)
		return
	}
	a.hide()
}

func (a *App) runModifiedEnter() {
	if a.parsed.Mode == launcher.ModeWindow {
		a.runSelectedAction(launcher.ActionNewInstance)
		return
	}
	a.runSelectedAction(launcher.ActionRunAsAdmin)
}
