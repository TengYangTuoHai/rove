package ui

import (
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestParseBindingSuperIsPhysicalSuper(t *testing.T) {
	for _, tc := range []struct {
		binding string
		mods    ui.Modifiers
	}{
		{"super-d", ui.Super},
		{"super-shift-d", ui.Super | ui.Shift},
		{"ctrl-d", ui.Ctrl},
		{"cmd-d", ui.Cmd},
	} {
		t.Run(tc.binding, func(t *testing.T) {
			mods, key, ok := parseBinding(tc.binding)
			if !ok || mods != tc.mods || key != ui.KeyD {
				t.Fatalf("parseBinding(%q) = %v, %v, %v", tc.binding, mods, key, ok)
			}
		})
	}
}

func TestLinuxDefaultsUseDesktopSuperChords(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux default shortcuts")
	}
	isolateShortcutSettings(t)
	for action, want := range map[string]string{
		"space.select:1":  "super-1",
		"space.select:10": "super-0",
		"tab.new":         "super-t",
		"tab.close":       "super-w",
		"pane.go:left":    "super-left",
		"pane.swap:left":  "super-shift-left",
		"app.palette":     "super-shift-p",
		"app.help":        "super-k",
	} {
		if got := KeyFor(action); got != want {
			t.Errorf("%s = %q, want %q", action, got, want)
		}
	}
	for _, b := range Bindings() {
		if strings.HasPrefix(b.Keys, "alt-") {
			t.Errorf("legacy Alt binding %q still ships for %s", b.Keys, b.Action)
		}
	}
}

// TestLinuxPaneTerminalTurnsInputMethodsOff checks the workaround that keeps
// Super chords reaching the app while a terminal holds the keyboard: with GTK
// input methods on, Super+B would be committed as the text "b" before MyGo
// routes the window's shortcuts.
func TestLinuxPaneTerminalTurnsInputMethodsOff(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux default shortcuts")
	}
	isolateShortcutSettings(t)
	f := newPaneFocusTest(t)
	f.tt.Frame()
	active, noInputMethod := f.tt.TextInputActive()
	if !active || !noInputMethod {
		t.Fatalf("pane terminal text input active=%v noInputMethod=%v, want input methods off", active, noInputMethod)
	}
}

func TestLinuxDefaultBindingsParse(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux default shortcuts")
	}
	isolateShortcutSettings(t)
	for _, b := range Bindings() {
		if _, _, ok := parseBinding(b.Keys); !ok {
			t.Errorf("default %q for %s does not parse", b.Keys, b.Action)
		}
	}
}
