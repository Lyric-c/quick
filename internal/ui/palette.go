package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	mui "github.com/egoist/mygo/ui"
	"quick/internal/applog"
	"quick/internal/config"
	"quick/internal/i18n"
	"quick/internal/keymap"
	"quick/internal/launcher"
	"quick/internal/provider/everything"
	"quick/internal/provider/folder"
	"quick/internal/provider/program"
	"quick/internal/provider/service"
)

const (
	panelWidth      = 680
	searchBarHeight = 68
	rowHeight       = 56
	footerHeight    = 32
	emptyBodyHeight = 56
	maxPanelHeight  = 460
	iconSize        = 28
	maxResults      = 50

	everythingDebounce = 65 * time.Millisecond
	serviceRefreshTTL  = 8 * time.Second
	programRefreshTTL  = 10 * time.Minute
)

var (
	windowSVG  = mui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 9h18"/></svg>`))
	searchSVG  = mui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></svg>`))
	serviceSVG = mui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.26.6.85 1 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>`))
	folderSVG  = mui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>`))
	fileSVG    = mui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/></svg>`))
	helpSVG    = mui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><path d="M9.09 9a3 3 0 0 1 5.83 1c0 2-3 3-3 3"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>`))
	alertSVG   = mui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>`))
)

// App coordinates the launcher window, tray icon, global shortcut, and search providers.
type App struct {
	panel    *mygo.Window
	tray     *mygo.Tray
	shortcut string
	hotkeys  []string
	lang     i18n.Lang
	logLevel string
	prefixes launcher.Prefixes
	keyboard config.Keyboard

	programs *program.Index
	services *service.Index
	folders  *folder.History
	windows  *windowSnapshot

	query                 string
	prevQuery             string
	pendingCaretEnd       bool
	parsed                launcher.ParsedQuery
	results               []launcher.Result
	chosen                int
	list                  mui.ListState
	input                 mui.Handle
	hasTextSel            bool
	icons                 *iconCache
	statusMsg             string
	lastServiceName       string
	serviceRefreshPending bool
	iconPx                int
	lastHeight            int
	shownAt               time.Time
	quitting              bool
	quitShutdownDone      bool

	localKeymap             *keymap.LocalEngine
	keymapSyncScheduled     bool
	keymapWatchdogScheduled bool
	keymapElevatePending    bool
	keymapTaskCheckPending  bool

	searchCancel         context.CancelFunc
	searchTimer          *time.Timer
	searchLoading        bool
	folderSlots          chan struct{}
	everythingExe        string
	everythingExeChecked bool
}

func toLauncherPrefixes(p config.Prefixes) launcher.Prefixes {
	norm := config.NormalizePrefixes(p)
	return launcher.Prefixes{
		File:    norm.File,
		Folder:  norm.Folder,
		Service: norm.Service,
		Window:  norm.Window,
		Program: norm.Program,
		Help:    norm.Help,
	}
}

// NewApp constructs the launcher application state using cfg (defaults to Chinese).
func NewApp(cfg config.Config) *App {
	hist := folder.NewHistory(config.Path("folder-history.json"))
	if err := hist.Load(); err != nil {
		applog.Warnf("load folder history: %v", err)
	}
	progs := program.NewIndex(fetchInstalledApps)
	if err := progs.LoadMRU(config.Path("program-mru.json")); err != nil {
		applog.Warnf("load program MRU: %v", err)
	}
	return &App{
		lang:        i18n.Normalize(cfg.Language),
		logLevel:    applog.NormalizeLevel(cfg.LogLevel),
		hotkeys:     config.NormalizeHotkeys(cfg.Hotkeys),
		prefixes:    toLauncherPrefixes(cfg.Prefixes),
		keyboard:    config.NormalizeKeyboard(cfg.Keyboard),
		programs:    progs,
		services:    service.NewIndex(),
		folders:     hist,
		folderSlots: make(chan struct{}, 2),
		icons:       newIconCache(maxIconCache),
	}
}

func fetchInstalledApps() ([]program.InstalledApp, error) {
	apps, err := mygo.Shell.InstalledApps()
	if err != nil {
		return nil, err
	}
	out := make([]program.InstalledApp, 0, len(apps))
	for _, app := range apps {
		out = append(out, program.InstalledApp{
			Name: app.Name,
			ID:   app.ID,
			Path: app.Path,
		})
	}
	return out, nil
}

