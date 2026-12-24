package ui

import (
	"fmt"
	"strings"

	"quick/internal/config"
	"quick/internal/launcher"
	"quick/internal/search"
)

func (a *App) commandSuggestions(term string) []launcher.Result {
	tr := a.tr()
	useBtn := []launcher.ActionButton{
		{
			ID:       launcher.ActionPrimary,
			Label:    tr.ActUseCmdLabel,
			Shortcut: "Enter",
			Tooltip:  tr.ActUseCmdTip,
		},
	}

	candidates := []struct {
		id     string
		prefix string
		title  string
		sub    string
	}{
		{"cmd:file", a.prefixes.File, tr.CmdFileName, tr.CmdFileDesc},
		{"cmd:folder", a.prefixes.Folder, tr.CmdFolderName, tr.CmdFolderDesc},
		{"cmd:service", a.prefixes.Service, tr.CmdServiceName, tr.CmdServiceDesc},
		{"cmd:window", a.prefixes.Window, tr.CmdWindowName, tr.CmdWindowDesc},
		{"cmd:help", a.prefixes.Help, tr.CmdHelpName, tr.CmdHelpDesc},
	}

	var out []launcher.Result
	for _, c := range candidates {
		if !launcher.RequiresSpace(c.prefix) {
			continue
		}
		if term != "" && !strings.HasPrefix(c.prefix, term) {
			continue
		}
		out = append(out, launcher.Result{
			ID:       c.id,
			Kind:     launcher.KindCommand,
			Title:    c.prefix + "  —  " + c.title,
			Subtitle: c.sub,
			Badge:    c.prefix,
			Path:     c.prefix + " ",
			Actions:  useBtn,
		})
	}
	return out
}

func (a *App) helpResults(term string) []launcher.Result {
	tr := a.tr()
	progPrefix := a.prefixes.Program
	cmdPrefixForInput := func(p string) string {
		if launcher.RequiresSpace(p) {
			return p + " "
		}
		return p
	}
	useBtn := []launcher.ActionButton{
		{
			ID:       launcher.ActionPrimary,
			Label:    tr.ActUseCmdLabel,
			Shortcut: "Enter",
			Tooltip:  tr.ActUseCmdTip,
		},
	}
	cfgPath := config.Path("quick.json")
	cfgBtns := []launcher.ActionButton{
		{
			ID:       launcher.ActionPrimary,
			Label:    tr.ActOpenLabel,
			Shortcut: "Enter",
			Tooltip:  tr.ActOpenConfigTip,
		},
		{
			ID:       launcher.ActionOpenFolder,
			Label:    tr.ActFolderLabel,
			Shortcut: "Ctrl+Shift+E",
			Tooltip:  tr.ActFolderTip,
		},
		{
			ID:       launcher.ActionCopyPath,
			Label:    tr.ActCopyLabel,
			Shortcut: "Ctrl+C",
			Tooltip:  tr.ActCopyTip,
		},
	}

	progTitle := tr.HelpProgTitleNoPrefix
	var progPath string
	var progActions []launcher.ActionButton
	if progPrefix != "" {
		progTitle = fmt.Sprintf(tr.HelpProgTitle, progPrefix)
		progPath = cmdPrefixForInput(progPrefix)
		progActions = useBtn
	}
	hotkeyHint := a.shortcut
	if hotkeyHint == "" {
		hotkeyHint = strings.Join(a.hotkeys, " / ")
	}
	if hotkeyHint == "" {
		hotkeyHint = "-"
	}

	all := []launcher.Result{
		{
			ID:       "help:program",
			Kind:     launcher.KindHelp,
			Title:    progTitle,
			Subtitle: tr.HelpProgSub,
			Badge:    "cmd",
			Path:     progPath,
			Actions:  progActions,
		},
		{
			ID:       "help:file",
			Kind:     launcher.KindHelp,
			Title:    fmt.Sprintf(tr.HelpFileTitleFmt, a.prefixes.File),
			Subtitle: tr.HelpFileSub,
			Badge:    "cmd",
			Path:     cmdPrefixForInput(a.prefixes.File),
			Actions:  useBtn,
		},
		{
			ID:       "help:folder",
			Kind:     launcher.KindHelp,
			Title:    fmt.Sprintf(tr.HelpFolderTitleFmt, a.prefixes.Folder),
			Subtitle: tr.HelpFolderSub,
			Badge:    "cmd",
			Path:     cmdPrefixForInput(a.prefixes.Folder),
			Actions:  useBtn,
		},
		{
			ID:       "help:service",
			Kind:     launcher.KindHelp,
			Title:    fmt.Sprintf(tr.HelpServiceTitleFmt, a.prefixes.Service),
			Subtitle: tr.HelpServiceSub,
			Badge:    "cmd",
			Path:     cmdPrefixForInput(a.prefixes.Service),
			Actions:  useBtn,
		},
		{
			ID: "help:window", Kind: launcher.KindHelp, Title: fmt.Sprintf(tr.BadgeWindowFmt, a.prefixes.Window), Subtitle: tr.HelpWindowSub, Badge: "cmd", Path: cmdPrefixForInput(a.prefixes.Window), Actions: useBtn,
		}, {
			ID:       "help:config",
			Kind:     launcher.KindHelp,
			Title:    tr.HelpConfigTitle,
			Subtitle: fmt.Sprintf(tr.HelpConfigSubFmt, hotkeyHint),
			Badge:    "config",
			Path:     cfgPath,
			Actions:  cfgBtns,
		},
	}

	trimmed := strings.TrimSpace(term)
	if trimmed == "" {
		return all
	}
	query := search.Prepare(trimmed)
	var filtered []launcher.Result
	for _, r := range all {
		_, okTitle := query.ScorePinyin(r.Title)
		_, okSub := query.ScorePinyin(r.Subtitle)
		_, okPath := query.ScorePinyin(r.Path)
		if okTitle || okSub || okPath {
			filtered = append(filtered, r)
		}
	}
	return filtered
}
