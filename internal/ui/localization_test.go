package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	myui "github.com/egoist/mygo/ui"

	"rove/internal/herdr"
	"rove/internal/i18n"
)

func TestLanguagePreferencePersistence(t *testing.T) {
	if got := defaultSettings().Language; got != "system" {
		t.Fatalf("default language=%q", got)
	}
	s := readSettings([]byte(`{"language":"ja"}`), defaultSettings())
	data, err := settingsJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	if got := readSettings(data, defaultSettings()).Language; got != "ja" {
		t.Fatalf("round trip=%q", got)
	}
	if got := readSettings([]byte(`{"language":"fr"}`), defaultSettings()).Language; got != "system" {
		t.Fatalf("invalid preference=%q", got)
	}
	if got := readSettings([]byte(`{"theme":"ink"}`), defaultSettings()).Language; got != "system" {
		t.Fatalf("legacy settings=%q", got)
	}
	t.Setenv("ROVE_HOME", t.TempDir())
	if err := os.WriteFile(ConfigPath(), data, 0600); err != nil {
		t.Fatal(err)
	}
	a := NewApp(nil, ThemeByName("graphite"))
	a.LoadSettings()
	if got := a.tr("Settings"); got != "設定" {
		t.Fatalf("loaded locale=%q", got)
	}
}

func TestSystemLanguageRestoresAfterOverride(t *testing.T) {
	a := NewApp(nil, ThemeByName("graphite"))
	a.systemLanguage = "ja"
	a.setLanguage("system")
	if got := a.tr("Settings"); got != "設定" {
		t.Fatal(got)
	}
	a.setLanguage("en")
	if got := a.tr("Settings"); got != "Settings" {
		t.Fatal(got)
	}
	a.setLanguage("system")
	if got := a.tr("Settings"); got != "設定" {
		t.Fatal(got)
	}
}

func TestLocalizationPreservesUserTitles(t *testing.T) {
	RegisterFonts()
	a := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	a.setLanguage("ja")
	agent := &herdr.Agent{Title: "Settings", Status: "blocked"}
	tt := myui.NewTester(func(c *myui.Context) { myui.Column(c).Width(268).Children(func() { a.agentRow(c, agent, "") }) }, 300, 100)
	tt.Frame()
	if !tt.HasText("Settings") || tt.HasText("設定") {
		t.Fatal("user-assigned agent title was translated")
	}
	if !tt.HasText("対応が必要") {
		t.Fatal("agent status was not localized")
	}
}

func TestLocalizedSearchKeepsActions(t *testing.T) {
	a := NewApp(nil, ThemeByName("graphite"))
	a.setLanguage("ja")
	found := false
	for _, item := range a.paletteItems() {
		if item.ID != "app.settings" {
			continue
		}
		found = true
		if item.Title != "設定" {
			t.Errorf("localized title=%q", item.Title)
		}
		// A person may still search an English word for it.
		if !strings.Contains(strings.ToLower(item.Keywords), "settings") {
			t.Errorf("english keywords lost: %q", item.Keywords)
		}
	}
	if !found {
		t.Error("no settings command in the palette")
	}
	for _, q := range []string{"言語", "language"} {
		a.settings.Search = q
		found := false
		for _, row := range a.settingsResults() {
			if row.Title == "言語" && row.Section == "look" {
				found = true
			}
		}
		if !found {
			t.Errorf("no language setting for %q", q)
		}
	}
}