func (a *App) tr() i18n.Strings {
	return i18n.Text(a.lang)
}

// SetLanguage updates the active UI language, persists it to quick.json,
// refreshes the tray menu, and triggers a view redraw.
func (a *App) SetLanguage(lang i18n.Lang) {
	a.lang = i18n.Normalize(string(lang))
	a.saveConfig()
	a.updateTrayMenu()
	if a.panel != nil {
		a.panel.Update(func() {})
	}
}

// SaveState persists in-memory folder history and program MRU weights on graceful exit.
func (a *App) SaveState() {
	a.cancelSearch()
	if !a.quitShutdownDone {
		a.stopLocalKeymapEngine()
		a.quitShutdownDone = true
	}
	if a.folders != nil {
		if err := a.folders.Save(); err != nil {
			applog.Errorf("save folder history: %v", err)
		}
	}
	if a.programs != nil {
		if err := a.programs.SaveMRU(); err != nil {
			applog.Errorf("save program MRU: %v", err)
		}
	}
}

// Ready initializes the panel window, global hotkey, tray icon, and initial caches.
func (a *App) Ready() {
	a.panel = mygo.NewWindow(mygo.WindowOptions{
		Title:         "Quick",
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		Vibrancy:      mygo.VibrancyGlass,
		CornerRadius:  12,
		Width:         panelWidth,
		Height:        searchBarHeight,
		DisableResize: true,
		Content:       mui.View(a.view),
	})
	a.lastHeight = searchBarHeight
	if err := a.panel.SetIcon(trayIcon()); err != nil {
		applog.Warnf("set window icon: %v", err)
	}

	a.panel.OnClose(func(e *mygo.CloseEvent) {
		if a.quitting {
			return
		}
		e.PreventDefault()
		a.hide()
	})
	a.panel.OnBlur(func() {
		if time.Since(a.shownAt) < 350*time.Millisecond {
			return
		}
		a.hide()
	})

	a.registerHotkeys()
	a.setupTray()
	a.refreshPrograms()
	a.refreshServices(true)
	a.syncKeymapEngine()
	a.startKeymapWatchdog()

	if !mygo.App.WasOpenedAtLogin() {
		a.Show()
	}
	applog.Infof("Quick: Ready completed")
}

func (a *App) registerHotkeys() {
	mygo.GlobalShortcut.UnregisterAll()
	a.shortcut = ""
	for _, s := range a.hotkeys {
		if err := mygo.GlobalShortcut.Register(s, a.toggle); err == nil {
			a.shortcut = s
			applog.Infof("Quick: registered global shortcut %s", s)
			return
		} else {
			applog.Warnf("global shortcut %s unavailable: %v", s, err)
		}
	}
}

// SetQuitting marks whether the application is shutting down.
func (a *App) SetQuitting(v bool) {
	a.quitting = v
	if v {
		a.windows = nil
		a.cancelSearch()
		if !a.quitShutdownDone {
			a.stopLocalKeymapEngine()
			a.quitShutdownDone = true
		}
	} else {
		a.quitShutdownDone = false
		a.syncKeymapEngine()
		a.startKeymapWatchdog()
	}
}

// Show displays the launcher centered horizontally near the upper fourth of the active monitor.
func (a *App) Show() {
	a.windows = nil
	a.shownAt = time.Now()
	a.iconPx = computeDisplayIconPx()
	a.query = ""
	a.prevQuery = ""
	a.pendingCaretEnd = false
	a.statusMsg = ""
	a.cancelSearch()
	a.parsed = launcher.ParseQueryWithPrefixes("", a.prefixes)
	a.results = nil
	a.chosen = 0
	a.syncWindowHeight()

	if a.programs.NeedsRefresh(programRefreshTTL) {
		a.refreshPrograms()
	}

	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	w, h := a.panel.Size()
	if d.WorkArea.Width > 0 && d.WorkArea.Height > 0 {
		a.panel.SetPosition(d.WorkArea.X+(d.WorkArea.Width-w)/2, d.WorkArea.Y+(d.WorkArea.Height-h)/4)
	} else {
		a.panel.Center()
	}
	a.panel.Show()
	a.panel.Focus()
	a.input.Focus()
	applog.Debugf("Quick: panel shown (visible=%v, pos_workarea=%+v)", a.panel.IsVisible(), d.WorkArea)
}

func (a *App) hide() {
	a.windows = nil
	a.cancelSearch()
	if a.panel != nil {
		a.panel.Hide()
	}
}

