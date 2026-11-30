package ui

import (
	"testing"

	myui "github.com/egoist/mygo/ui"
)

func TestMachineLogoutNoticeNamesTheMachineAndCommand(t *testing.T) {
	RegisterFonts()
	app := NewApp(nil, ThemeByName("graphite"))
	tt := myui.NewTester(func(c *myui.Context) {
		myui.Column(c).Width(560).Children(func() {
			app.machineLogoutNotice(c, "cloud", "sudo loginctl enable-linger -- deploy", false)
		})
	}, 600, 320)
	tt.Frame()
	for _, want := range []string{
		"Agents on cloud stop when you disconnect",
		"Run this on cloud once:",
		"sudo loginctl enable-linger -- deploy",
		"Copy",
	} {
		if !tt.HasText(want) {
			t.Errorf("the logout warning is missing %q", want)
		}
	}
}

func TestMachineSubtitleShowsTheCoreVersion(t *testing.T) {
	for _, tc := range []struct{ target, version, want string }{
		{"vps", "0.1.22", "vps · hc 0.1.22"},
		{"", "0.1.22", "hc 0.1.22"},
		{"vps", "", "vps"},
	} {
		if got := machineSubtitle(tc.target, tc.version); got != tc.want {
			t.Errorf("machineSubtitle(%q, %q) = %q, want %q", tc.target, tc.version, got, tc.want)
		}
	}
}
