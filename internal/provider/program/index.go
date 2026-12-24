package program

import (
	"cmp"
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"quick/internal/launcher"
	"quick/internal/search"
)

// Source identifies where a program entry was discovered.
type Source string

const (
	SourceShortcut Source = "app"
	SourceAppPath  Source = "apppath"
	SourceUWP      Source = "uwp"
	SourcePATH     Source = "path"
)

// Entry represents a searchable installed application, shortcut, or PATH executable.
type Entry struct {
	Name   string
	Path   string
	Ext    string
	Source Source
	IsUWP  bool
	Order  int
}

// InstalledAppProvider abstracts mygo.Shell.InstalledApps for testability and decoupling.
type InstalledAppProvider func() ([]InstalledApp, error)

// InstalledApp mirrors mygo.InstalledApp fields needed by the index.
type InstalledApp struct {
	Name string
	ID   string
	Path string
}

// mruSnapshot is an immutable launch-count view published for concurrent reads.
type mruSnapshot struct {
	counts map[string]int
}

type indexedEntry struct {
	entry     Entry
	lowerPath string
	lowerName string
	baseName  string
	fileBase  string
	srcBonus  int
	extBonus  int
	badge     string
	resultID  string
}

func buildIndexedEntries(items []Entry) []indexedEntry {
	out := make([]indexedEntry, len(items))
	for i, e := range items {
		lowerPath := strings.ToLower(e.Path)
		lowerName := strings.ToLower(e.Name)
		baseName := strings.TrimSuffix(e.Name, e.Ext)
		fileBase := ""
		if !e.IsUWP {
			fb := baseNameWithoutExt(e.Path)
			if fb != "" && !strings.EqualFold(fb, baseName) {
				fileBase = fb
			}
		}
		out[i] = indexedEntry{
			entry:     e,
			lowerPath: lowerPath,
			lowerName: lowerName,
			baseName:  baseName,
			fileBase:  fileBase,
			srcBonus:  sourceBonus(e.Source),
			extBonus:  extBonus(e.Ext),
			badge:     sourceBadge(e),
			resultID:  "prog:" + lowerPath + "|" + lowerName,
		}
	}
	return out
}

// Index caches discovered programs and serves concurrent searches.
type Index struct {
	mu            sync.RWMutex
	entries       []indexedEntry
	loading       bool
	lastRefreshed time.Time
	fetchUWP      InstalledAppProvider
	mru           map[string]int
	mruSnap       atomic.Pointer[mruSnapshot]
	mruDirty      bool
	mruPath       string
}

// NewIndex creates a program index. fetchUWP may be nil in non-GUI unit tests.
func NewIndex(fetchUWP InstalledAppProvider) *Index {
	idx := &Index{
		fetchUWP: fetchUWP,
		mru:      make(map[string]int),
	}
	idx.publishMRU()
	return idx
}

// publishMRU publishes a read-only copy of idx.mru; callers must hold idx.mu.
func (idx *Index) publishMRU() {
	idx.mruSnap.Store(&mruSnapshot{counts: maps.Clone(idx.mru)})
}

// LoadMRU loads launch frequency weights from path (missing files are ignored).
func (idx *Index) LoadMRU(path string) error {
	idx.mu.Lock()
	idx.mruPath = path
	idx.mu.Unlock()

	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var m map[string]int
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	idx.mu.Lock()
	idx.mru = make(map[string]int, len(m))
	for k, v := range m {
		if v > 0 {
			idx.mru[strings.ToLower(k)] = v
		}
	}
	idx.mruDirty = false
	idx.publishMRU()
	idx.mu.Unlock()
	return nil
}

// RecordLaunch increments launch count for path in memory to boost future ranking.
func (idx *Index) RecordLaunch(path string) {
	key := strings.ToLower(strings.TrimSpace(path))
	if key == "" {
		return
	}
	idx.mu.Lock()
	if idx.mru == nil {
		idx.mru = make(map[string]int)
	}
	idx.mru[key]++
	idx.mruDirty = true
	idx.publishMRU()
	idx.mu.Unlock()
}