// handleEscape implements two-stage Escape: clear a non-empty query first
// (resetting to the blank search page without hiding), and hide the panel
// only when the input is already empty.
func (a *App) handleEscape() {
	if strings.TrimSpace(a.query) != "" {
		a.query = ""
		a.prevQuery = ""
		a.filter()
		return
	}
	a.hide()
}

func (a *App) toggle() {
	if a.panel.IsVisible() {
		a.hide()
	} else {
		a.Show()
	}
}

func (a *App) refreshPrograms() {
	a.programs.RefreshAsync(func() {
		if a.panel == nil {
			return
		}
		a.panel.Update(func() {
			if a.parsed.Mode == launcher.ModeProgram {
				a.refilterPreserveSelection()
			}
		})
	})
}

func (a *App) refreshServices(force bool) {
	if !force && !a.services.NeedsRefresh(serviceRefreshTTL) {
		return
	}
	if force && a.services.Loading() {
		a.serviceRefreshPending = true
		return
	}
	a.services.RefreshAsync(func(err error) {
		if a.panel == nil {
			return
		}
		a.panel.Update(func() {
			if a.parsed.Mode == launcher.ModeService {
				a.refilterPreserveSelection()
				if err != nil {
					a.statusMsg = fmt.Sprintf(a.tr().ServiceQueryErrorFmt, err.Error())
				}
			}
			if a.serviceRefreshPending {
				a.serviceRefreshPending = false
				a.refreshServices(true)
			}
		})
	})
}

func (a *App) cancelSearch() {
	if a.icons != nil {
		a.icons.discardPending()
	}
	if a.searchTimer != nil {
		a.searchTimer.Stop()
		a.searchTimer = nil
	}
	if a.searchCancel != nil {
		a.searchCancel()
		a.searchCancel = nil
	}
	a.searchLoading = false
}

func (a *App) filter() {
	prevMode := a.parsed.Mode
	a.parsed = launcher.ParseQueryWithPrefixes(a.query, a.prefixes)
	a.statusMsg = ""

	a.cancelSearch()
	if a.parsed.Mode != launcher.ModeWindow {
		a.windows = nil
	}

	switch a.parsed.Mode {
	case launcher.ModeWindow:
		a.searchWindows()
	case launcher.ModeBlank:
		a.results = nil
	case launcher.ModeCommand:
		a.results = a.commandSuggestions(a.parsed.Term)
	case launcher.ModeProgram:
		a.results = a.programs.Search(a.parsed.Term, maxResults)
	case launcher.ModeService:
		if prevMode != launcher.ModeService {
			a.refreshServices(false)
		}
		a.results = a.services.SearchRemembering(a.parsed.Term, maxResults, a.lastServiceName)
	case launcher.ModeFolder:
		a.searchFolders(a.parsed.Term)
	case launcher.ModeFile:
		a.searchEverything(a.parsed.Term)
	case launcher.ModeHelp:
		a.results = a.helpResults(a.parsed.Term)
	}

	if !(a.parsed.Mode == launcher.ModeService && a.parsed.Term == "" && a.selectRememberedService()) {
		a.choose(0)
	}
	a.syncWindowHeight()
}

func (a *App) selectRememberedService() bool {
	if a.lastServiceName == "" {
		return false
	}
	for i, r := range a.results {
		if r.Kind == launcher.KindService && strings.EqualFold(r.ServiceName, a.lastServiceName) {
			a.choose(i)
			return true
		}
	}
	return false
}

func (a *App) refilterPreserveSelection() {
	prevID := ""
	prevMode := a.parsed.Mode
	if a.chosen >= 0 && a.chosen < len(a.results) {
		prevID = a.results[a.chosen].ID
	}
	a.filter()
	if prevID == "" || a.parsed.Mode != prevMode {
		return
	}
	for i := range a.results {
		if a.results[i].ID == prevID {
			a.choose(i)
			return
		}
	}
}

func (a *App) searchFolders(term string) {
	history, slots := a.folders, a.folderSlots
	if a.panel == nil {
		a.results = history.Search(term, nil, maxResults)
		return
	}
	a.startSearch(0, a.panel.Update, func(ctx context.Context) ([]launcher.Result, error) {
		// Filesystem calls cannot be interrupted. Limit outstanding reads on slow drives.
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return history.Search(term, nil, maxResults), nil
	})
}

