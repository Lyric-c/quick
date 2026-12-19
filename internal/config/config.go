package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"quick/internal/applog"
)

const (
	fileName       = "quick.json"
	CurrentVersion = 3
)

// Prefixes defines customizable command prefixes for each search mode.
type Prefixes struct {
	File    string `json:"file"`
	Folder  string `json:"folder"`
	Service string `json:"service"`
	Program string `json:"program"`
	Help    string `json:"help"`
}

// Config stores user-configurable application settings next to the executable.
type Config struct {
	Version  int      `json:"version"`
	Language string   `json:"language"`
	LogLevel string   `json:"log_level"`
	Hotkeys  []string `json:"hotkeys"`
	Prefixes Prefixes `json:"prefixes"`
}

// DefaultPrefixes returns the built-in command prefixes (/f, /d, /s, ., /help).
func DefaultPrefixes() Prefixes {
	return Prefixes{
		File:    "/f",
		Folder:  "/d",
		Service: "/s",
		Program: ".",
		Help:    "/help",
	}
}

// DefaultHotkeys returns the built-in global shortcut fallback chain.
func DefaultHotkeys() []string {
	return []string{"Alt+Space", "Alt+Shift+Space"}
}

// Default returns the default configuration (Chinese UI, warn logging, default hotkeys, /f /d /s . /help prefixes).
func Default() Config {
	return Config{
		Version:  CurrentVersion,
		Language: "zh",
		LogLevel: applog.DefaultLevel,
		Hotkeys:  DefaultHotkeys(),
		Prefixes: DefaultPrefixes(),
	}
}

// NormalizePrefixes trims whitespace and restores built-in defaults for empty required prefixes.
func NormalizePrefixes(p Prefixes) Prefixes {
	def := DefaultPrefixes()
	p.File = strings.TrimSpace(p.File)
	if p.File == "" {
		p.File = def.File
	}
	p.Folder = strings.TrimSpace(p.Folder)
	if p.Folder == "" {
		p.Folder = def.Folder
	}
	p.Service = strings.TrimSpace(p.Service)
	if p.Service == "" {
		p.Service = def.Service
	}
	p.Program = strings.TrimSpace(p.Program)
	p.Help = strings.TrimSpace(p.Help)
	if p.Help == "" {
		p.Help = def.Help
	}
	return p
}

// NormalizeHotkeys trims, deduplicates, and falls back to DefaultHotkeys when empty.
func NormalizeHotkeys(hotkeys []string) []string {
	seen := make(map[string]struct{}, len(hotkeys))
	out := make([]string, 0, len(hotkeys))
	for _, h := range hotkeys {
		trimmed := strings.TrimSpace(h)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, trimmed)
	}
	if len(out) == 0 {
		return DefaultHotkeys()
	}
	return out
}

// CheckPrefixConflicts returns warnings when two non-empty command prefixes collide.
func CheckPrefixConflicts(p Prefixes) []string {
	p = NormalizePrefixes(p)
	items := []struct {
		name string
		val  string
	}{
		{"service", p.Service},
		{"file", p.File},
		{"folder", p.Folder},
		{"program", p.Program},
		{"help", p.Help},
	}
	var warnings []string
	for i := 0; i < len(items); i++ {
		if items[i].val == "" {
			continue
		}
		for j := i + 1; j < len(items); j++ {
			if items[i].val == items[j].val {
				warnings = append(warnings, fmt.Sprintf("command prefix conflict: %q used by both %s and %s", items[i].val, items[i].name, items[j].name))
			}
		}
	}
	return warnings
}

var exeDirOnce sync.Once
var exeDirCached string

// ExeDir returns the directory containing the running executable, falling back to ".".
func ExeDir() string {
	exeDirOnce.Do(func() {
		exe, err := os.Executable()
		if err != nil || exe == "" {
			exeDirCached = "."
			return
		}
		exeDirCached = filepath.Dir(exe)
	})
	return exeDirCached
}

// Path returns the full path of a file stored in the executable's directory.
func Path(name string) string {
	return filepath.Join(ExeDir(), name)
}

// Load reads config from quick.json in the executable directory.
// Missing or unreadable files return default settings.
func Load() Config {
	cfg, _ := loadFile(Path(fileName))
	for _, w := range CheckPrefixConflicts(cfg.Prefixes) {
		applog.Warnf("%s", w)
	}
	return cfg
}

// EnsureFile creates quick.json with defaults if missing, or backfills missing sections
// (such as prefixes, hotkeys, or log_level) on an older config file.
func EnsureFile() Config {
	cfg := ensureFile(Path(fileName))
	for _, w := range CheckPrefixConflicts(cfg.Prefixes) {
		applog.Warnf("%s", w)
	}
	return cfg
}

func ensureFile(path string) Config {
	cfg, needsWrite := loadFile(path)
	if needsWrite {
		if err := saveFile(path, cfg); err != nil {
			applog.Errorf("save config %s: %v", path, err)
		} else {
			applog.Infof("Quick: initialized/upgraded config %s (version=%d)", path, cfg.Version)
		}
	}
	return cfg
}

func loadFile(path string) (Config, bool) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, os.IsNotExist(err)
	}
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(data, &rawMap); err != nil {
		applog.Warnf("parse config %s: %v; using defaults", path, err)
		return cfg, false
	}

	parsed := Default()
	// Start Version at 0 before unmarshaling so unversioned files are detected as legacy.
	parsed.Version = 0
	if err := json.Unmarshal(data, &parsed); err != nil {
		applog.Warnf("parse config %s: %v; using defaults", path, err)
		return cfg, false
	}
	if parsed.Language == "en" || parsed.Language == "zh" {
		cfg.Language = parsed.Language
	}
	cfg.Version = CurrentVersion
	cfg.LogLevel = applog.NormalizeLevel(parsed.LogLevel)
	cfg.Hotkeys = NormalizeHotkeys(parsed.Hotkeys)
	cfg.Prefixes = NormalizePrefixes(parsed.Prefixes)

	needsUpgrade := parsed.Version < CurrentVersion || !hasAllKeys(rawMap, "version", "language", "log_level", "hotkeys", "prefixes")
	if !needsUpgrade {
		var pfxMap map[string]json.RawMessage
		if err := json.Unmarshal(rawMap["prefixes"], &pfxMap); err != nil {
			needsUpgrade = true
		} else if !hasAllKeys(pfxMap, "file", "folder", "service", "program", "help") {
			needsUpgrade = true
		}
	}
	return cfg, needsUpgrade
}

func hasAllKeys(m map[string]json.RawMessage, keys ...string) bool {
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			return false
		}
	}
	return true
}

// Save writes config to quick.json in the executable directory.
func Save(cfg Config) error {
	return saveFile(Path(fileName), cfg)
}

func saveFile(path string, cfg Config) error {
	cfg.Version = CurrentVersion
	if cfg.Language != "en" {
		cfg.Language = "zh"
	}
	cfg.LogLevel = applog.NormalizeLevel(cfg.LogLevel)
	cfg.Hotkeys = NormalizeHotkeys(cfg.Hotkeys)
	cfg.Prefixes = NormalizePrefixes(cfg.Prefixes)
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if old, err := os.ReadFile(path); err == nil && len(old) > 0 && !json.Valid(old) {
		backup := path + ".bak"
		if writeErr := os.WriteFile(backup, old, 0o644); writeErr == nil {
			applog.Warnf("config %s was invalid JSON; backed up to %s before overwrite", path, backup)
		}
	}
	return writeFileAtomic(path, data)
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
