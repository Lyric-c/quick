package keymap

import (
	"fmt"
	"strings"
)

// Modifiers is a bitmask of shortcut modifier keys.
type Modifiers uint8

const (
	ModAlt Modifiers = 1 << iota
	ModCtrl
	ModShift
	ModWin
)

// Virtual key codes (values match Windows VK_* constants).
const (
	vkBackspace uint16 = 0x08
	vkTab       uint16 = 0x09
	vkEnter     uint16 = 0x0D
	vkShift     uint16 = 0x10
	vkCtrl      uint16 = 0x11
	vkAlt       uint16 = 0x12
	vkCapsLock  uint16 = 0x14
	vkEsc       uint16 = 0x1B
	vkSpace     uint16 = 0x20
	vkPageUp    uint16 = 0x21
	vkPageDown  uint16 = 0x22
	vkEnd       uint16 = 0x23
	vkHome      uint16 = 0x24
	vkLeft      uint16 = 0x25
	vkUp        uint16 = 0x26
	vkRight     uint16 = 0x27
	vkDown      uint16 = 0x28
	vkInsert    uint16 = 0x2D
	vkDelete    uint16 = 0x2E
	vkWin       uint16 = 0x5B
	vkRWin      uint16 = 0x5C

	vkLShift uint16 = 0xA0
	vkRShift uint16 = 0xA1
	vkLCtrl  uint16 = 0xA2
	vkRCtrl  uint16 = 0xA3
	vkLMenu  uint16 = 0xA4
	vkRMenu  uint16 = 0xA5
)

var namedKeys = map[string]uint16{
	"esc":        vkEsc,
	"escape":     vkEsc,
	"capslock":   vkCapsLock,
	"caps":       vkCapsLock,
	"tab":        vkTab,
	"space":      vkSpace,
	"enter":      vkEnter,
	"return":     vkEnter,
	"backspace":  vkBackspace,
	"delete":     vkDelete,
	"del":        vkDelete,
	"insert":     vkInsert,
	"ins":        vkInsert,
	"home":       vkHome,
	"end":        vkEnd,
	"pageup":     vkPageUp,
	"pgup":       vkPageUp,
	"pagedown":   vkPageDown,
	"pgdn":       vkPageDown,
	"left":       vkLeft,
	"arrowleft":  vkLeft,
	"up":         vkUp,
	"arrowup":    vkUp,
	"right":      vkRight,
	"arrowright": vkRight,
	"down":       vkDown,
	"arrowdown":  vkDown,
}

var modifierNames = map[string]Modifiers{
	"alt":     ModAlt,
	"ctrl":    ModCtrl,
	"control": ModCtrl,
	"shift":   ModShift,
	"win":     ModWin,
	"windows": ModWin,
	"lwin":    ModWin,
	"rwin":    ModWin,
}

func parseKeyName(name string) (uint16, bool) {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return 0, false
	}
	if len(n) == 1 {
		b := n[0]
		if b >= 'a' && b <= 'z' {
			return uint16(b - 'a' + 'A'), true
		}
		if b >= '0' && b <= '9' {
			return uint16(b), true
		}
		return 0, false
	}
	vk, ok := namedKeys[n]
	return vk, ok
}

func modifierBit(vk uint16) Modifiers {
	switch vk {
	case vkAlt, vkLMenu, vkRMenu:
		return ModAlt
	case vkCtrl, vkLCtrl, vkRCtrl:
		return ModCtrl
	case vkShift, vkLShift, vkRShift:
		return ModShift
	case vkWin, vkRWin:
		return ModWin
	}
	return 0
}

func isModifierVK(vk uint16) bool {
	return modifierBit(vk) != 0
}

// Spec is a raw keyboard remap definition from configuration (e.g. "Alt+H" -> "Left").
type Spec struct {
	From string
	To   string
}

// Rule is a parsed remap rule.
type Rule struct {
	Mods   Modifiers
	Key    uint16
	Target uint16
}