func (a *App) searchEverything(term string) {
	if !everything.IsRunning() {
		a.results = []launcher.Result{a.everythingNotRunningNotice()}
		return
	}
	if term == "" || a.panel == nil {
		a.results = nil
		return
	}
	a.startSearch(everythingDebounce, a.panel.Update, func(context.Context) ([]launcher.Result, error) {
		items, err := everything.Search(term, maxResults)
		return everything.ToResults(items), err
	})
}

// filter cancels the preceding search before dispatching the new query.
func (a *App) startSearch(delay time.Duration, post func(func()), search func(context.Context) ([]launcher.Result, error)) {
	a.results = nil
	a.searchLoading = true
	ctx, cancel := context.WithCancel(context.Background())
	a.searchCancel = cancel
	a.searchTimer = time.AfterFunc(delay, func() {
		if ctx.Err() != nil {
			return
		}
		results, err := search(ctx)
		if ctx.Err() != nil {
			return
		}
		post(func() {
			// A new query may have arrived while this update waited on the UI thread.
			if ctx.Err() != nil {
				return
			}
			cancel()
			a.searchCancel, a.searchTimer = nil, nil
			a.searchLoading = false
			if errors.Is(err, everything.ErrNotRunning) {
				a.results = []launcher.Result{a.everythingNotRunningNotice()}
			} else if err != nil {
				a.statusMsg = fmt.Sprintf(a.tr().FileQueryErrorFmt, err.Error())
			} else {
				a.results = results
			}
			a.choose(0)
			a.syncWindowHeight()
		})
	})
}

func (a *App) everythingNotRunningNotice() launcher.Result {
	tr := a.tr()
	if !a.everythingExeChecked {
		a.everythingExe = everything.FindExecutable()
		a.everythingExeChecked = true
	}
	exe := a.everythingExe
	sub := fmt.Sprintf(tr.EverythingMissingSubNoneFmt, a.prefixes.File)
	var actions []launcher.ActionButton
	if exe != "" {
		sub = fmt.Sprintf(tr.EverythingMissingSubFoundFmt, a.prefixes.File)
		actions = []launcher.ActionButton{
			{
				ID:       launcher.ActionLaunchEverything,
				Label:    tr.ActLaunchEverythingLabel,
				Shortcut: "Enter",
				Tooltip:  tr.ActLaunchEverythingTip,
			},
		}
	}
	return launcher.Result{
		ID:       "notice:everything-not-running",
		Kind:     launcher.KindNotice,
		Title:    tr.EverythingMissingTitle,
		Subtitle: sub,
		Badge:    tr.EverythingMissingBadge,
		Path:     exe,
		Actions:  actions,
	}
}

func (a *App) syncWindowHeight() {
	if a.panel == nil {
		return
	}
	target := searchBarHeight
	if a.parsed.Mode == launcher.ModeBlank {
		if a.statusMsg != "" {
			target = searchBarHeight + footerHeight + 1
		}
	} else {
		if len(a.results) == 0 {
			target = searchBarHeight + emptyBodyHeight + footerHeight + 2
		} else {
			body := min(len(a.results)*rowHeight+12, maxPanelHeight-searchBarHeight-footerHeight-2)
			target = searchBarHeight + body + footerHeight + 2
		}
	}
	if a.searchLoading && target < a.lastHeight {
		return
	}
	if target != a.lastHeight {
		a.lastHeight = target
		a.panel.SetSize(panelWidth, target)
	}
}

func (a *App) choose(i int) {
	if len(a.results) == 0 {
		a.chosen = 0
		return
	}
	a.chosen = max(0, min(i, len(a.results)-1))
	a.list.ScrollIntoView(a.chosen)
}

func (a *App) view(c *mui.Context) {
	t := c.Theme()
	root := c.Root()
	if c.Vibrancy() {
		root.Background(mui.Transparent)
	} else {
		root.Background(t.Background)
	}

	a.handleWindowShortcuts(c)

	mui.Column(c).Fill().Children(func() {
		a.buildSearchBar(c)
		if a.parsed.Mode == launcher.ModeBlank {
			if a.statusMsg != "" {
				mui.Divider(c)
				a.buildFooter(c)
			}
			return
		}
		mui.Divider(c)
		a.buildResultsList(c)
		mui.Divider(c)
		a.buildFooter(c)
	})
}

