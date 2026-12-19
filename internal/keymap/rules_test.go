package keymap

import (
	"strings"
	"testing"
)

func defaultCompiled() *Compiled {
	return Compile([]Spec{
		{From: "CapsLock", To: "Esc"},
		{From: "Alt+H", To: "Left"},
		{From: "Alt+J", To: "Down"},
		{From: "Alt+K", To: "Up"},
		{From: "Alt+L", To: "Right"},
	})
}

func TestCompileDefaultRules(t *testing.T) {
	c := defaultCompiled()
	if len(c.Warnings()) != 0 {
		t.Fatalf("unexpected warnings: %v", c.Warnings())
	}
	if target, ok := c.singleTarget(vkCapsLock); !ok || target != vkEsc {
		t.Fatalf("CapsLock single target = (%v, %v), want Esc", target, ok)
	}
	cases := []struct {
		key    uint16
		mods   Modifiers
		target uint16
	}{
		{'H', ModAlt, vkLeft},
		{'J', ModAlt, vkDown},
		{'K', ModAlt, vkUp},
		{'L', ModAlt, vkRight},
	}
	for _, tc := range cases {
		rule, ok := c.shortcutFor(tc.key, tc.mods)
		if !ok || rule.Target != tc.target {
			t.Errorf("shortcutFor(%c, %v) = (%+v, %v), want target %#x", tc.key, tc.mods, rule, ok, tc.target)
		}
	}
	if _, ok := c.shortcutFor('H', ModAlt|ModCtrl); ok {
		t.Errorf("Alt+Ctrl+H should not match Alt+H rule")
	}
}

func TestCompileParsingValidation(t *testing.T) {
	c := Compile([]Spec{
		{From: " Ctrl+Alt+Shift+Win+J ", To: " down "},
		{From: "", To: "Esc"},
		{From: "Alt", To: "Esc"},
		{From: "Alt+H+J", To: "Left"},
		{From: "Nope", To: "Esc"},
		{From: "Alt+H", To: "Nope"},
		{From: "Alt+H", To: "Alt"},
		{From: "A", To: "A"},
		{From: "Alt+H", To: "Ctrl+V"},
		// Duplicates and shadowing.
		{From: "CapsLock", To: "Esc"},
		{From: "CapsLock", To: "A"},
		{From: "Alt+K", To: "Up"},
		{From: "Alt+K", To: "Down"},
		{From: "A", To: "B"},
		{From: "A", To: "C"},
		{From: "Alt+A", To: "Left"},
	})
	if rule, ok := c.shortcutFor('J', ModAlt|ModCtrl|ModShift|ModWin); !ok || rule.Target != vkDown {
		t.Fatalf("multi-modifier rule = (%+v, %v), want down", rule, ok)
	}
	if target, ok := c.singleTarget('A'); !ok || target != 'B' {
		t.Fatalf("duplicate single rule = (%v, %v), want first target B", target, ok)
	}
	if _, ok := c.shortcutFor('A', ModAlt); ok {
		t.Fatalf("shortcut shadowed by single-key remap should be skipped")
	}
	if rule, ok := c.shortcutFor('K', ModAlt); !ok || rule.Target != vkUp {
		t.Fatalf("duplicate shortcut should keep first rule, got (%+v, %v)", rule, ok)
	}
	warnings := c.Warnings()
	if len(warnings) < 10 {
		t.Fatalf("expected validation warnings for invalid/duplicate specs, got %d: %v", len(warnings), warnings)
	}
	joined := strings.Join(warnings, "\n")
	for _, want := range []string{"duplicate single-key remap", "duplicate shortcut", "shadowed by single-key remap", "maps to itself", "target", "unknown"} {
		if !strings.Contains(joined, want) {
			t.Errorf("warnings missing %q: %v", want, warnings)
		}
	}
}

func TestCompileEmpty(t *testing.T) {
	c := Compile(nil)
	if len(c.Warnings()) != 0 {
		t.Fatalf("warnings = %v", c.Warnings())
	}
	if _, ok := c.singleTarget('A'); ok {
		t.Fatalf("empty compiled should have no rules")
	}
}
