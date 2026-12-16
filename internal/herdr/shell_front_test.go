package herdr

import "testing"

func TestShellInFront(t *testing.T) {
	root := 100
	for _, tc := range []struct {
		name string
		term *Terminal
		want bool
	}{
		{"root shell", &Terminal{Pid: &root, Foreground: &Foreground{Pid: 100, Name: "zsh", Argv: []string{"/bin/zsh", "-l"}}}, true},
		{"no foreground yet", &Terminal{Pid: &root}, false},
		{"unknown root", &Terminal{Foreground: &Foreground{Pid: 100, Name: "zsh", Argv: []string{"zsh"}}}, false},
		{"program", &Terminal{Pid: &root, Foreground: &Foreground{Pid: 101, Name: "claude", Argv: []string{"claude"}}}, false},
		{"nested shell", &Terminal{Pid: &root, Foreground: &Foreground{Pid: 101, Name: "bash", Argv: []string{"bash"}}}, false},
		{"shell command", &Terminal{Pid: &root, Foreground: &Foreground{Pid: 100, Name: "bash", Argv: []string{"bash", "-c", "sleep 1"}}}, false},
		{"nil", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.term.ShellInFront(); got != tc.want {
				t.Fatalf("ShellInFront = %v, want %v", got, tc.want)
			}
		})
	}
}