func (a *App) handleWindowShortcuts(c *mui.Context) {
	if c.Shortcut(0, mui.KeyEscape) {
		a.handleEscape()
		return
	}
	if c.Shortcut(0, mui.KeyDown) {
		a.choose(a.chosen + 1)
		return
	}
	if c.Shortcut(0, mui.KeyUp) {
		a.choose(a.chosen - 1)
		return
	}
	if a.parsed.Mode == launcher.ModeWindow && c.Shortcut(mui.Ctrl, mui.KeyW) {
		a.runSelectedAction(launcher.ActionCloseWindow)
		return
	}
	if c.Shortcut(mui.Ctrl|mui.Shift, mui.KeyEnter) {
		a.runModifiedEnter()
		return
	}
	if c.Shortcut(mui.Ctrl|mui.Shift, mui.KeyE) {
		a.runSelectedAction(launcher.ActionOpenFolder)
		return
	}
	if a.parsed.Mode == launcher.ModeService && c.Shortcut(mui.Ctrl, mui.KeyR) {
		a.runSelectedAction(launcher.ActionRestart)
		return
	}
	if a.parsed.Mode == launcher.ModeService && c.Shortcut(mui.Ctrl|mui.Shift, mui.KeyS) {
		a.runSelectedAction(launcher.ActionOpenServices)
		return
	}
	if c.Shortcut(mui.Ctrl, mui.KeyC) && (!c.FocusTakesText() || !a.hasTextSel) {
		a.runSelectedAction(launcher.ActionCopyPath)
	}
}

func (a *App) buildSearchBar(c *mui.Context) {
	t := c.Theme()
	tr := a.tr()

	mui.Row(c).Height(searchBarHeight).Padding(0, 18).Gap(12).AlignItems(mui.Center).Children(func() {
		switch a.parsed.Mode {
		case launcher.ModeWindow:
			mui.Icon(c, windowSVG).FontSize(20).TextColor(t.Accent)
		case launcher.ModeService:
			mui.Icon(c, serviceSVG).FontSize(20).TextColor(t.Accent)
		case launcher.ModeFile:
			mui.Icon(c, fileSVG).FontSize(20).TextColor(t.Accent)
		case launcher.ModeFolder:
			mui.Icon(c, folderSVG).FontSize(20).TextColor(t.Accent)
		case launcher.ModeHelp, launcher.ModeCommand:
			mui.Icon(c, helpSVG).FontSize(20).TextColor(t.Accent)
		default:
			mui.Icon(c, searchSVG).FontSize(20).TextColor(t.TextMuted)
		}

		input := mui.TextInputBase(c, &a.query).
			Bind(&a.input).
			Grow(1).
			FontSize(20).
			Label(tr.SearchLabel)

		selStart, selEnd := input.TextSelection()
		a.hasTextSel = selStart != selEnd
		if a.pendingCaretEnd {
			n := utf8.RuneCountInString(a.query)
			input.SetTextSelection(n, n)
			a.pendingCaretEnd = false
		}

		input.OnTextKey(func(k mui.TextKey) bool {
			switch {
			case k.Key == mui.KeyEscape && k.Mods == 0:
				a.handleEscape()
				return true
			case k.Key == mui.KeyDown && k.Mods == 0:
				a.choose(a.chosen + 1)
				return true
			case k.Key == mui.KeyUp && k.Mods == 0:
				a.choose(a.chosen - 1)
				return true
			case k.Key == mui.KeyTab && k.Mods == 0 && a.parsed.Mode == launcher.ModeCommand && len(a.results) > 0:
				a.runSelectedAction(launcher.ActionPrimary)
				return true
			case k.Key == mui.KeyW && k.Mods == mui.Ctrl && a.parsed.Mode == launcher.ModeWindow:
				a.runSelectedAction(launcher.ActionCloseWindow)
				return true
			case k.Key == mui.KeyEnter && k.Mods == (mui.Ctrl|mui.Shift):
				a.runModifiedEnter()
				return true
			case k.Key == mui.KeyE && k.Mods == (mui.Ctrl|mui.Shift):
				a.runSelectedAction(launcher.ActionOpenFolder)
				return true
			case k.Key == mui.KeyR && k.Mods == mui.Ctrl && a.parsed.Mode == launcher.ModeService:
				a.runSelectedAction(launcher.ActionRestart)
				return true
			case k.Key == mui.KeyS && k.Mods == (mui.Ctrl|mui.Shift) && a.parsed.Mode == launcher.ModeService:
				a.runSelectedAction(launcher.ActionOpenServices)
				return true
			case k.Key == mui.KeyC && k.Mods == mui.Ctrl && !a.hasTextSel:
				a.runSelectedAction(launcher.ActionCopyPath)
				return true
			default:
				return false
			}
		})

		if input.Changed() {
			a.handleQueryChanged()
		}
		if input.Submitted() {
			a.runSelectedAction(launcher.ActionPrimary)
		}

		if badge := a.modeBadgeText(); badge != "" {
			mui.Text(c, badge).
				FontSize(11).
				TextColor(t.TextMuted).
				Padding(4, 8).
				Radius(6).
				Background(t.Surface)
		}
	})
}

