package pathprog

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"quick/internal/launcher"
	"quick/internal/search"
)

const defaultPathExt = ".COM;.EXE;.BAT;.CMD;.VBS;.VBE;.JS;.JSE;.WSF;.WSH;.MSC"

// Program represents a discovered executable in PATH.
type Program struct {
	BaseName string
	FileName string
	Ext      string
	Path     string
	Dir      string
	Order    int
}

// Index caches executables discovered from PATH and serves concurrent searches.
type Index struct {
	mu       sync.RWMutex
	programs []Program
	loading  bool
}

// NewIndex creates an empty PATH program index.
func NewIndex() *Index {
	return &Index{}
}

// Refresh scans PATH and PATHEXT synchronously and updates the cache.
func (idx *Index) Refresh() int {
	items := ScanEnv()
	idx.mu.Lock()
	idx.programs = items
	idx.loading = false
	idx.mu.Unlock()
	return len(items)
}

// RefreshAsync scans PATH in a background goroutine and invokes onDone when finished.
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

// Loading reports whether an asynchronous PATH scan is currently running.
func (idx *Index) Loading() bool {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	return idx.loading
}

// Count returns the number of cached programs.
func (idx *Index) Count() int {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	return len(idx.programs)
}

// SetPrograms replaces the cached program slice (primarily for testing).
func (idx *Index) SetPrograms(items []Program) {
	idx.mu.Lock()
	idx.programs = slices.Clone(items)
	idx.loading = false
	idx.mu.Unlock()
}

// Search ranks cached PATH executables against query. Empty queries return nil.
func (idx *Index) Search(query string, limit int) []launcher.Result {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil
	}
	prepared := search.Prepare(q)

	idx.mu.RLock()
	items := idx.programs
	idx.mu.RUnlock()

	type scored struct {
		prog  Program
		score int
	}

	matches := make([]scored, 0, min(len(items), 64))
	for _, p := range items {
		s, ok := scoreProgram(p, prepared)
		if !ok {
			continue
		}
		matches = append(matches, scored{prog: p, score: s})
	}

	slices.SortStableFunc(matches, func(a, b scored) int {
		if c := cmp.Compare(b.score, a.score); c != 0 {
			return c
		}
		if c := cmp.Compare(a.prog.Order, b.prog.Order); c != 0 {
			return c
		}
		return cmp.Compare(strings.ToLower(a.prog.FileName), strings.ToLower(b.prog.FileName))
	})

	if limit > 0 && len(matches) > limit {
		matches = matches[:limit]
	}

	results := make([]launcher.Result, 0, len(matches))
	for _, m := range matches {
		p := m.prog
		results = append(results, launcher.Result{
			ID:       "prog:" + strings.ToLower(p.Path),
			Kind:     launcher.KindProgram,
			Title:    p.FileName,
			Subtitle: p.Path,
			Badge:    strings.TrimPrefix(strings.ToUpper(p.Ext), "."),
			Path:     p.Path,
			Score:    m.score,
			Actions:  programActions(),
		})
	}
	return results
}

func scoreProgram(p Program, query search.PreparedQuery) (int, bool) {
	if s, ok := query.ScorePinyin(p.BaseName); ok {
		return s + extBonus(p.Ext), true
	}
	if s, ok := query.ScorePinyin(p.FileName); ok {
		return s - 10 + extBonus(p.Ext), true
	}
	return 0, false
}

func extBonus(ext string) int {
	switch strings.ToLower(ext) {
	case ".exe":
		return 15
	case ".cmd", ".bat":
		return 8
	case ".com":
		return 5
	default:
		return 0
	}
}

func programActions() []launcher.ActionButton {
	return []launcher.ActionButton{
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

// ScanEnv reads PATH and PATHEXT from the current environment and returns executables.
func ScanEnv() []Program {
	return ScanPATH(os.Getenv("PATH"), os.Getenv("PATHEXT"), os.PathListSeparator)
}

// ScanPATH scans the given PATH and PATHEXT values using listSep as the directory separator.
func ScanPATH(pathEnv, pathExtEnv string, listSep rune) []Program {
	if strings.TrimSpace(pathEnv) == "" {
		return nil
	}
	exts := parsePathExt(pathExtEnv)
	dirs := strings.Split(pathEnv, string(listSep))

	seenDir := make(map[string]struct{}, len(dirs))
	seenPath := make(map[string]struct{}, 256)
	var out []Program
	order := 0

	for _, rawDir := range dirs {
		dir := strings.TrimSpace(strings.Trim(rawDir, `"`))
		if dir == "" {
			continue
		}
		cleanDir := filepath.Clean(dir)
		dirKey := strings.ToLower(cleanDir)
		if _, exists := seenDir[dirKey]; exists {
			continue
		}
		seenDir[dirKey] = struct{}{}

		entries, err := os.ReadDir(cleanDir)
		if err != nil {
			continue
		}

		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			ext := filepath.Ext(name)
			if ext == "" {
				continue
			}
			lowerExt := strings.ToLower(ext)
			if _, allowed := exts[lowerExt]; !allowed {
				continue
			}

			fullPath := filepath.Join(cleanDir, name)
			pathKey := strings.ToLower(fullPath)
			if _, dup := seenPath[pathKey]; dup {
				continue
			}
			seenPath[pathKey] = struct{}{}

			out = append(out, Program{
				BaseName: strings.TrimSuffix(name, ext),
				FileName: name,
				Ext:      lowerExt,
				Path:     fullPath,
				Dir:      cleanDir,
				Order:    order,
			})
			order++
		}
	}
	return out
}

func parsePathExt(raw string) map[string]struct{} {
	if strings.TrimSpace(raw) == "" {
		raw = defaultPathExt
	}
	exts := make(map[string]struct{})
	for _, part := range strings.Split(raw, ";") {
		ext := strings.ToLower(strings.TrimSpace(part))
		if ext == "" {
			continue
		}
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		exts[ext] = struct{}{}
	}
	return exts
}
