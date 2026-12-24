// Package window lists desktop windows and filters a snapshot in Z order.
package window

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"quick/internal/launcher"
	"quick/internal/search"
)

type Info struct {
	Handle               uintptr
	PID                  uint32
	Title, Process, Path string
	Minimized            bool
}

func Search(items []Info, term string, limit int) []launcher.Result {
	term = strings.TrimSpace(term)
	q := search.Prepare(term)
	var out []launcher.Result
	for _, w := range items {
		score := 0
		if term != "" {
			title, tok := q.ScorePinyin(w.Title)
			proc, pok := q.Score(w.Process)
			if !tok && !pok {
				continue
			}
			score = max(title, proc)
		}
		subtitle := fmt.Sprintf("PID %d", w.PID)
		if w.Process != "" {
			subtitle = w.Process + "  •  " + subtitle
		}
		r := launcher.Result{
			Kind: launcher.KindWindow, ID: fmt.Sprintf("window:%d:%x", w.PID, w.Handle),
			WindowHandle: w.Handle, ProcessID: w.PID, Title: w.Title, Subtitle: subtitle, Path: w.Path, Score: score,
			Actions: []launcher.ActionButton{{ID: launcher.ActionPrimary, Shortcut: "Enter"}},
		}
		if w.Minimized {
			r.Badge = "minimized"
		}
		if w.Path != "" {
			r.Actions = append(r.Actions, launcher.ActionButton{ID: launcher.ActionNewInstance, Shortcut: "Ctrl+Shift+Enter"})
		}
		r.Actions = append(r.Actions, launcher.ActionButton{ID: launcher.ActionCloseWindow, Shortcut: "Ctrl+W"})
		out = append(out, r)
	}
	if term != "" {
		slices.SortStableFunc(out, func(a, b launcher.Result) int { return cmp.Compare(b.Score, a.Score) })
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}
