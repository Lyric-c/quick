package keymap

// MaxOutputs is the maximum number of injected events for one physical key event.
const MaxOutputs = 24

// DummyVK is an unused virtual key emitted around modifier state transitions
// to prevent modifier-only side effects such as the Alt menu bar or Win start menu.
const DummyVK uint16 = 0xFF

// OutputEvent describes one synthetic key event to inject.
type OutputEvent struct {
	VK   uint16
	Down bool
}

// Result is the outcome of processing one physical key event.
type Result struct {
	Suppress    bool
	Outputs     [MaxOutputs]OutputEvent
	OutputCount int
}

func (r *Result) add(vk uint16, down bool) {
	if r.OutputCount < MaxOutputs {
		r.Outputs[r.OutputCount] = OutputEvent{VK: vk, Down: down}
		r.OutputCount++
	}
}

func (r *Result) addDummy() {
	r.add(DummyVK, true)
	r.add(DummyVK, false)
}

// KeyEvent is one physical key event delivered by the keyboard hook.
type KeyEvent struct {
	VK       uint16
	Down     bool
	Repeat   bool
	Injected bool
}

// Engine is the pure-Go keyboard remapping state machine.
type Engine struct {
	rules *Compiled

	physKeys    [256]bool
	modsDownRaw [256]bool

	singleActive [256]bool
	singleTarget [256]uint16

	shortcutActive [256]bool
	shortcutTarget [256]uint16
	shortcutCount  int

	// suppressedSource marks physically held keys whose down was suppressed but
	// the active remap was reset by releasing a modifier; swallow until key up.
	suppressedSource [256]bool

	modsSuspended  bool
	activeMods     Modifiers
	suspendedRaw   [8]uint16
	suspendedCount int
}

// NewEngine creates an engine with the compiled rules.
func NewEngine(rules *Compiled) *Engine {
	if rules == nil {
		rules = Compile(nil)
	}
	return &Engine{rules: rules}
}

// SetRawModifierDown seeds modifier state (used when the hook starts while a modifier is held).
func (e *Engine) SetRawModifierDown(vk uint16, down bool) {
	if vk >= 256 || modifierBit(vk) == 0 {
		return
	}
	e.modsDownRaw[vk] = down
}

func (e *Engine) heldModifiers() Modifiers {
	var mods Modifiers
	for raw := 0; raw < 256; raw++ {
		if e.modsDownRaw[raw] {
			mods |= modifierBit(uint16(raw))
		}
	}
	return mods
}

// Process handles one physical key event and returns whether to suppress it
// along with synthetic events to inject.
func (e *Engine) Process(ev KeyEvent) Result {
	var res Result
	if ev.Injected || ev.VK >= 256 {
		return res
	}
	vk := ev.VK

	wasDown := e.physKeys[vk]
	if ev.Down {
		if wasDown {
			ev.Repeat = true
		}
		e.physKeys[vk] = true
		if modifierBit(vk) != 0 {
			e.modsDownRaw[vk] = true
		}
	} else {
		e.physKeys[vk] = false
		if modifierBit(vk) != 0 {
			e.modsDownRaw[vk] = false
		}
	}

	// Single-key remaps take precedence, matching PowerToys Keyboard Manager.
	if target, ok := e.rules.singleTarget(vk); ok {
		if ev.Down {
			e.singleActive[vk] = true
			e.singleTarget[vk] = target
			res.add(target, true)
		} else {
			if e.singleActive[vk] {
				res.add(e.singleTarget[vk], false)
				e.singleActive[vk] = false
				e.singleTarget[vk] = 0
			}
		}
		res.Suppress = true
		return res
	}

	// Modifier keys.
	if mod := modifierBit(vk); mod != 0 {
		if ev.Down {
			if e.modsSuspended && e.activeMods&mod != 0 {
				res.Suppress = true
			}
			return res
		}
		if e.modsSuspended && e.activeMods&mod != 0 {
			e.releaseActiveShortcuts(&res, true)
			res.Suppress = true
			return res
		}
		return res
	}

	// Active shortcut action key (including auto-repeat / release).
	if e.shortcutActive[vk] {
		res.Suppress = true
		if ev.Down {
			res.add(e.shortcutTarget[vk], true)
			return res
		}
		res.add(e.shortcutTarget[vk], false)
		e.shortcutActive[vk] = false
		e.shortcutTarget[vk] = 0
		e.shortcutCount--
		if e.shortcutCount == 0 && e.modsSuspended {
			e.restoreSuspended(&res)
		}
		return res
	}
	if e.suppressedSource[vk] {
		res.Suppress = true
		if !ev.Down {
			e.suppressedSource[vk] = false
		}
		return res
	}

	// Trigger a shortcut remap only on a fresh physical key down.
	if ev.Down && !ev.Repeat {
		mods := e.heldModifiers()
		if rule, ok := e.rules.shortcutFor(vk, mods); ok {
			if !e.modsSuspended {
				e.suspendModifiers(rule.Mods, &res)
			}
			e.shortcutActive[vk] = true
			e.shortcutTarget[vk] = rule.Target
			e.shortcutCount++
			res.add(rule.Target, true)
			res.Suppress = true
			return res
		}
	}
	return res
}

