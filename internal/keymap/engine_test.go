package keymap

import (
	"reflect"
	"testing"
)

func outputsOf(res Result) []OutputEvent {
	return append([]OutputEvent(nil), res.Outputs[:res.OutputCount]...)
}

func ev(vk uint16, down bool) KeyEvent {
	return KeyEvent{VK: vk, Down: down}
}

func TestSingleKeyRemapCapsToEsc(t *testing.T) {
	e := NewEngine(defaultCompiled())

	res := e.Process(ev(vkCapsLock, true))
	if !res.Suppress || !reflect.DeepEqual(outputsOf(res), []OutputEvent{{VK: vkEsc, Down: true}}) {
		t.Fatalf("caps down = suppress=%v outputs=%v", res.Suppress, outputsOf(res))
	}
	// Auto-repeat down.
	res = e.Process(ev(vkCapsLock, true))
	if !res.Suppress || !reflect.DeepEqual(outputsOf(res), []OutputEvent{{VK: vkEsc, Down: true}}) {
		t.Fatalf("caps repeat = suppress=%v outputs=%v", res.Suppress, outputsOf(res))
	}
	res = e.Process(ev(vkCapsLock, false))
	if !res.Suppress || !reflect.DeepEqual(outputsOf(res), []OutputEvent{{VK: vkEsc, Down: false}}) {
		t.Fatalf("caps up = suppress=%v outputs=%v", res.Suppress, outputsOf(res))
	}

	// Unmapped key passes through untouched.
	res = e.Process(ev('A', true))
	if res.Suppress || res.OutputCount != 0 {
		t.Fatalf("unmapped A = suppress=%v outputs=%v", res.Suppress, outputsOf(res))
	}
}

func TestAltHJKLPlainArrowSemantics(t *testing.T) {
	e := NewEngine(defaultCompiled())

	// Physical Alt down is forwarded normally.
	res := e.Process(ev(vkLMenu, true))
	if res.Suppress || res.OutputCount != 0 {
		t.Fatalf("Alt down = suppress=%v outputs=%v", res.Suppress, outputsOf(res))
	}

	// Alt+H: dummy event, release Alt, inject plain Left down.
	res = e.Process(ev('H', true))
	wantDown := []OutputEvent{
		{VK: DummyVK, Down: true},
		{VK: DummyVK, Down: false},
		{VK: vkLMenu, Down: false},
		{VK: vkLeft, Down: true},
	}
	if !res.Suppress || !reflect.DeepEqual(outputsOf(res), wantDown) {
		t.Fatalf("Alt+H down = suppress=%v outputs=%v, want %v", res.Suppress, outputsOf(res), wantDown)
	}

	// Key repeat while held re-sends the target down without re-suspending.
	res = e.Process(ev('H', true))
	if !res.Suppress || !reflect.DeepEqual(outputsOf(res), []OutputEvent{{VK: vkLeft, Down: true}}) {
		t.Fatalf("Alt+H repeat = suppress=%v outputs=%v", res.Suppress, outputsOf(res))
	}

	// Releasing H releases Left then restores physical Alt with a trailing dummy.
	res = e.Process(ev('H', false))
	wantUp := []OutputEvent{
		{VK: vkLeft, Down: false},
		{VK: vkLMenu, Down: true},
		{VK: DummyVK, Down: true},
		{VK: DummyVK, Down: false},
	}
	if !res.Suppress || !reflect.DeepEqual(outputsOf(res), wantUp) {
		t.Fatalf("Alt+H up = suppress=%v outputs=%v, want %v", res.Suppress, outputsOf(res), wantUp)
	}

	// Physical Alt up then passes through to release the restored logical Alt.
	res = e.Process(ev(vkLMenu, false))
	if res.Suppress || res.OutputCount != 0 {
		t.Fatalf("Alt up = suppress=%v outputs=%v", res.Suppress, outputsOf(res))
	}

	// Alt tap without chord passes through both ways.
	e2 := NewEngine(defaultCompiled())
	if res := e2.Process(ev(vkLMenu, true)); res.Suppress || res.OutputCount != 0 {
		t.Fatalf("Alt tap down = %+v", res)
	}
	if res := e2.Process(ev(vkLMenu, false)); res.Suppress || res.OutputCount != 0 {
		t.Fatalf("Alt tap up = %+v", res)
	}
}

func TestAltHJKLMultipleFallbackAndExtraKeys(t *testing.T) {
	e := NewEngine(defaultCompiled())
	e.Process(ev(vkLMenu, true))
	e.Process(ev('H', true))

	// J pressed while H still held keeps Alt suspended and emits Down.
	res := e.Process(ev('J', true))
	if !res.Suppress || !reflect.DeepEqual(outputsOf(res), []OutputEvent{{VK: vkDown, Down: true}}) {
		t.Fatalf("Alt+J while H held = suppress=%v outputs=%v", res.Suppress, outputsOf(res))
	}

	// Other keys pressed during the chord pass through normally.
	res = e.Process(ev('X', true))
	if res.Suppress || res.OutputCount != 0 {
		t.Fatalf("X during chord = suppress=%v outputs=%v", res.Suppress, outputsOf(res))
	}
	res = e.Process(ev('X', false))
	if res.Suppress || res.OutputCount != 0 {
		t.Fatalf("X up during chord = suppress=%v outputs=%v", res.Suppress, outputsOf(res))
	}

	// H up releases Left but keeps Alt suspended because J is still active.
	res = e.Process(ev('H', false))
	if !res.Suppress || !reflect.DeepEqual(outputsOf(res), []OutputEvent{{VK: vkLeft, Down: false}}) {
		t.Fatalf("H up with J held = suppress=%v outputs=%v", res.Suppress, outputsOf(res))
	}

	// J up releases Down and restores Alt.
	res = e.Process(ev('J', false))
	want := []OutputEvent{
		{VK: vkDown, Down: false},
		{VK: vkLMenu, Down: true},
		{VK: DummyVK, Down: true},
		{VK: DummyVK, Down: false},
	}
	if !res.Suppress || !reflect.DeepEqual(outputsOf(res), want) {
		t.Fatalf("J up = suppress=%v outputs=%v, want %v", res.Suppress, outputsOf(res), want)
	}
}

