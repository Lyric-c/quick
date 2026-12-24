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
	CurrentVersion = 5
)

// Prefixes defines customizable command prefixes for each search mode.
type Prefixes struct {
	File    string `json:"file"`
	Folder  string `json:"folder"`
	Window  string `json:"window"`
	Service string `json:"service"`
	Program string `json:"program"`
	Help    string `json:"help"`
}

// KeyRemap describes a single keyboard remap rule: From is a key or
// modifier+key combo (e.g. "CapsLock", "Alt+H"), To is a single target key.
type KeyRemap struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Keyboard stores keyboard remapping settings.
type Keyboard struct {
	Enabled       bool       `json:"enabled"`
	CoverElevated bool       `json:"cover_elevated"`
	Remaps        []KeyRemap `json:"remaps"`
}

// Config stores user-configurable application settings next to the executable.
type Config struct {
	Version  int      `json:"version"`
	Language string   `json:"language"`
	LogLevel string   `json:"log_level"`
	Hotkeys  []string `json:"hotkeys"`
	Prefixes Prefixes `json:"prefixes"`
	Keyboard Keyboard `json:"keyboard"`
}

// DefaultPrefixes returns the built-in command prefixes (/f, /d, /s, /w, ., /help).
func DefaultPrefixes() Prefixes {
	return Prefixes{
		File:    "/f",
		Folder:  "/d",
		Service: "/s",
		Window:  "/w",
		Program: ".",
		Help:    "/help",
	}
}

// DefaultHotkeys returns the built-in global shortcut fallback chain.
func DefaultHotkeys() []string {
	return []string{"Alt+Space", "Alt+Shift+Space"}
}

// DefaultKeyboardRemaps returns the default CapsLock and Alt+hjkl remaps.
func DefaultKeyboardRemaps() []KeyRemap {
	return []KeyRemap{
		{From: "CapsLock", To: "Esc"},
		{From: "Alt+H", To: "Left"},
		{From: "Alt+J", To: "Down"},
		{From: "Alt+K", To: "Up"},
		{From: "Alt+L", To: "Right"},
	}
}

// DefaultKeyboard returns the built-in keyboard remapping settings.
func DefaultKeyboard() Keyboard {
	return Keyboard{
		Enabled:       true,
		CoverElevated: false,
		Remaps:        DefaultKeyboardRemaps(),
	}
}

// NormalizeKeyboard trims rule fields and drops empty/duplicate entries.
func NormalizeKeyboard(k Keyboard) Keyboard {
	seen := make(map[string]struct{}, len(k.Remaps))
	remaps := make([]KeyRemap, 0, len(k.Remaps))
	for _, r := range k.Remaps {
		from := strings.TrimSpace(r.From)
		to := strings.TrimSpace(r.To)
		if from == "" || to == "" {
			continue
		}
		key := strings.ToLower(from + "\x00" + to)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		remaps = append(remaps, KeyRemap{From: from, To: to})
	}
	k.Remaps = remaps
	return k
}

// Default returns the default configuration (Chinese UI, warn logging, default hotkeys,
// /f /d /s . /help prefixes, and default CapsLock/Alt+hjkl keyboard remaps).
func Default() Config {
	return Config{
		Version:  CurrentVersion,
		Language: "zh",
		LogLevel: applog.DefaultLevel,
		Hotkeys:  DefaultHotkeys(),
		Prefixes: DefaultPrefixes(),
		Keyboard: DefaultKeyboard(),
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
	p.Window = strings.TrimSpace(p.Window)
	if p.Window == "" {
		p.Window = def.Window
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
		{"window", p.Window},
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

// LoadFrom reads quick.json from an explicit path without creating or upgrading it.
func LoadFrom(path string) Config {
	cfg, _ := loadFile(path)
	return cfg
}

// EnsureFile creates quick.json with defaults if missing, or backfills missing sections
// (such as prefixes, hotkeys, or log_level) on an older config file.
func EnsureFile() Config {
	cfg, _ := EnsureFileWithError()
	return cfg
}

// EnsureFileWithError behaves like EnsureFile and also returns any JSON parse
// error encountered while reading an existing quick.json (in which case default
// settings are returned without modifying the file on disk).
func EnsureFileWithError() (Config, error) {
	cfg, err := ensureFileWithError(Path(fileName))
	for _, w := range CheckPrefixConflicts(cfg.Prefixes) {
		applog.Warnf("%s", w)
	}
	return cfg, err
}

func ensureFile(path string) Config {
	cfg, _ := ensureFileWithError(path)
	return cfg
}

func ensureFileWithError(path string) (Config, error) {
	cfg, needsWrite, parseErr := loadFileWithError(path)
	if needsWrite {
		if err := saveFile(path, cfg); err != nil {
			applog.Errorf("save config %s: %v", path, err)
		} else {
			applog.Infof("Quick: initialized/upgraded config %s (version=%d)", path, cfg.Version)
		}
	}
	return cfg, parseErr
}

func loadFile(path string) (Config, bool) {
	cfg, needsWrite, _ := loadFileWithError(path)
	return cfg, needsWrite
}

func loadFileWithError(path string) (Config, bool, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, os.IsNotExist(err), nil
	}
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(data, &rawMap); err != nil {
		applog.Warnf("parse config %s: %v; using defaults", path, err)
		return cfg, false, err
	}

	parsed := Default()
	// Start Version at 0 before unmarshaling so unversioned files are detected as legacy.
	parsed.Version = 0
	if err := json.Unmarshal(data, &parsed); err != nil {
		applog.Warnf("parse config %s: %v; using defaults", path, err)
		return cfg, false, err
	}
	if parsed.Language == "en" || parsed.Language == "zh" {
		cfg.Language = parsed.Language
	}
	cfg.Version = CurrentVersion
	cfg.LogLevel = applog.NormalizeLevel(parsed.LogLevel)
	cfg.Hotkeys = NormalizeHotkeys(parsed.Hotkeys)
	cfg.Prefixes = NormalizePrefixes(parsed.Prefixes)
	cfg.Keyboard = NormalizeKeyboard(parsed.Keyboard)

	needsUpgrade := parsed.Version < CurrentVersion || !hasAllKeys(rawMap, "version", "language", "log_level", "hotkeys", "prefixes", "keyboard")
	if !needsUpgrade {
		var pfxMap map[string]json.RawMessage
		if err := json.Unmarshal(rawMap["prefixes"], &pfxMap); err != nil {
			needsUpgrade = true
		} else if !hasAllKeys(pfxMap, "file", "folder", "service", "window", "program", "help") {
			needsUpgrade = true
		}
	}
	if !needsUpgrade {
		var kbMap map[string]json.RawMessage
		if err := json.Unmarshal(rawMap["keyboard"], &kbMap); err != nil {
			needsUpgrade = true
		} else if !hasAllKeys(kbMap, "enabled", "cover_elevated", "remaps") {
			needsUpgrade = true
		}
	}
	return cfg, needsUpgrade, nil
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
	cfg.Keyboard = NormalizeKeyboard(cfg.Keyboard)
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