func parseSpec(spec Spec) (Rule, error) {
	from := strings.TrimSpace(spec.From)
	to := strings.TrimSpace(spec.To)
	if from == "" || to == "" {
		return Rule{}, fmt.Errorf("empty from/to")
	}
	if strings.Contains(to, "+") {
		return Rule{}, fmt.Errorf("target %q must be a single key", to)
	}
	target, ok := parseKeyName(to)
	if !ok {
		return Rule{}, fmt.Errorf("unknown target key %q", to)
	}
	if isModifierVK(target) {
		return Rule{}, fmt.Errorf("target %q cannot be a modifier", to)
	}

	parts := strings.Split(from, "+")
	var mods Modifiers
	var key uint16
	foundKey := false
	for _, raw := range parts {
		token := strings.TrimSpace(raw)
		if token == "" {
			return Rule{}, fmt.Errorf("empty token in %q", from)
		}
		if m, ok := modifierNames[strings.ToLower(token)]; ok {
			mods |= m
			continue
		}
		if foundKey {
			return Rule{}, fmt.Errorf("%q has multiple action keys", from)
		}
		vk, ok := parseKeyName(token)
		if !ok {
			return Rule{}, fmt.Errorf("unknown key %q", token)
		}
		key = vk
		foundKey = true
	}
	if !foundKey {
		return Rule{}, fmt.Errorf("%q has no action key", from)
	}
	if mods == 0 && key == target {
		return Rule{}, fmt.Errorf("%q maps to itself", from)
	}
	return Rule{Mods: mods, Key: key, Target: target}, nil
}

// Compiled holds validated remap rules for engine lookups.
type Compiled struct {
	single    map[uint16]uint16
	shortcuts map[uint16]map[Modifiers]Rule
	warnings  []string
}

// Compile parses specs into lookup tables. Invalid or duplicate rules are skipped with warnings.
func Compile(specs []Spec) *Compiled {
	c := &Compiled{
		single:    make(map[uint16]uint16),
		shortcuts: make(map[uint16]map[Modifiers]Rule),
	}

	type parsedRule struct {
		spec Spec
		rule Rule
	}
	parsed := make([]parsedRule, 0, len(specs))
	for _, spec := range specs {
		rule, err := parseSpec(spec)
		if err != nil {
			c.warnings = append(c.warnings, fmt.Sprintf("keymap: skip %q -> %q: %v", spec.From, spec.To, err))
			continue
		}
		parsed = append(parsed, parsedRule{spec: spec, rule: rule})
	}

	for _, p := range parsed {
		if p.rule.Mods != 0 {
			continue
		}
		if _, dup := c.single[p.rule.Key]; dup {
			c.warnings = append(c.warnings, fmt.Sprintf("keymap: duplicate single-key remap %q -> %q ignored", p.spec.From, p.spec.To))
			continue
		}
		c.single[p.rule.Key] = p.rule.Target
	}

	for _, p := range parsed {
		if p.rule.Mods == 0 {
			continue
		}
		if _, shadowed := c.single[p.rule.Key]; shadowed {
			c.warnings = append(c.warnings, fmt.Sprintf("keymap: shortcut %q -> %q shadowed by single-key remap", p.spec.From, p.spec.To))
			continue
		}
		byMods := c.shortcuts[p.rule.Key]
		if byMods == nil {
			byMods = make(map[Modifiers]Rule)
			c.shortcuts[p.rule.Key] = byMods
		}
		if _, dup := byMods[p.rule.Mods]; dup {
			c.warnings = append(c.warnings, fmt.Sprintf("keymap: duplicate shortcut %q -> %q ignored", p.spec.From, p.spec.To))
			continue
		}
		byMods[p.rule.Mods] = p.rule
	}
	return c
}

// Warnings returns validation warnings from Compile.
func (c *Compiled) Warnings() []string {
	out := make([]string, len(c.warnings))
	copy(out, c.warnings)
	return out
}

func (c *Compiled) singleTarget(key uint16) (uint16, bool) {
	if c == nil {
		return 0, false
	}
	target, ok := c.single[key]
	return target, ok
}

func (c *Compiled) shortcutFor(key uint16, mods Modifiers) (Rule, bool) {
	if c == nil {
		return Rule{}, false
	}
	byMods := c.shortcuts[key]
	if byMods == nil {
		return Rule{}, false
	}
	rule, ok := byMods[mods]
	return rule, ok
}