// SaveMRU persists launch counts on graceful shutdown if modified.
func (idx *Index) SaveMRU() error {
	idx.mu.Lock()
	if !idx.mruDirty || idx.mruPath == "" {
		idx.mu.Unlock()
		return nil
	}
	snapshot := make(map[string]int, len(idx.mru))
	for k, v := range idx.mru {
		snapshot[k] = v
	}
	path := idx.mruPath
	idx.mu.Unlock()

	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := writeFileAtomic(path, data); err != nil {
		return err
	}
	idx.mu.Lock()
	idx.mruDirty = false
	idx.mu.Unlock()
	return nil
}

func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// NeedsRefresh reports whether the index has never been refreshed or exceeded ttl.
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

// Refresh scans all configured program sources synchronously and updates the cache.
func (idx *Index) Refresh() int {
	items := collectAllPrograms(idx.fetchUWP)
	indexed := buildIndexedEntries(items)
	idx.mu.Lock()
	idx.entries = indexed
	idx.loading = false
	idx.lastRefreshed = time.Now()
	idx.mu.Unlock()
	return len(items)
}

// RefreshAsync scans program sources in the background and calls onDone when finished.
func (idx *Index) RefreshAsync(onDone func()) {
	idx.mu.Lock()
	if idx.loading {
		idx.mu.Unlock()
		return
	}
	idx.loading = true
	idx.mu.Unlock()

	go func() {
		idx.Refresh()
		if onDone != nil {
			onDone()
		}
	}()
}

// Loading reports whether an asynchronous scan is currently running.
func (idx *Index) Loading() bool {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	return idx.loading
}

// SetEntries replaces the cached entries (primarily for testing).
func (idx *Index) SetEntries(items []Entry) {
	indexed := buildIndexedEntries(items)
	idx.mu.Lock()
	idx.entries = indexed
	idx.loading = false
	idx.mu.Unlock()
}

// Search matches query against installed programs, shortcuts, App Paths, and PATH executables.
func (idx *Index) Search(query string, limit int) []launcher.Result {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil
	}
	prepared := search.Prepare(q)

	var mru map[string]int
	if snap := idx.mruSnap.Load(); snap != nil {
		mru = snap.counts
	}
	idx.mu.RLock()
	items := idx.entries
	idx.mu.RUnlock()

	type scored struct {
		item  *indexedEntry
		score int
	}

	matches := make([]scored, 0, min(len(items), 64))
	for i := range items {
		ie := &items[i]
		s, ok := scoreIndexedEntry(ie, prepared)
		if !ok {
			continue
		}
		if cnt := mru[ie.lowerPath]; cnt > 0 {
			s += min(cnt*25, 125)
		}
		matches = append(matches, scored{item: ie, score: s})
	}

	slices.SortStableFunc(matches, func(a, b scored) int {
		if c := cmp.Compare(b.score, a.score); c != 0 {
			return c
		}
		if c := cmp.Compare(a.item.entry.Order, b.item.entry.Order); c != 0 {
			return c
		}
		return cmp.Compare(a.item.lowerName, b.item.lowerName)
	})

	if limit > 0 && len(matches) > limit {
		matches = matches[:limit]
	}

	results := make([]launcher.Result, 0, len(matches))
	for _, m := range matches {
		e := m.item.entry
		subtitle := e.Path
		if e.IsUWP {
			subtitle = "Microsoft Store / Windows App"
		}
		results = append(results, launcher.Result{
			ID:       m.item.resultID,
			Kind:     launcher.KindProgram,
			Title:    e.Name,
			Subtitle: subtitle,
			Badge:    m.item.badge,
			Path:     e.Path,
			IsUWP:    e.IsUWP,
			Score:    m.score,
			Actions:  programActions(e),
		})
	}
	return results
}

func scoreIndexedEntry(ie *indexedEntry, query search.PreparedQuery) (int, bool) {
	if s, ok := query.ScorePinyin(ie.baseName); ok {
		return s + ie.srcBonus + ie.extBonus, true
	}
	if s, ok := query.ScorePinyin(ie.entry.Name); ok {
		return s - 10 + ie.srcBonus + ie.extBonus, true
	}
	// Allow matching executable filename in full path for Start Menu shortcuts or App Paths.
	if ie.fileBase != "" {
		if s, ok := query.ScorePinyin(ie.fileBase); ok {
			return s - 30 + ie.srcBonus, true
		}
	}
	return 0, false
}

