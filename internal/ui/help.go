package ui

import (
	"fmt"
	"strings"

	"win-quick/internal/config"
	"win-quick/internal/launcher"
	"win-quick/internal/search"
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
	if progPrefix == "" {
		progPrefix = "."
	}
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
	cfgPath := config.Path("win-quick.json")
	cfgBtns := []launcher.ActionButton{
		{
			ID:       launcher.ActionPrimary,
			Label:    tr.ActOpenDirLabel,
			Shortcut: "Enter",
			Tooltip:  tr.ActFolderTip,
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

	all := []launcher.Result{
		{
			ID:       "help:program",
			Kind:     launcher.KindHelp,
			Title:    fmt.Sprintf(tr.HelpProgTitle, progPrefix),
			Subtitle: fmt.Sprintf(tr.HelpProgSubFmt, tr.FooterHintProgram),
			Badge:    "cmd",
			Path:     cmdPrefixForInput(progPrefix),
			Actions:  useBtn,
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
			ID:       "help:config",
			Kind:     launcher.KindHelp,
			Title:    tr.HelpConfigTitle,
			Subtitle: tr.HelpConfigSub,
			Badge:    "config",
			Path:     cfgPath,
			Actions:  cfgBtns,
		},
	}

	trimmed := strings.TrimSpace(term)
	if trimmed == "" {
		return all
	}
	var filtered []launcher.Result
	for _, r := range all {
		_, okTitle := search.ScoreText(r.Title, trimmed)
		_, okSub := search.ScoreText(r.Subtitle, trimmed)
		_, okPath := search.ScoreText(r.Path, trimmed)
		if okTitle || okSub || okPath {
			filtered = append(filtered, r)
		}
	}
	return filtered
}