func (e *Engine) suspendModifiers(mods Modifiers, res *Result) {
	res.addDummy()
	e.suspendedCount = 0
	for raw := 0; raw < 256; raw++ {
		if !e.modsDownRaw[raw] {
			continue
		}
		if modifierBit(uint16(raw))&mods == 0 {
			continue
		}
		if e.suspendedCount < len(e.suspendedRaw) {
			e.suspendedRaw[e.suspendedCount] = uint16(raw)
			e.suspendedCount++
		}
		res.add(uint16(raw), false)
	}
	e.modsSuspended = true
	e.activeMods = mods
}

func (e *Engine) restoreSuspended(res *Result) {
	for i := 0; i < e.suspendedCount; i++ {
		raw := e.suspendedRaw[i]
		if raw < 256 && e.modsDownRaw[raw] {
			res.add(raw, true)
		}
	}
	res.addDummy()
	e.clearSuspended()
}

func (e *Engine) releaseActiveShortcuts(res *Result, suppressHeldSources bool) {
	for src := 0; src < 256; src++ {
		if !e.shortcutActive[src] {
			continue
		}
		res.add(e.shortcutTarget[src], false)
		e.shortcutActive[src] = false
		e.shortcutTarget[src] = 0
		if suppressHeldSources && e.physKeys[src] {
			e.suppressedSource[src] = true
		}
	}
	e.shortcutCount = 0
	for i := 0; i < e.suspendedCount; i++ {
		raw := e.suspendedRaw[i]
		if raw < 256 && e.modsDownRaw[raw] {
			res.add(raw, true)
		}
	}
	res.addDummy()
	e.clearSuspended()
}

func (e *Engine) clearSuspended() {
	e.suspendedCount = 0
	e.modsSuspended = false
	e.activeMods = 0
}

// Reset releases any active remapped keys and restores suspended modifiers.
// The engine state is cleared afterwards; use it before reloading rules or shutting down.
func (e *Engine) Reset() Result {
	var res Result
	for src := 0; src < 256; src++ {
		if e.singleActive[src] {
			res.add(e.singleTarget[src], false)
			e.singleActive[src] = false
			e.singleTarget[src] = 0
		}
		if e.shortcutActive[src] {
			res.add(e.shortcutTarget[src], false)
			e.shortcutActive[src] = false
			e.shortcutTarget[src] = 0
		}
		e.suppressedSource[src] = false
	}
	e.shortcutCount = 0
	if e.modsSuspended {
		for i := 0; i < e.suspendedCount; i++ {
			raw := e.suspendedRaw[i]
			if raw < 256 && e.modsDownRaw[raw] {
				res.add(raw, true)
			}
		}
		res.addDummy()
	}
	e.clearSuspended()
	e.physKeys = [256]bool{}
	e.modsDownRaw = [256]bool{}
	return res
}