func TestAltReleasedBeforeActionKey(t *testing.T) {
	e := NewEngine(defaultCompiled())
	e.Process(ev(vkLMenu, true))
	e.Process(ev('H', true))

	// Physical Alt released while H is still held: release Left, swallow Alt up,
	// and suppress H repeats/up until it is physically released.
	res := e.Process(ev(vkLMenu, false))
	want := []OutputEvent{
		{VK: vkLeft, Down: false},
		{VK: DummyVK, Down: true},
		{VK: DummyVK, Down: false},
	}
	if !res.Suppress || !reflect.DeepEqual(outputsOf(res), want) {
		t.Fatalf("Alt up during chord = suppress=%v outputs=%v, want %v", res.Suppress, outputsOf(res), want)
	}

	res = e.Process(ev('H', true)) // repeat
	if !res.Suppress || res.OutputCount != 0 {
		t.Fatalf("H repeat after Alt up = suppress=%v outputs=%v", res.Suppress, outputsOf(res))
	}
	res = e.Process(ev('H', false))
	if !res.Suppress || res.OutputCount != 0 {
		t.Fatalf("H up after Alt up = suppress=%v outputs=%v", res.Suppress, outputsOf(res))
	}

	// New chord after releasing everything works again.
	e.Process(ev(vkLMenu, true))
	res = e.Process(ev('L', true))
	if !res.Suppress || len(outputsOf(res)) != 4 || outputsOf(res)[3] != (OutputEvent{VK: vkRight, Down: true}) {
		t.Fatalf("second chord = suppress=%v outputs=%v", res.Suppress, outputsOf(res))
	}
}

func TestExactModifierMatchingAndInjectedIgnored(t *testing.T) {
	e := NewEngine(defaultCompiled())

	// Injected events are ignored completely.
	res := e.Process(KeyEvent{VK: 'H', Down: true, Injected: true})
	if res.Suppress || res.OutputCount != 0 {
		t.Fatalf("injected event processed: suppress=%v outputs=%v", res.Suppress, outputsOf(res))
	}

	// Ctrl+Alt+H does not match the exact Alt+H rule.
	e.Process(ev(vkLMenu, true))
	e.Process(ev(vkLCtrl, true))
	res = e.Process(ev('H', true))
	if res.Suppress || res.OutputCount != 0 {
		t.Fatalf("Ctrl+Alt+H should pass through: suppress=%v outputs=%v", res.Suppress, outputsOf(res))
	}
	res = e.Process(ev('H', false))
	if res.Suppress || res.OutputCount != 0 {
		t.Fatalf("Ctrl+Alt+H up should pass through: suppress=%v outputs=%v", res.Suppress, outputsOf(res))
	}

	// Ctrl up, then plain Alt+H works.
	e.Process(ev(vkLCtrl, false))
	res = e.Process(ev('K', true))
	if !res.Suppress || len(outputsOf(res)) != 4 || outputsOf(res)[3] != (OutputEvent{VK: vkUp, Down: true}) {
		t.Fatalf("Alt+K after Ctrl release = suppress=%v outputs=%v", res.Suppress, outputsOf(res))
	}
}

func TestResetReleasesActiveState(t *testing.T) {
	e := NewEngine(defaultCompiled())
	e.Process(ev(vkLMenu, true))
	e.Process(ev('H', true))
	e.Process(ev('J', true))

	res := e.Reset()
	wantPrefix := []OutputEvent{
		{VK: vkLeft, Down: false},
		{VK: vkDown, Down: false},
		{VK: vkLMenu, Down: true},
		{VK: DummyVK, Down: true},
		{VK: DummyVK, Down: false},
	}
	if !reflect.DeepEqual(outputsOf(res), wantPrefix) {
		t.Fatalf("Reset outputs = %v, want %v", outputsOf(res), wantPrefix)
	}
	if res.Suppress {
		t.Fatalf("Reset should not suppress any physical event")
	}
	// State is clean afterwards; a fresh Alt+H triggers again.
	e.Process(ev(vkLMenu, true))
	res = e.Process(ev('H', true))
	if !res.Suppress || len(outputsOf(res)) != 4 || outputsOf(res)[3] != (OutputEvent{VK: vkLeft, Down: true}) {
		t.Fatalf("chord after Reset = suppress=%v outputs=%v", res.Suppress, outputsOf(res))
	}
}
