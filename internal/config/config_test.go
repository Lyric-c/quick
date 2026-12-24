package config

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestConfigEnsureAndLoadCustomPrefixes(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "quick.json")

	// Missing file should be initialized with defaults (/f, /d, /s, ., /help prefixes and default keyboard remaps).
	cfg := ensureFile(cfgPath)
	if cfg.Language != "zh" || cfg.Prefixes != DefaultPrefixes() || !reflect.DeepEqual(cfg.Hotkeys, DefaultHotkeys()) || !reflect.DeepEqual(cfg.Keyboard, DefaultKeyboard()) {
		t.Fatalf("ensureFile missing = %+v, want defaults %+v", cfg, Default())
	}
	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatalf("expected %s to be created: %v", cfgPath, err)
	}

	// Custom prefixes, hotkeys, log_level, language, and keyboard rules should round-trip cleanly.
	custom := Config{
		Version:  CurrentVersion,
		Language: "en",
		LogLevel: "debug",
		Hotkeys:  []string{"Alt+Q", "Ctrl+Space"},
		Prefixes: Prefixes{
			File:    "/file",
			Folder:  "/dir",
			Service: "/svc",
			Window:  "/win",
			Program: "",
			Help:    "/h",
		},
		Keyboard: Keyboard{
			Enabled:       false,
			CoverElevated: true,
			Remaps: []KeyRemap{
				{From: "CapsLock", To: "Esc"},
				{From: "Ctrl+Q", To: "Win"},
			},
		},
	}
	if err := saveFile(cfgPath, custom); err != nil {
		t.Fatal(err)
	}
	loaded, needsWrite := loadFile(cfgPath)
	if needsWrite {
		t.Errorf("expected needsWrite=false for latest config, got true")
	}
	if !reflect.DeepEqual(loaded, custom) {
		t.Fatalf("loaded = %+v, want %+v", loaded, custom)
	}

	// Legacy file without "prefixes", "hotkeys", "keyboard", or "version" should upgrade on disk while keeping user language.
	if err := os.WriteFile(cfgPath, []byte("{\n  \"language\": \"en\"\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	migrated := ensureFile(cfgPath)
	if migrated.Version != CurrentVersion || migrated.Language != "en" || migrated.LogLevel != "warn" || migrated.Prefixes != DefaultPrefixes() || !reflect.DeepEqual(migrated.Hotkeys, DefaultHotkeys()) || !reflect.DeepEqual(migrated.Keyboard, DefaultKeyboard()) {
		t.Fatalf("migrated = %+v, want version=%d lang=en log_level=warn, default prefixes, hotkeys and keyboard", migrated, CurrentVersion)
	}

	// Partial legacy file (has prefixes without "help" and no "version") should upgrade and preserve custom prefixes.
	partial := "{\n  \"language\": \"en\",\n  \"prefixes\": {\"file\": \"@\", \"folder\": \"_\", \"service\": \"!\", \"program\": \".\"}\n}\n"
	if err := os.WriteFile(cfgPath, []byte(partial), 0o644); err != nil {
		t.Fatal(err)
	}
	upgraded := ensureFile(cfgPath)
	if upgraded.Prefixes.File != "@" || upgraded.Prefixes.Folder != "_" || upgraded.Prefixes.Service != "!" || upgraded.Prefixes.Help != "/help" || upgraded.Prefixes.Window != "/w" {
		t.Fatalf("partial upgrade lost custom prefixes or missed help default: %+v", upgraded.Prefixes)
	}
	if _, stillNeedsWrite := loadFile(cfgPath); stillNeedsWrite {
		t.Errorf("expected upgraded file on disk to satisfy latest schema without further writes")
	}

	// Conflict detection should report duplicate prefixes.
	if c := CheckPrefixConflicts(Prefixes{File: "/f", Folder: "/f", Service: "/s", Help: "/help"}); len(c) != 1 {
		t.Fatalf("CheckPrefixConflicts = %v, want 1 conflict", c)
	}

	// Keyboard normalization trims entries and drops empty/duplicate rules.
	norm := NormalizeKeyboard(Keyboard{
		Enabled: true,
		Remaps: []KeyRemap{
			{From: " CapsLock ", To: " Esc "},
			{From: "", To: "A"},
			{From: "Alt+H", To: ""},
			{From: "CapsLock", To: "Esc"},
			{From: "Alt+H", To: "Left"},
		},
	})
	if len(norm.Remaps) != 2 || norm.Remaps[0] != (KeyRemap{From: "CapsLock", To: "Esc"}) || norm.Remaps[1] != (KeyRemap{From: "Alt+H", To: "Left"}) {
		t.Fatalf("NormalizeKeyboard remaps = %+v, want trimmed/deduplicated 2 entries", norm.Remaps)
	}
}

func TestInvalidConfigBacksUpBeforeOverwrite(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "quick.json")
	bad := []byte("{not valid json")
	if err := os.WriteFile(cfgPath, bad, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, parseErr := ensureFileWithError(cfgPath)
	if parseErr == nil {
		t.Errorf("ensureFileWithError should report parse error for invalid config")
	}
	if cfg.Language != "zh" || cfg.Prefixes != DefaultPrefixes() {
		t.Fatalf("invalid config should yield defaults, got %+v", cfg)
	}
	if got, _ := os.ReadFile(cfgPath); !bytes.Equal(got, bad) {
		t.Fatalf("ensureFileWithError unexpectedly modified the invalid config file")
	}

	if err := saveFile(cfgPath, Default()); err != nil {
		t.Fatal(err)
	}
	backup, err := os.ReadFile(cfgPath + ".bak")
	if err != nil {
		t.Fatalf("expected invalid config backup: %v", err)
	}
	if !bytes.Equal(backup, bad) {
		t.Fatalf("backup = %q, want %q", backup, bad)
	}
	loaded, outdated := loadFile(cfgPath)
	if outdated || loaded.Language != "zh" || loaded.Prefixes != DefaultPrefixes() {
		t.Fatalf("reloaded config = %+v (outdated=%v), want defaults", loaded, outdated)
	}
}
