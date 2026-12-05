// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"strings"
	"testing"
)

// Pressing a key on the on-screen keyboard must not move the page.
//
// The keyboard sits below the terminal, so an operator using it has usually
// scrolled down to reach it. Two things then have to hold, or the keyboard
// walks off the screen under their finger:
//
//   - A key press must not take focus off the field being typed into. The
//     focus lock refuses the pointer default for exactly this reason, and
//     refusing it on pointerdown alone is not enough: a browser that fires the
//     compatibility mousedown anyway moves focus to the button regardless.
//   - When focus does have to be put back — a control the lock does not cover,
//     a browser that ignored both refusals — putting it back must not scroll.
//     focus() scrolls its target into view by default, and the target is a
//     field in the terminal above, so the keyboard goes off the bottom of the
//     display.
//
// Shift is where this was noticed and where it hurts most, because it is the
// one key that changes nothing on the screen: the scroll buys the operator
// nothing and costs them the keyboard they were halfway through using.
//
// Asserted against the source because the behaviour is one option on one call.
// Nothing fails when it is dropped, and the next person to notice is an
// operator on a small display.
func TestTerminalFocusRestoreDoesNotScrollThePage(t *testing.T) {
	keyboard := staticSource(t, "keyboard.js")

	if !strings.Contains(keyboard, "preventScroll: true") {
		t.Error("keyboard.js restores terminal focus with a plain focus(), which scrolls the field into view and takes the on-screen keyboard off the display")
	}

	// The two ways focus comes back to the terminal after the operator has
	// touched something else. Both are bookkeeping, and neither is a request
	// to go anywhere.
	for _, call := range []string{
		"focusQuietly(target)",
		"focusQuietly(shell)",
	} {
		if !strings.Contains(keyboard, call) {
			t.Errorf("keyboard.js does not use %s; that focus restore will scroll the page away from whatever the operator was looking at", call)
		}
	}
}

// The focus lock has to refuse the pointer default on both events.
//
// preventDefault on pointerdown asks the browser not to fire the compatibility
// mouse events that would move focus. Where that is honoured, mousedown never
// arrives and the second listener costs nothing. Where it is not, mousedown is
// the guard that still works — and without it a keypad button takes focus, the
// field loses it, and the click handler has to drag focus back across the page.
func TestTerminalFocusLockRefusesMouseDownAsWellAsPointerDown(t *testing.T) {
	keyboard := staticSource(t, "keyboard.js")

	lock := keyboard[strings.Index(keyboard, "function installTerminalFocusLock"):]
	if lock == keyboard {
		t.Fatal("keyboard.js has no installTerminalFocusLock; this test is pinned to the wrong thing")
	}
	end := strings.Index(lock, "\n  function findInputAtCursor")
	if end > 0 {
		lock = lock[:end]
	}

	for _, event := range []string{`"pointerdown"`, `"mousedown"`} {
		if !strings.Contains(lock, event) {
			t.Errorf("installTerminalFocusLock does not listen for %s; a keypad press can take focus off the field the operator is typing into", event)
		}
	}
}

// Tapping an on-screen key must not raise the phone's own keyboard.
//
// The terminal's fields are real text inputs, and the terminal puts the caret
// back in one after every key press and every screen refresh. On a touch
// device a focus() on a text input is what opens the software keyboard, so an
// operator working the on-screen keypad or the quick-key bar — precisely so
// they would not need the device's keyboard — had it cover the terminal on
// every press. inputmode="none" keeps the focus, the caret and the key routing
// and withholds only the keyboard; the guard applies it to focus the terminal
// places itself and takes it off again when a finger lands on the field.
//
// Asserted against the source for the usual reason: nothing fails when it is
// dropped, and the next person to notice is holding a tablet.
func TestScriptedFocusDoesNotRaiseTheSoftwareKeyboard(t *testing.T) {
	keyboard := staticSource(t, "keyboard.js")

	start := strings.Index(keyboard, "function installSoftKeyboardGuard")
	if start < 0 {
		t.Fatal("keyboard.js has no installSoftKeyboardGuard; refocusing the terminal after an on-screen key opens the device keyboard")
	}
	guard := keyboard[start:]
	if end := strings.Index(guard, "\n  }\n"); end > 0 {
		guard = guard[:end]
	}

	for _, want := range []string{
		`(pointer: coarse)`, // only touch devices; a desktop keeps its inputs as rendered
		`"pointerdown"`,     // a finger on a field is the operator asking for the keyboard
		`"focusin"`,         // everything else that lands focus in a field is the terminal's own
		`"none"`,
	} {
		if !strings.Contains(guard, want) {
			t.Errorf("installSoftKeyboardGuard does not contain %s", want)
		}
	}

	// A field suppressed on an earlier visit must give the keyboard back when
	// focus reaches it while the operator is typing — Tab onto it, say — or the
	// keyboard closes under them. That is a restore on the focusin path as well
	// as on the tap path: the helper, plus a call from each.
	if n := strings.Count(guard, "restoreInputMode("); n < 3 {
		t.Errorf("installSoftKeyboardGuard restores a suppressed field's input mode in %d place(s); both the tap path and the keyboard-allowed focus path need it", n-1)
	}

	if !strings.Contains(keyboard, "installSoftKeyboardGuard();") {
		t.Error("keyboard.js defines installSoftKeyboardGuard but never calls it")
	}
}