func TestLanguageSwitchRendersImmediately(t *testing.T) {
	RegisterFonts()
	a := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	a.setLanguage("en")
	a.settingsPath = filepath.Join(t.TempDir(), "settings.json")
	a.OpenOverlay("settings")
	tt := myui.NewTester(a.View, 1280, 820)
	tt.Frame()
	if !tt.HasText("Language") {
		t.Fatal("language control missing")
	}
	tt.Click("日本語")
	tt.Frame()
	if !tt.HasText("設定") || !tt.HasText("言語") {
		t.Fatal("Japanese settings did not render")
	}
	if a.settings.Language != "ja" {
		t.Fatalf("language=%q", a.settings.Language)
	}
	data, err := os.ReadFile(a.settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := readSettings(data, defaultSettings()).Language; got != "ja" {
		t.Fatalf("saved language=%q", got)
	}
	tt.Click("中文")
	tt.Frame()
	if !tt.HasText("设置") || !tt.HasText("语言") {
		t.Fatal("Chinese settings did not render")
	}
	a.setLanguage("en")
	tt.Frame()
	if !tt.HasText("Settings") {
		t.Fatal("English did not return")
	}
}

// TestCommandPaletteSearchesLocalizedTitles types the Japanese title, which
// the palette matches without a translation of its own.
func TestCommandPaletteSearchesLocalizedTitles(t *testing.T) {
	RegisterFonts()
	a := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	a.setLanguage("ja")
	a.openPalette()
	tt := myui.NewTester(a.View, 900, 640)
	tt.SetFocused(true)
	tt.Frame()
	tt.Type("設定")
	tt.Frame()
	if !tt.HasText("設定") {
		t.Fatalf("no command for a localized query: %v", tt.Texts())
	}
}

func TestLocalizedScreens(t *testing.T) {
	RegisterFonts()
	for _, locale := range []string{"en", "zh", "ja"} {
		for _, surface := range []string{"main", "look", "terminal", "machines", "alerts", "palette", "welcome", "close"} {
			t.Run(locale+"/"+surface, func(t *testing.T) {
				a := NewApp(&herdr.Session{}, ThemeByName("graphite"))
				a.setLanguage(locale)
				switch surface {
				case "main":
				case "look", "terminal", "machines", "alerts":
					a.OpenOverlay("settings")
					a.settings.Section = surface
				case "close":
					a.closing = closeState{kind: "tab", names: []string{"user-program"}}
					a.closeAsk = true
				case "palette":
					a.openPalette()
				default:
					a.OpenOverlay(surface)
				}
				tt := myui.NewTester(a.View, 1280, 820)
				tt.Frame()
				if surface == "main" && !tt.HasText(a.tr("No spaces yet")) {
					t.Fatal("localized empty state missing")
				}
				if surface == "look" && !tt.HasText(a.tr("Language")) {
					t.Fatal("localized language control missing")
				}
				if dir := os.Getenv("LOCALIZATION_EVIDENCE"); dir != "" {
					if err := os.MkdirAll(dir, 0755); err != nil {
						t.Fatal(err)
					}
					saveThemeShot(t, tt, filepath.Join(dir, locale+"-"+surface+".png"))
				}
			})
		}
	}
}

func TestShortcutHintFormatsInEveryLanguage(t *testing.T) {
	for _, locale := range []string{"en", "zh", "zh-Hant", "ja"} {
		got := i18n.New(locale).Text("Press %s for a new space, or use the sidebar.", "Super+N")
		if !strings.Contains(got, "Super+N") || strings.Contains(got, "%!") {
			t.Errorf("%s: formatted hint = %q", locale, got)
		}
	}
}

func TestTraditionalChineseCanBeChosen(t *testing.T) {
	RegisterFonts()
	a := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	a.setLanguage("en")
	a.settingsPath = filepath.Join(t.TempDir(), "settings.json")
	a.OpenOverlay("settings")
	tt := myui.NewTester(a.View, 1280, 820)
	tt.Frame()
	if err := tt.Click("繁體中文"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.Language != "zh-Hant" {
		t.Fatalf("language = %q, want Traditional Chinese", a.settings.Language)
	}
	if !tt.HasText("設置") || !tt.HasText("語言") {
		t.Fatal("Traditional Chinese settings did not render")
	}
	data, err := os.ReadFile(a.settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := readSettings(data, defaultSettings()).Language; got != "zh-Hant" {
		t.Fatalf("saved language = %q", got)
	}
}

func TestEmptyWorkHintUsesTheCurrentShortcut(t *testing.T) {
	RegisterFonts()
	a := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	a.setLanguage("en")
	tt := myui.NewTester(a.View, 1280, 820)
	tt.Frame()
	want := a.tr("Press %s for a new space, or use the sidebar.", prettyKeys(KeyFor("space.new")))
	if !tt.HasText(want) {
		t.Fatalf("empty state does not show %q: %v", want, tt.Texts())
	}
}

func TestSettingsSearchHintMatchesFindShortcut(t *testing.T) {
	RegisterFonts()
	a := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	a.setLanguage("en")
	a.OpenOverlay("settings")
	tt := myui.NewTester(a.View, 1280, 820)
	tt.Frame()
	want := prettyKeys(KeyFor("terminal.find"))
	if want == "" {
		t.Fatal("no find shortcut is bound")
	}
	if !tt.HasText(want) {
		t.Fatalf("settings search hint does not show the find key %q", want)
	}
}
