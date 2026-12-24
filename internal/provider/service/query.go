package service

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"quick/internal/launcher"
	"quick/internal/search"
)

// Operation identifies a Windows service lifecycle command.
type Operation string

const (
	OpToggle  Operation = "toggle"
	OpStart   Operation = "start"
	OpStop    Operation = "stop"
	OpRestart Operation = "restart"
	OpResume  Operation = "resume"
)

// Info describes a Windows service's identity, state, and startup type.
type Info struct {
	Name        string
	DisplayName string
	State       string // running, stopped, paused, pending, unknown
	StartType   string // automatic, manual, disabled, unknown
}

// QueryFilter represents parsed "!" query filters and keyword text.
type QueryFilter struct {
	Status  string
	Startup string
	Keyword string
}

// Index caches Windows services and supports concurrent filtering.
type Index struct {
	mu            sync.RWMutex
	services      []Info
	loading       bool
	lastRefreshed time.Time
}

// NewIndex creates a new service index.
func NewIndex() *Index {
	return &Index{}
}

// NeedsRefresh reports whether the cached services are stale relative to ttl.
func (idx *Index) NeedsRefresh(ttl time.Duration) bool {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	if idx.loading {
		return false
	}
	if idx.lastRefreshed.IsZero() {
		return true
	}
	return time.Since(idx.lastRefreshed) > ttl
}

// Refresh queries Windows SCM synchronously and updates the cache.
func (idx *Index) Refresh() error {
	items, err := ListServices()
	if err != nil {
		idx.mu.Lock()
		idx.loading = false
		idx.mu.Unlock()
		return err
	}
	idx.mu.Lock()
	idx.services = items
	idx.loading = false
	idx.lastRefreshed = time.Now()
	idx.mu.Unlock()
	return nil
}

// RefreshAsync queries Windows SCM in the background and calls onDone on completion.
func (idx *Index) RefreshAsync(onDone func(error)) {
	idx.mu.Lock()
	if idx.loading {
		idx.mu.Unlock()
		return
	}
	idx.loading = true
	idx.mu.Unlock()

	go func() {
		err := idx.Refresh()
		if onDone != nil {
			onDone(err)
		}
	}()
}

// Loading reports whether a service scan is currently in progress.
func (idx *Index) Loading() bool {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	return idx.loading
}

// SetServices replaces the cached service slice (primarily for testing).
func (idx *Index) SetServices(items []Info) {
	idx.mu.Lock()
	idx.services = slices.Clone(items)
	idx.loading = false
	idx.mu.Unlock()
}

// Search filters and ranks cached services.
func (idx *Index) Search(term string, limit int) []launcher.Result {
	return idx.SearchRemembering(term, limit, "")
}

// SearchRemembering keeps the last operated service in an unfiltered list.
func (idx *Index) SearchRemembering(term string, limit int, remembered string) []launcher.Result {
	idx.mu.RLock()
	items := idx.services
	idx.mu.RUnlock()
	return filterServices(items, term, limit, remembered)
}

// ParseFilter parses PowerToys Run service filters such as status:running and startup:auto.
func ParseFilter(term string) QueryFilter {
	var f QueryFilter
	var keywords []string

	for _, tok := range strings.Fields(strings.TrimSpace(term)) {
		lower := strings.ToLower(tok)
		if val, ok := strings.CutPrefix(lower, "status:"); ok {
			f.Status = normalizeStatusFilter(val)
			continue
		}
		if val, ok := strings.CutPrefix(lower, "startup:"); ok {
			f.Startup = normalizeStartupFilter(val)
			continue
		}
		keywords = append(keywords, tok)
	}
	f.Keyword = strings.Join(keywords, " ")
	return f
}

func normalizeStatusFilter(v string) string {
	switch strings.TrimSpace(v) {
	case "running", "run":
		return "running"
	case "stopped", "stop":
		return "stopped"
	case "paused", "pause":
		return "paused"
	default:
		return strings.TrimSpace(v)
	}
}

