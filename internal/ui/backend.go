package ui

import (
	"time"

	"github.com/egoist/mygo/ui"

	"rove/internal/herdr"
)

// Backend is what the window needs from whatever runs its terminals: the
// sessions, the panes that show them, and the work it does on them. Rove's own
// view reads nothing else, so a second server behind this interface shows in
// the same window.
//
// herdr.Session is the implementation that speaks to herdr-core. A backend for
// another server implements the same methods and returns the same model, which
// is why the model types live in internal/herdr: they are the vocabulary, not
// one server's wire format.
type Backend interface {
	// The model as the window reads it.
	Places() []*herdr.Space
	Machines() []*herdr.Machine
	MachineNamed(name string) *herdr.Machine
	MachineHome(name string) string
	MachineReady(name string) bool
	Agents() []*herdr.Agent
	TakeAgentAlerts() []herdr.Agent
	Terminals() []*herdr.Terminal
	Terminal(addr string) *herdr.Terminal
	SpacePrograms() map[string]herdr.ProgramInfo
	GitOf(sp *herdr.Space) herdr.GitStat
	Branch() string
	LoadError() error

	// The screen: which space and tab shows, and the panes in it.
	Active() (*herdr.Space, *herdr.Tab)
	ActiveSpaceID() string
	Tabs() []*herdr.Tab
	Tree(tabID string) *herdr.Node
	Panes(tabID string) []herdr.PaneInfo
	FocusedPane() herdr.PaneInfo
	FocusedTerminal() string
	Zoomed() string
	PaneKeys() (visible, live map[string]bool)
	SpaceOf(tabID string) *herdr.Space
	SpaceName(sp *herdr.Space) string

	// Moving around.
	SetActive(spaceID string)
	SelectSpace(index int, id string)
	SelectTab(id string)
	NextSpace(delta int)
	NextTab(delta int)
	FocusPane(pane string)
	FocusTerminal(addr string) bool
	MoveSpace(id string, index int)
	MoveTab(id string, index int)
	MoveMachine(name string, index int)
	Go(direction string)
	ZoomPane(pane string)
	SetWeights(tabID string, weights map[string]float64) bool

	// Changing the layout.
	NewSpace(name, folder string, machine string, argv []string) (*herdr.Space, *herdr.Tab, error)
	NewTab(name, folder string, argv []string) (*herdr.Tab, error)
	RenameSpace(id, name string)
	RenameTab(id, name string)
	CloseSpace(id string)
	CloseTab(id string)
	ClosePane(pane string)
	ClosePaneIfTerminal(pane, expectedTerminal string) bool
	Split(direction string, argv []string) (*herdr.PaneInfo, error)
	Swap(direction string)
	RecoverPane(paneID, expectedTerminal string) (string, error)
	WriteDoc()

	// Machines.
	RefreshMachines()
	AddMachine(target, name string) error
	AddMachineInTerminal(target string) (string, error)
	RemoveMachine(name string) error
	ConnectMachine(name string) error
	Exec(on, cwd string, argv []string, timeout time.Duration) (herdr.ExecResult, error)

	// Terminals.
	Attach(addr string, cols, rows int, fg, bg, cursor ui.Color, cellW, cellH int) (*herdr.Attach, error)
	Put(terminal, name string, data []byte) (herdr.PutResult, error)
	// KeepTerminal gives a terminal that is already running a pane in the
	// shown tab, and names the pane it got.
	KeepTerminal(addr string) (string, error)

	// Close ends the connection to the server, leaving the programs it runs
	// running.
	Close()
}

// Undoer is a backend that can reopen what the person closed most recently.
// A server that keeps no undo history simply does not implement it.
type Undoer interface {
	UndoClose() (spaceID, tabID, paneID string, err error)
}

// ServerNamer is a backend that can name the server it talks to and where it
// was found, for the Terminal section of Settings.
type ServerNamer interface {
	ServerName() (name, detail string)
}
