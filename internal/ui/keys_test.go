package ui

import (
	"encoding/json"
	"io/fs"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"rove/internal/assets"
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

func TestParseBindingShiftedSymbols(t *testing.T) {
	for _, tc := range []struct {
		binding string
		mods    ui.Modifiers
		key     ui.Key
	}{
		{"cmd-+", ui.Cmd | ui.Shift, ui.KeyEqual},
		{"ctrl-+", ui.Ctrl | ui.Shift, ui.KeyEqual},
		{"ctrl-?", ui.Ctrl | ui.Shift, ui.KeySlash},
		{"ctrl-shift-?", ui.Ctrl | ui.Shift, ui.KeySlash},
		{"cmd-shift-=", ui.Cmd | ui.Shift, ui.KeyEqual},
	} {
		t.Run(tc.binding, func(t *testing.T) {
			mods, key, ok := parseBinding(tc.binding)
			if !ok || mods != tc.mods || key != tc.key {
				t.Fatalf("parseBinding(%q) = %v, %v, %v; want %v, %v, true", tc.binding, mods, key, ok, tc.mods, tc.key)
			}
		})
	}
}

func TestShippedBindingsParse(t *testing.T) {
	for _, file := range []string{"keys.macos.json", "keys.linux.json", "keys.json"} {
		data, err := fs.ReadFile(assets.Files, file)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]map[string]string
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		for section, entries := range doc {
			for key, action := range entries {
				if section == "terminal" {
					continue // terminal-owned keys are matched by the terminal
				}
				if _, _, ok := parseBinding(key); !ok {
					t.Errorf("%s: %s binding %q for %s does not parse", file, section, key, action)
				}
			}
		}
	}
}
