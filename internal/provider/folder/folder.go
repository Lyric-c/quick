package folder

import (
	"cmp"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"quick/internal/launcher"
	"quick/internal/search"
)

const (
	MaxHistory  = 100
	dirCacheTTL = 2 * time.Second
)

// Entry represents a recorded directory path and its last-used timestamp.
type Entry struct {
	Path     string `json:"path"`
	LastUsed int64  `json:"last_used"`
}

// DirOps abstracts filesystem directory existence and listing for testability.
type DirOps struct {
	Exists  func(winPath string) bool
	Subdirs func(winPath string) []string
	Drives  func() []string
}

type cachedDirEntry struct {
	exists       bool
	subdirs      []string
	existsUntil  time.Time
	subdirsUntil time.Time
}

// History manages an in-memory LRU list of opened folders backed by a JSON file
// loaded on startup and flushed only on graceful shutdown.
type History struct {
	mu       sync.Mutex
	filePath string
	entries  []Entry
	dirty    bool
	dirCache map[string]cachedDirEntry
}

// NewHistory creates a History manager bound to filePath.
func NewHistory(filePath string) *History {
	return &History{
		filePath: filePath,
		dirCache: make(map[string]cachedDirEntry),
	}
}

// Load reads saved folder history from disk into memory. Missing files are ignored.
func (h *History) Load() error {
	h.mu.Lock()
	defer h.mu.Unlock()

	data, err := os.ReadFile(h.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	var loaded []Entry
	if err := json.Unmarshal(data, &loaded); err != nil {
		return err
	}

	seen := make(map[string]struct{}, len(loaded))
	clean := make([]Entry, 0, min(len(loaded), MaxHistory))
	for _, e := range loaded {
		p, ok := NormalizePath(e.Path)
		if !ok {
			p = strings.TrimSpace(e.Path)
		}
		if p == "" {
			continue
		}
		key := strings.ToLower(p)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		clean = append(clean, Entry{Path: p, LastUsed: e.LastUsed})
	}

	slices.SortStableFunc(clean, func(a, b Entry) int {
		return cmp.Compare(b.LastUsed, a.LastUsed)
	})
	if len(clean) > MaxHistory {
		clean = clean[:MaxHistory]
	}
	h.entries = clean
	h.dirty = false
	return nil
}

// Record promotes or inserts path as most recently used in memory only.
// If the list exceeds MaxHistory (100), the least recently used entry is evicted.
func (h *History) Record(rawPath string) {
	p, ok := NormalizePath(rawPath)
	if !ok {
		p = strings.TrimSpace(rawPath)
	}
	if p == "" {
		return
	}

	now := time.Now().UnixNano()
	key := strings.ToLower(p)

	h.mu.Lock()
	defer h.mu.Unlock()

	filtered := make([]Entry, 0, min(len(h.entries)+1, MaxHistory))
	filtered = append(filtered, Entry{Path: p, LastUsed: now})
	for _, e := range h.entries {
		if strings.ToLower(e.Path) == key {
			continue
		}
		filtered = append(filtered, e)
		if len(filtered) >= MaxHistory {
			break
		}
	}
	h.entries = filtered
	h.dirty = true
}

// Save writes the in-memory history list to disk. Call only during normal shutdown.
func (h *History) Save() error {
	h.mu.Lock()
	snapshot := slices.Clone(h.entries)
	dirty := h.dirty
	path := h.filePath
	h.mu.Unlock()

	if !dirty && len(snapshot) == 0 {
		return nil
	}
	if path == "" {
		return nil
	}

	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := writeFileAtomic(path, data); err != nil {
		return err
	}
	h.mu.Lock()
	h.dirty = false
	h.mu.Unlock()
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

// Entries returns a copy of current in-memory entries (most recent first).
func (h *History) Entries() []Entry {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.entries)
}

// NormalizePath converts Linux-style (/c/foo/bar, /c) or Windows-style (C:/foo/bar, C:\foo\bar)
// paths into canonical Windows directory paths.
func NormalizePath(raw string) (string, bool) {
	s := strings.TrimSpace(strings.Trim(raw, `"`))
	if s == "" {
		return "", false
	}

	// Linux / Git-Bash / WSL-like style: /c or /c/foo/bar
	if strings.HasPrefix(s, "/") && len(s) >= 2 && isASCIIAlpha(s[1]) {
		if len(s) == 2 || s[2] == '/' || s[2] == '\\' {
			drive := strings.ToUpper(s[1:2])
			rest := ""
			if len(s) > 2 {
				rest = s[2:]
			}
			return buildWinPath(drive, rest), true
		}
	}

	// Windows drive style: C:, C:\foo, C:/foo
	if len(s) >= 2 && isASCIIAlpha(s[0]) && s[1] == ':' {
		if len(s) == 2 || s[2] == '\\' || s[2] == '/' {
			drive := strings.ToUpper(s[0:1])
			rest := ""
			if len(s) > 2 {
				rest = s[2:]
			}
			return buildWinPath(drive, rest), true
		}
	}

	return "", false
}

func buildWinPath(drive, rest string) string {
	rest = strings.ReplaceAll(rest, "/", `\`)
	parts := strings.Split(rest, `\`)
	cleaned := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" || p == "." {
			continue
		}
		if p == ".." && len(cleaned) > 0 {
			cleaned = cleaned[:len(cleaned)-1]
			continue
		}
		if p == ".." {
			continue
		}
		cleaned = append(cleaned, p)
	}
	if len(cleaned) == 0 {
		return drive + `:\`
	}
	return drive + `:\` + strings.Join(cleaned, `\`)
}

func isASCIIAlpha(b byte) bool {
	return ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z')
}

// FormatSlashQuery formats winPath into a Linux-style folder-prefix query ending with "/"
// (preserving whether prevQuery used a space after folderPrefix, and always keeping a space
// when folderPrefix requires space activation such as "/d").
func FormatSlashQuery(prevQuery, folderPrefix, winPath string) string {
	trimmed := strings.TrimSpace(winPath)
	if len(trimmed) < 2 || trimmed[1] != ':' || !isASCIIAlpha(trimmed[0]) {
		return ""
	}
	drive := strings.ToLower(trimmed[0:1])
	rest := strings.Trim(strings.ReplaceAll(trimmed[2:], `\`, "/"), "/")

	folderPrefix = strings.TrimSpace(folderPrefix)
	if folderPrefix == "" {
		folderPrefix = "/d"
	}
	prefix := strings.TrimRight(folderPrefix, "/")
	if launcher.RequiresSpace(folderPrefix) || strings.HasPrefix(strings.TrimLeft(prevQuery, " \t"), folderPrefix+" ") {
		prefix = folderPrefix + " "
	}
	if rest == "" {
		return prefix + "/" + drive + "/"
	}
	return prefix + "/" + drive + "/" + rest + "/"
}

// Search resolves live directory completions (supporting /c/xxx) and fzf-matches in-memory folder history.
func (h *History) Search(term string, ops *DirOps, limit int) []launcher.Result {
	if ops == nil {
		ops = &DirOps{}
	}
	existsFn := ops.Exists
	if existsFn == nil {
		existsFn = h.cachedDirExists
	}
	subdirsFn := ops.Subdirs
	if subdirsFn == nil {
		subdirsFn = h.cachedSubdirs
	}
	drivesFn := ops.Drives
	if drivesFn == nil {
		drivesFn = defaultDrives
	}

	trimmed := strings.TrimSpace(term)
	query := search.Prepare(trimmed)
	seen := make(map[string]struct{})
	var results []launcher.Result

	if winPath, ok := NormalizePath(trimmed); ok {
		dirMatches := completeDirectoryPath(trimmed, winPath, limit, existsFn, subdirsFn)
		for _, r := range dirMatches {
			key := strings.ToLower(r.Path)
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			results = append(results, r)
			if limit > 0 && len(results) >= limit {
				return results
			}
		}
	}

	h.mu.Lock()
	snapshot := slices.Clone(h.entries)
	h.mu.Unlock()

	type scored struct {
		entry Entry
		score int
	}
	var matched []scored
	for idx, e := range snapshot {
		key := strings.ToLower(e.Path)
		if _, dup := seen[key]; dup {
			continue
		}
		if trimmed == "" {
			matched = append(matched, scored{entry: e, score: 1000 - idx})
			continue
		}
		base := folderDisplayName(e.Path)
		sBase, okBase := query.ScorePinyin(base)
		sFull, okFull := query.ScorePinyin(e.Path)
		if !okBase && !okFull {
			continue
		}
		s := sFull
		if okBase {
			s = max(s, sBase+50)
		}
		matched = append(matched, scored{entry: e, score: s})
	}

	if trimmed != "" {
		slices.SortStableFunc(matched, func(a, b scored) int {
			if c := cmp.Compare(b.score, a.score); c != 0 {
				return c
			}
			return cmp.Compare(b.entry.LastUsed, a.entry.LastUsed)
		})
	}

	for _, m := range matched {
		if limit > 0 && len(results) >= limit {
			break
		}
		p := m.entry.Path
		seen[strings.ToLower(p)] = struct{}{}
		results = append(results, launcher.Result{
			ID:       "dir:hist:" + strings.ToLower(p),
			Kind:     launcher.KindFolder,
			Title:    folderDisplayName(p),
			Subtitle: p,
			Badge:    "history",
			Path:     p,
			IsDir:    true,
			Score:    m.score,
			Actions:  folderActions(),
		})
	}

	// When no history exists and the user hasn't typed a filter yet, surface logical drives as entry points.
	if trimmed == "" && len(results) == 0 {
		for i, drv := range drivesFn() {
			if limit > 0 && len(results) >= limit {
				break
			}
			key := strings.ToLower(drv)
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			results = append(results, launcher.Result{
				ID:       "dir:drv:" + key,
				Kind:     launcher.KindFolder,
				Title:    drv,
				Subtitle: drv,
				Badge:    "open",
				Path:     drv,
				IsDir:    true,
				Score:    500 - i,
				Actions:  folderActions(),
			})
		}
	}
	return results
}

func (h *History) cachedDirExists(winPath string) bool {
	key := strings.ToLower(winPath)
	now := time.Now()
	h.mu.Lock()
	if h.dirCache != nil {
		if c, ok := h.dirCache[key]; ok && now.Before(c.existsUntil) {
			h.mu.Unlock()
			return c.exists
		}
	}
	h.mu.Unlock()

	exists := defaultDirExists(winPath)
	h.mu.Lock()
	if h.dirCache == nil {
		h.dirCache = make(map[string]cachedDirEntry)
	}
	if len(h.dirCache) > 256 {
		h.evictDirCache()
	}
	prev := h.dirCache[key]
	prev.exists = exists
	prev.existsUntil = now.Add(dirCacheTTL)
	h.dirCache[key] = prev
	h.mu.Unlock()
	return exists
}

func (h *History) cachedSubdirs(winPath string) []string {
	key := strings.ToLower(winPath)
	now := time.Now()
	h.mu.Lock()
	if h.dirCache != nil {
		if c, ok := h.dirCache[key]; ok && now.Before(c.subdirsUntil) {
			out := slices.Clone(c.subdirs)
			h.mu.Unlock()
			return out
		}
	}
	h.mu.Unlock()

	subs := defaultSubdirs(winPath)
	h.mu.Lock()
	if h.dirCache == nil {
		h.dirCache = make(map[string]cachedDirEntry)
	}
	if len(h.dirCache) > 256 {
		h.evictDirCache()
	}
	prev := h.dirCache[key]
	prev.subdirs = slices.Clone(subs)
	prev.subdirsUntil = now.Add(dirCacheTTL)
	h.dirCache[key] = prev
	h.mu.Unlock()
	return subs
}

// evictDirCache trims the directory cache without wiping all entries:
// expired entries are removed first, then the oldest by expiry until under cap.
func (h *History) evictDirCache() {
	now := time.Now()
	for k, c := range h.dirCache {
		if !now.Before(c.existsUntil) && !now.Before(c.subdirsUntil) {
			delete(h.dirCache, k)
		}
	}
	if len(h.dirCache) <= 256 {
		return
	}
	type kv struct {
		key string
		exp time.Time
	}
	items := make([]kv, 0, len(h.dirCache))
	for k, c := range h.dirCache {
		exp := c.existsUntil
		if c.subdirsUntil.After(exp) {
			exp = c.subdirsUntil
		}
		items = append(items, kv{key: k, exp: exp})
	}
	slices.SortFunc(items, func(a, b kv) int {
		return a.exp.Compare(b.exp)
	})
	toRemove := len(items) - 256
	for i := 0; i < toRemove && i < len(items); i++ {
		delete(h.dirCache, items[i].key)
	}
}

func completeDirectoryPath(rawTrimmed, winPath string, limit int, existsFn func(string) bool, subdirsFn func(string) []string) []launcher.Result {
	var out []launcher.Result
	seen := make(map[string]struct{})

	add := func(p, badge string, score int) {
		key := strings.ToLower(p)
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		out = append(out, launcher.Result{
			ID:       "dir:fs:" + key,
			Kind:     launcher.KindFolder,
			Title:    folderDisplayName(p),
			Subtitle: p,
			Badge:    badge,
			Path:     p,
			IsDir:    true,
			Score:    score,
			Actions:  folderActions(),
		})
	}

	isRoot := isDriveRoot(winPath)
	trailingSlash := strings.HasSuffix(rawTrimmed, "/") || strings.HasSuffix(rawTrimmed, `\`)

	if isRoot || trailingSlash {
		if existsFn(winPath) {
			add(winPath, "open", 2000)
			for i, name := range subdirsFn(winPath) {
				if limit > 0 && len(out) >= limit {
					break
				}
				child := joinWinPath(winPath, name)
				add(child, "open", 1800-i)
			}
		} else {
			add(winPath, "missing", 1500)
		}
		return out
	}

	// Partial name: e.g. /f/co -> winPath="F:\co", parent="F:\", needle="co"
	if existsFn(winPath) {
		add(winPath, "open", 2200)
	}

	parent, needle := splitWinParent(winPath)
	if parent != "" && needle != "" {
		type cand struct {
			path  string
			score int
		}
		var cands []cand
		needleQuery := search.Prepare(needle)
		for _, name := range subdirsFn(parent) {
			if s, ok := needleQuery.ScorePinyin(name); ok {
				cands = append(cands, cand{path: joinWinPath(parent, name), score: s})
			}
		}
		slices.SortStableFunc(cands, func(a, b cand) int {
			if c := cmp.Compare(b.score, a.score); c != 0 {
				return c
			}
			return cmp.Compare(strings.ToLower(a.path), strings.ToLower(b.path))
		})
		for _, c := range cands {
			if limit > 0 && len(out) >= limit {
				break
			}
			add(c.path, "open", 1900+c.score)
		}
	}

	if len(out) == 0 {
		add(winPath, "missing", 1500)
	}
	return out
}

func isDriveRoot(winPath string) bool {
	return len(winPath) == 3 && isASCIIAlpha(winPath[0]) && winPath[1] == ':' && winPath[2] == '\\'
}

func splitWinParent(winPath string) (parent, base string) {
	trimmed := strings.TrimRight(winPath, `\`)
	idx := strings.LastIndexByte(trimmed, '\\')
	if idx < 0 {
		return "", ""
	}
	parent = trimmed[:idx]
	if len(parent) == 2 && parent[1] == ':' {
		parent += `\`
	}
	return parent, trimmed[idx+1:]
}

func joinWinPath(parent, child string) string {
	if strings.HasSuffix(parent, `\`) {
		return parent + child
	}
	return parent + `\` + child
}

func folderDisplayName(winPath string) string {
	trimmed := strings.TrimRight(winPath, `\`)
	if len(trimmed) == 2 && trimmed[1] == ':' {
		return winPath
	}
	idx := strings.LastIndex(trimmed, `\`)
	if idx < 0 || idx == len(trimmed)-1 {
		return winPath
	}
	return trimmed[idx+1:]
}

func defaultDirExists(winPath string) bool {
	info, err := os.Stat(winPath)
	return err == nil && info.IsDir()
}

func defaultSubdirs(winPath string) []string {
	entries, err := os.ReadDir(winPath)
	if err != nil {
		return nil
	}
	const maxScan = 5000
	var out []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		out = append(out, e.Name())
		if len(out) >= maxScan {
			break
		}
	}
	return out
}

func folderActions() []launcher.ActionButton {
	return []launcher.ActionButton{
		{
			ID:       launcher.ActionPrimary,
			Label:    "Open",
			Shortcut: "Enter",
			Tooltip:  "Open in new Explorer window (Enter)",
		},
		{
			ID:       launcher.ActionCopyPath,
			Label:    "Copy",
			Shortcut: "Ctrl+C",
			Tooltip:  "Copy path (Ctrl+C)",
		},
	}
}