func normalizeStartupFilter(v string) string {
	switch strings.TrimSpace(v) {
	case "auto", "automatic":
		return "automatic"
	case "manual", "demand":
		return "manual"
	case "disabled", "disable":
		return "disabled"
	default:
		return strings.TrimSpace(v)
	}
}

// FilterServices matches services against PowerToys Run "!" filters and keyword ranking.
func FilterServices(items []Info, term string, limit int) []launcher.Result {
	return filterServices(items, term, limit, "")
}

func filterServices(items []Info, term string, limit int, remembered string) []launcher.Result {
	f := ParseFilter(term)
	keywordQuery := search.Prepare(f.Keyword)

	type scored struct {
		info  Info
		score int
	}

	var matches []scored
	for _, svc := range items {
		if f.Status != "" && !strings.EqualFold(svc.State, f.Status) {
			continue
		}
		if f.Startup != "" && !strings.EqualFold(svc.StartType, f.Startup) {
			continue
		}

		score := 0
		if f.Keyword != "" {
			sName, okName := keywordQuery.Score(svc.Name)
			sDisp, okDisp := keywordQuery.Score(svc.DisplayName)
			if !okName && !okDisp {
				continue
			}
			score = max(sName, sDisp)
		} else {
			score = stateRank(svc.State)
		}
		matches = append(matches, scored{info: svc, score: score})
	}

	slices.SortStableFunc(matches, func(a, b scored) int {
		if c := cmp.Compare(b.score, a.score); c != 0 {
			return c
		}
		return cmp.Compare(strings.ToLower(displayTitle(a.info)), strings.ToLower(displayTitle(b.info)))
	})

	if limit > 0 && len(matches) > limit {
		if term == "" && remembered != "" {
			for _, m := range matches[limit:] {
				if strings.EqualFold(m.info.Name, remembered) {
					copy(matches[1:limit], matches[:limit-1])
					matches[0] = m
					break
				}
			}
		}
		matches = matches[:limit]
	}

	results := make([]launcher.Result, 0, len(matches))
	for _, m := range matches {
		svc := m.info
		title := displayTitle(svc)
		results = append(results, launcher.Result{
			ID:           "svc:" + strings.ToLower(svc.Name),
			Kind:         launcher.KindService,
			Title:        title,
			Subtitle:     fmt.Sprintf("%s  •  Startup: %s", svc.Name, titleCase(svc.StartType)),
			Badge:        titleCase(svc.State),
			Path:         svc.Name,
			ServiceName:  svc.Name,
			ServiceState: svc.State,
			StartType:    svc.StartType,
			Score:        m.score,
			Actions:      serviceActions(svc.State),
		})
	}
	return results
}

func displayTitle(svc Info) string {
	if strings.TrimSpace(svc.DisplayName) != "" {
		return svc.DisplayName
	}
	return svc.Name
}

func stateRank(state string) int {
	switch state {
	case "running":
		return 30
	case "paused":
		return 20
	case "stopped":
		return 10
	default:
		return 0
	}
}

func titleCase(s string) string {
	if s == "" {
		return "Unknown"
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

func serviceActions(state string) []launcher.ActionButton {
	primaryLabel := "Start"
	primaryTip := "Start service (Enter)"
	switch state {
	case "running":
		primaryLabel = "Stop"
		primaryTip = "Stop service (Enter)"
	case "paused":
		primaryLabel = "Resume"
		primaryTip = "Resume service (Enter)"
	}

	actions := []launcher.ActionButton{
		{
			ID:       launcher.ActionPrimary,
			Label:    primaryLabel,
			Shortcut: "Enter",
			Tooltip:  primaryTip,
		},
	}
	if state == "running" || state == "paused" {
		actions = append(actions, launcher.ActionButton{
			ID:       launcher.ActionRestart,
			Label:    "Restart",
			Shortcut: "Ctrl+R",
			Tooltip:  "Restart service (Ctrl+R)",
		})
	}
	actions = append(actions, launcher.ActionButton{
		ID:       launcher.ActionOpenServices,
		Label:    "Services",
		Shortcut: "Ctrl+Shift+S",
		Tooltip:  "Open Windows Services (services.msc) (Ctrl+Shift+S)",
	})
	return actions
}