func (a *App) handleQueryChanged() {
	prev := a.prevQuery
	if a.parsed.Mode == launcher.ModeFolder && a.parsed.Term != "" && a.query == prev+"/" {
		if a.chosen >= 0 && a.chosen < len(a.results) {
			sel := a.results[a.chosen]
			if sel.Kind == launcher.KindFolder && sel.Badge != "missing" {
				if completed := folder.FormatSlashQuery(prev, a.prefixes.Folder, sel.Path); completed != "" && completed != a.query {
					a.query = completed
					a.pendingCaretEnd = true
				}
			}
		}
	}
	a.prevQuery = a.query
	a.filter()
}

func (a *App) modeBadgeText() string {
	tr := a.tr()
	switch a.parsed.Mode {
	case launcher.ModeWindow:
		return fmt.Sprintf(tr.BadgeWindowFmt, a.prefixes.Window)
	case launcher.ModeService:
		if a.services.Loading() {
			return tr.BadgeServicesLoading
		}
		return fmt.Sprintf(tr.BadgeServicesFmt, a.prefixes.Service)
	case launcher.ModeProgram:
		if a.programs.Loading() {
			return tr.BadgeProgramScanning
		}
		if a.prefixes.Program != "" && strings.HasPrefix(strings.TrimLeft(a.query, " \t"), a.prefixes.Program) {
			return fmt.Sprintf(tr.BadgeProgramDotFmt, a.prefixes.Program)
		}
		return tr.BadgeProgram
	case launcher.ModeFile:
		if a.searchLoading {
			return tr.BadgeFileLoading
		}
		return fmt.Sprintf(tr.BadgeFileFmt, a.prefixes.File)
	case launcher.ModeFolder:
		return fmt.Sprintf(tr.BadgeFolderFmt, a.prefixes.Folder)
	case launcher.ModeHelp:
		return fmt.Sprintf(tr.BadgeHelpFmt, a.prefixes.Help)
	case launcher.ModeCommand:
		return tr.BadgeCmdSuggest
	default:
		return ""
	}
}

func (a *App) buildResultsList(c *mui.Context) {
	t := c.Theme()
	tr := a.tr()
	a.list.Selected = &a.chosen
	a.list.KeepAccent = true
	a.list.Label = func(i int) string { return a.results[i].Title }

	list := mui.List(c, &a.list, len(a.results), func(i int) {
		a.buildRow(c, i)
	}).Grow(1).Padding(6).Children(func() {
		if len(a.results) == 0 {
			msg := tr.EmptyResults
			switch a.parsed.Mode {
			case launcher.ModeWindow:
				msg = tr.EmptyWindows
				if a.windows != nil && a.windows.loading {
					msg = tr.LoadingWindows
				}
			case launcher.ModeService:
				if a.services.Loading() {
					msg = tr.LoadingServices
				} else {
					msg = tr.EmptyServices
				}
			case launcher.ModeProgram:
				if a.programs.Loading() {
					msg = tr.ScanningPrograms
				} else {
					msg = tr.EmptyPrograms
				}
			case launcher.ModeFile:
				if a.searchLoading {
					msg = tr.LoadingFiles
				} else if a.parsed.Term == "" {
					msg = tr.HintFiles
				} else {
					msg = tr.EmptyFiles
				}
			case launcher.ModeFolder:
				msg = tr.EmptyFolders
				if a.searchLoading {
					msg = tr.LoadingFolders
				}
			case launcher.ModeHelp:
				msg = tr.EmptyHelp
			case launcher.ModeCommand:
				msg = tr.EmptyCmdSuggest
			}
			mui.Text(c, msg).TextColor(t.TextMuted).Padding(16)
		}
	})
	if list.Submitted() {
		a.runSelectedAction(launcher.ActionPrimary)
	}
	if a.chosen < 0 && len(a.results) > 0 {
		a.chosen = 0
	}
}

