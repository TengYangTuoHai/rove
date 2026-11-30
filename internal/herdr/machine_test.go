package herdr

import (
	"encoding/json"
	"strings"
	"testing"
)

func machineNames(s *Session) string {
	var out []string
	for _, m := range s.Machines() {
		out = append(out, m.Name)
	}
	return strings.Join(out, ",")
}

func TestMachinesFollowDraggedOrder(t *testing.T) {
	s := &Session{
		machines:     []*Machine{{Name: "alpha"}, {Name: "beta"}, {Name: "gamma"}},
		machineOrder: []string{"gamma", "alpha"},
	}
	// gamma was dragged first; beta was never dragged and stays last.
	if got := machineNames(s); got != "gamma,alpha,beta" {
		t.Fatalf("dragged order: %q", got)
	}
}

func TestMoveMachine(t *testing.T) {
	t.Setenv("ROVE_HOME", t.TempDir())
	s := &Session{machines: []*Machine{{Name: "alpha"}, {Name: "beta"}, {Name: "gamma"}}}
	s.LoadView()
	s.MoveMachine("gamma", 1)
	if got := machineNames(s); got != "gamma,alpha,beta" {
		t.Fatalf("moved to the top: %q", got)
	}
	s.MoveMachine("gamma", 3)
	if got := machineNames(s); got != "alpha,beta,gamma" {
		t.Fatalf("moved to the end: %q", got)
	}
	// The order is kept for the next run, in view.json.
	s.MoveMachine("beta", 1)
	next := &Session{machines: []*Machine{{Name: "alpha"}, {Name: "beta"}, {Name: "gamma"}}}
	next.LoadView()
	if got := machineNames(next); got != "beta,alpha,gamma" {
		t.Fatalf("kept order: %q", got)
	}
}

func boolPtr(v bool) *bool    { return &v }
func strPtr(v string) *string { return &v }

func TestMachineLogoutWarning(t *testing.T) {
	for _, tc := range []struct {
		name    string
		keeps   *bool
		user    *string
		stops   bool
		command string
	}{
		{"older core says nothing", nil, nil, false, "sudo loginctl enable-linger -- <user>"},
		{"linger on", boolPtr(true), strPtr("deploy"), false, "sudo loginctl enable-linger -- deploy"},
		{"linger off", boolPtr(false), strPtr("deploy"), true, "sudo loginctl enable-linger -- deploy"},
		{"linger off without an account", boolPtr(false), nil, true, "sudo loginctl enable-linger -- <user>"},
		{"account needs quoting", boolPtr(false), strPtr("dev ops"), true, "sudo loginctl enable-linger -- 'dev ops'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &Machine{KeepsRunningAfterLogout: tc.keeps, LogoutLingerUser: tc.user}
			if got := m.StopsAtLogout(); got != tc.stops {
				t.Errorf("StopsAtLogout()=%t, want %t", got, tc.stops)
			}
			if got := m.LingerCommand(); got != tc.command {
				t.Errorf("LingerCommand()=%q, want %q", got, tc.command)
			}
		})
	}
	var nilMachine *Machine
	if nilMachine.StopsAtLogout() {
		t.Error("a missing machine stops at logout")
	}
}

func TestMachineListReadsLogoutState(t *testing.T) {
	raw := []byte(`{"machines":[{"name":"cloud","target":"vps","id":"x","host":"vps","version":"0.1.22","state":"connected","keeps_running_after_logout":false,"logout_linger_user":"deploy"}]}`)
	var res struct {
		Machines []*Machine `json:"machines"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Machines) != 1 || !res.Machines[0].StopsAtLogout() {
		t.Fatalf("machine.list logout state was not read: %+v", res.Machines)
	}
	if got := res.Machines[0].LingerCommand(); got != "sudo loginctl enable-linger -- deploy" {
		t.Fatalf("command = %q", got)
	}
}
