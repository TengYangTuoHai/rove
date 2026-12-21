package ui

import (
	"testing"

	myui "github.com/egoist/mygo/ui"

	"rove/internal/herdr"
)

func TestShortcutTitlesNameParameterizedActions(t *testing.T) {
	app := NewApp(nil, ThemeByName("graphite"))
	app.setLanguage("en")
	for _, tc := range []struct{ action, want string }{
		{"tab.select:3", "Switch to tab 3"},
		{"space.select:10", "Switch to space 10"},
		{"layout.toggle:sidebar", "Toggle sidebar"},
		{"app.palette", "Command palette"},
		{"pane.split:right", "Split right"},
		{"something.unknown", "something.unknown"},
	} {
		if got := app.shortcutName(tc.action); got != tc.want {
			t.Errorf("shortcutName(%q) = %q, want %q", tc.action, got, tc.want)
		}
	}
	app.setLanguage("ja")
	for _, tc := range []struct{ action, want string }{
		{"tab.select:3", "タブ 3 に切り替え"},
		{"space.select:2", "スペース 2 に切り替え"},
		{"layout.toggle:sidebar", "サイドバーを切り替え"},
		{"app.palette", "コマンドパレット"},
	} {
		if got := app.shortcutName(tc.action); got != tc.want {
			t.Errorf("Japanese shortcutName(%q) = %q, want %q", tc.action, got, tc.want)
		}
	}
}

func TestHelpOverlayShowsReadableShortcutNames(t *testing.T) {
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	app.setLanguage("en")
	app.OpenOverlay("help")
	tt := myui.NewTester(app.View, 1280, 820)
	tt.Frame()
	for _, want := range []string{"Switch to tab 1", "Switch to space 1", "Toggle sidebar", "Command palette", "Split right"} {
		if !tt.HasText(want) {
			t.Errorf("help overlay is missing %q", want)
		}
	}
	for _, raw := range []string{"tab.select:1", "space.select:1", "layout.toggle:sidebar", "app.palette"} {
		if tt.HasText(raw) {
			t.Errorf("help overlay shows raw action id %q", raw)
		}
	}
}

func TestKeyboardSettingsShowsReadableShortcutNames(t *testing.T) {
	isolateShortcutSettings(t)
	RegisterFonts()
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	app.setLanguage("en")
	app.Run("app.settings:keys")
	tt := myui.NewTester(app.View, 1280, 820)
	tt.Frame()
	for _, want := range []string{"Switch to tab 1", "Switch to space 1", "Toggle sidebar", "Command palette", "Split right"} {
		if !tt.HasText(want) {
			t.Errorf("keyboard settings is missing %q", want)
		}
	}
	for _, raw := range []string{"tab.select:1", "space.select:1", "layout.toggle:sidebar", "app.palette"} {
		if tt.HasText(raw) {
			t.Errorf("keyboard settings shows raw action id %q", raw)
		}
	}
	app.setLanguage("ja")
	tt.Frame()
	if !tt.HasText("タブ 1 に切り替え") {
		t.Fatal("keyboard settings did not localize parameterized titles")
	}
}

func TestPaletteOffersWorkingLayoutCommand(t *testing.T) {
	app := NewApp(nil, ThemeByName("graphite"))
	app.setLanguage("en")
	found := false
	for _, item := range app.paletteItems() {
		if item.ID == "layout.switch" {
			t.Fatal("palette offers the unimplemented layout.switch command")
		}
		if item.ID == "layout.toggle:sidebar" {
			found = true
			if item.Title != "Toggle sidebar" {
				t.Errorf("toggle sidebar title = %q", item.Title)
			}
		}
	}
	if !found {
		t.Fatal("palette has no toggle sidebar command")
	}
}