func (a *App) buildRow(c *mui.Context, i int) {
	res := a.results[i]
	t := c.Theme()
	tr := a.tr()
	selected := i == a.chosen

	bg := mui.Transparent
	text, muted := t.Text, t.TextMuted
	if selected {
		bg = t.Accent.Alpha(0.88)
		text, muted = t.AccentText, t.AccentText.Alpha(0.82)
	}

	badgeText := a.localizedBadge(tr, res)
	subtitle := res.Subtitle
	switch res.Kind {
	case launcher.KindService:
		subtitle = tr.ServiceSubtitle(res.ServiceName, res.StartType)
	case launcher.KindProgram:
		if res.IsUWP {
			subtitle = tr.UWPSubtitle
		}
	}

	row := mui.Row(c).
		Height(rowHeight).
		Padding(6, 10).
		Gap(12).
		AlignItems(mui.Center).
		Radius(8).
		Background(bg)

	hovered := row.Hovered()
	row.Children(func() {
		a.buildRowIcon(c, res, selected)

		mui.Column(c).Grow(1).Gap(1).Children(func() {
			mui.Row(c).Gap(8).AlignItems(mui.Center).Children(func() {
				mui.Text(c, res.Title).TextColor(text).SingleLine()
				if badgeText != "" {
					mui.Text(c, badgeText).
						FontSize(10).
						TextColor(a.badgeColor(c, res, selected)).
						Padding(1, 6).
						Radius(4).
						Background(a.badgeBackground(c, res, selected))
				}
			})
			mui.Text(c, subtitle).FontSize(11).TextColor(muted).SingleLine()
		})

		if (selected || hovered) && len(res.Actions) > 0 {
			a.buildRowActions(c, res, selected)
		}
	})

	if row.RowClicked() {
		a.choose(i)
		a.runSelectedAction(launcher.ActionPrimary)
	}
}

func (a *App) localizedBadge(tr i18n.Strings, res launcher.Result) string {
	switch res.Kind {
	case launcher.KindWindow:
		if res.Badge == "minimized" {
			return tr.BadgeMinimized
		}
		return ""
	case launcher.KindService:
		return tr.ServiceState(res.ServiceState)
	case launcher.KindProgram:
		if res.IsUWP {
			return tr.BadgeUWP
		}
		if res.Badge == "App" {
			return tr.BadgeApp
		}
		return res.Badge
	case launcher.KindFolder:
		switch res.Badge {
		case "history":
			return tr.BadgeFolderHist
		case "missing":
			return tr.BadgeFolderMiss
		default:
			return tr.BadgeFolderItem
		}
	case launcher.KindFile:
		if res.IsDir {
			return tr.BadgeFolderItem
		}
		return res.Badge
	case launcher.KindHelp:
		if res.Badge == "config" {
			return tr.HelpBadgeCfg
		}
		return tr.HelpBadgeCmd
	case launcher.KindCommand:
		return res.Badge
	default:
		return res.Badge
	}
}

func (a *App) buildRowIcon(c *mui.Context, res launcher.Result, selected bool) {
	t := c.Theme()
	switch res.Kind {
	case launcher.KindService:
		col := t.TextMuted
		switch res.ServiceState {
		case "running":
			col = mui.Hex("#22C55E")
		case "paused":
			col = mui.Hex("#F59E0B")
		}
		if selected {
			col = t.AccentText
		}
		mui.Icon(c, serviceSVG).FontSize(22).TextColor(col)
		return
	case launcher.KindNotice:
		col := mui.Hex("#F59E0B")
		if selected {
			col = t.AccentText
		}
		mui.Icon(c, alertSVG).FontSize(22).TextColor(col)
		return
	case launcher.KindFolder:
		col := t.Accent
		if selected {
			col = t.AccentText
		}
		mui.Icon(c, folderSVG).FontSize(22).TextColor(col)
		return
	case launcher.KindHelp, launcher.KindCommand:
		col := t.Accent
		if selected {
			col = t.AccentText
		}
		mui.Icon(c, helpSVG).FontSize(22).TextColor(col)
		return
	case launcher.KindFile:
		if bmp := a.fileResultIcon(res); bmp != nil {
			mui.Image(c, bmp).Size(iconSize, iconSize)
			return
		}
		col := t.TextMuted
		if selected {
			col = t.AccentText
		}
		if res.IsDir {
			mui.Icon(c, folderSVG).FontSize(22).TextColor(col)
		} else {
			mui.Icon(c, fileSVG).FontSize(22).TextColor(col)
		}
		return
	}

	if bmp := a.programIcon(res.Path); bmp != nil {
		mui.Image(c, bmp).Size(iconSize, iconSize)
		return
	}
	mui.Avatar(c, res.Title, nil).Size(iconSize, iconSize)
}