func baseNameWithoutExt(p string) string {
	idx := strings.LastIndexAny(p, `/\`)
	name := p
	if idx >= 0 {
		name = p[idx+1:]
	}
	return strings.TrimSuffix(name, filepath.Ext(name))
}

func sourceBonus(src Source) int {
	switch src {
	case SourceShortcut:
		return 35
	case SourceUWP:
		return 30
	case SourceAppPath:
		return 25
	case SourcePATH:
		return 0
	default:
		return 0
	}
}

func extBonus(ext string) int {
	switch strings.ToLower(ext) {
	case ".lnk", ".exe":
		return 15
	case ".cmd", ".bat":
		return 8
	default:
		return 0
	}
}

func sourceBadge(e Entry) string {
	switch e.Source {
	case SourceShortcut, SourceUWP, SourceAppPath:
		return "App"
	default:
		return strings.TrimPrefix(strings.ToUpper(e.Ext), ".")
	}
}

func programActions(e Entry) []launcher.ActionButton {
	openBtn := launcher.ActionButton{
		ID:       launcher.ActionPrimary,
		Label:    "Open",
		Shortcut: "Enter",
		Tooltip:  "Open (Enter)",
	}
	if e.IsUWP {
		return []launcher.ActionButton{
			openBtn,
			{
				ID:       launcher.ActionCopyPath,
				Label:    "Copy",
				Shortcut: "Ctrl+C",
				Tooltip:  "Copy path (Ctrl+C)",
			},
		}
	}
	return []launcher.ActionButton{
		openBtn,
		{
			ID:       launcher.ActionRunAsAdmin,
			Label:    "Admin",
			Shortcut: "Ctrl+Shift+Enter",
			Tooltip:  "Run as administrator (Ctrl+Shift+Enter)",
		},
		{
			ID:       launcher.ActionOpenFolder,
			Label:    "Folder",
			Shortcut: "Ctrl+Shift+E",
			Tooltip:  "Open containing folder (Ctrl+Shift+E)",
		},
		{
			ID:       launcher.ActionCopyPath,
			Label:    "Copy",
			Shortcut: "Ctrl+C",
			Tooltip:  "Copy path (Ctrl+C)",
		},
	}
}

// ScanShortcutDirs walks Start Menu / Desktop directories collecting .lnk, .url, and .exe items.
func ScanShortcutDirs(dirs []string) []Entry {
	var out []Entry
	seenPath := make(map[string]struct{})
	order := 0

	for _, root := range dirs {
		if strings.TrimSpace(root) == "" {
			continue
		}
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(d.Name()))
			switch ext {
			case ".lnk", ".url", ".exe":
			default:
				return nil
			}
			key := strings.ToLower(p)
			if _, ok := seenPath[key]; ok {
				return nil
			}
			seenPath[key] = struct{}{}

			name := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
			out = append(out, Entry{
				Name:   name,
				Path:   p,
				Ext:    ext,
				Source: SourceShortcut,
				Order:  order,
			})
			order++
			return nil
		})
	}
	return out
}

// MergeEntries deduplicates entries by canonical path and avoids duplicating Start Menu apps with UWP entries.
func MergeEntries(groups ...[]Entry) []Entry {
	var out []Entry
	seenPath := make(map[string]struct{})
	seenAppName := make(map[string]struct{})
	order := 0

	for _, grp := range groups {
		for _, e := range grp {
			if e.Name == "" || e.Path == "" {
				continue
			}
			pathKey := strings.ToLower(e.Path)
			if _, dup := seenPath[pathKey]; dup {
				continue
			}
			if e.Source == SourceUWP {
				nameKey := strings.ToLower(strings.TrimSpace(e.Name))
				if _, dup := seenAppName[nameKey]; dup {
					continue
				}
			}
			seenPath[pathKey] = struct{}{}
			if e.Source == SourceShortcut || e.Source == SourceAppPath || e.Source == SourceUWP {
				seenAppName[strings.ToLower(strings.TrimSpace(e.Name))] = struct{}{}
			}
			e.Order = order
			order++
			out = append(out, e)
		}
	}
	return out
}