func (a *App) buildRowActions(c *mui.Context, res launcher.Result, selected bool) {
	t := c.Theme()
	tr := a.tr()
	mui.Row(c).Gap(6).AlignItems(mui.Center).Children(func() {
		for _, act := range res.Actions {
			label, tip := localizedAction(tr, res, act)

			btn := mui.ButtonBase(c).
				Padding(4, 9).
				Radius(6).
				Label(label).
				Tooltip(tip)
			if !selected {
				btn.TabStop(false)
			}

			isHovered := btn.Hovered()
			isFocused := btn.Focused()

			var btnBg, borderCol, fgCol mui.Color
			var borderWidth float32 = 1
			if selected {
				// High-contrast translucent chip over the highlighted accent row.
				fgCol = t.AccentText
				btnBg = t.AccentText.Alpha(0.20)
				borderCol = t.AccentText.Alpha(0.48)
				if isHovered || isFocused {
					btnBg = t.AccentText.Alpha(0.34)
					borderCol = t.AccentText
				}
				if isFocused {
					borderWidth = 1.5
				}
			} else {
				fgCol = t.Text
				btnBg = t.Surface
				borderCol = t.Border
				if isHovered || isFocused {
					btnBg = t.SurfaceHover
					borderCol = t.Accent
				}
			}

			btn.Background(btnBg).Border(borderWidth, borderCol).Children(func() {
				mui.Text(c, label).FontSize(11).TextColor(fgCol).SingleLine()
			})

			if btn.Clicked() {
				a.executeAction(res, act.ID)
			}
		}
	})
}

func (a *App) badgeColor(c *mui.Context, res launcher.Result, selected bool) mui.Color {
	t := c.Theme()
	if selected {
		return t.AccentText
	}
	if res.Kind == launcher.KindService {
		switch res.ServiceState {
		case "running":
			return mui.Hex("#16A34A")
		case "paused":
			return mui.Hex("#D97706")
		}
	}
	if res.Kind == launcher.KindNotice || (res.Kind == launcher.KindFolder && res.Badge == "missing") {
		return mui.Hex("#D97706")
	}
	return t.TextMuted
}

func (a *App) badgeBackground(c *mui.Context, res launcher.Result, selected bool) mui.Color {
	t := c.Theme()
	if selected {
		return t.AccentText.Alpha(0.20)
	}
	if res.Kind == launcher.KindService {
		switch res.ServiceState {
		case "running":
			return mui.Hex("#22C55E").Alpha(0.15)
		case "paused":
			return mui.Hex("#F59E0B").Alpha(0.15)
		}
	}
	if res.Kind == launcher.KindNotice || (res.Kind == launcher.KindFolder && res.Badge == "missing") {
		return mui.Hex("#F59E0B").Alpha(0.15)
	}
	return t.Surface
}

func (a *App) buildFooter(c *mui.Context) {
	t := c.Theme()
	tr := a.tr()
	left := tr.FooterTrayMenu
	if a.shortcut != "" {
		left = fmt.Sprintf(tr.FooterToggleFmt, a.shortcut)
	}
	if a.statusMsg != "" {
		left = a.statusMsg
	}

	right := tr.FooterHintProgram
	switch a.parsed.Mode {
	case launcher.ModeWindow:
		right = tr.FooterHintWindow
	case launcher.ModeService:
		right = tr.FooterHintService
	case launcher.ModeFile:
		right = tr.FooterHintFile
	case launcher.ModeFolder:
		right = tr.FooterHintFolder
	case launcher.ModeHelp:
		right = tr.FooterHintHelp
	case launcher.ModeCommand:
		right = tr.FooterHintCmd
	}

	mui.Row(c).Height(footerHeight).Padding(0, 16).Gap(12).AlignItems(mui.Center).Children(func() {
		mui.Text(c, left).FontSize(11).TextColor(t.TextMuted).Grow(1).SingleLine()
		mui.Text(c, right).FontSize(11).TextColor(t.TextMuted).SingleLine()
	})
}
