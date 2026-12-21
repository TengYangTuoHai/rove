package ui

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"rove/internal/gitcmd"
	"rove/internal/herdr"
)

const (
	// previewMaxBytes and previewMaxLines bound a file preview, so opening a
	// large file or log never reads more than a small slice into memory.
	previewMaxBytes = 400_000
	previewMaxLines = 4000
)

// filesPanel is the Files panel's state: the folder it shows, the folders
// opened in its tree, and the file it previews.
type filesPanel struct {
	Root    string
	Open    map[string]bool
	File    string
	Content []string
	Err     string
	Loading bool
	Loaded  time.Time
}

// changesPanel is the Changes panel's state: git's status and an open diff.
type changesPanel struct {
	Root         string
	On           string
	Files        []changeFile
	Open         string
	Lines        []string
	Loaded       time.Time
	Loading      bool // git status/numstat is being read
	LoadingDiff  bool // the open file's diff is being read
	Committing   bool
	ClearMessage bool // a commit finished; the box clears on the UI thread
}

type changeFile struct {
	Status string
	Path   string
	Add    int
	Del    int
}

// panelRoot is the folder the panels show: the focused pane's.
func (a *App) panelRoot() string {
	dir := a.S.FocusedPane().Cwd
	if dir == "" {
		if sp, _ := a.S.Active(); sp != nil {
			dir = sp.Folder
		}
	}
	if dir == "" {
		if on := a.panelMachine(); on != "" {
			return a.S.MachineHome(on)
		}
		dir = homeDir()
	}
	return dir
}

// panelMachine is the machine the panels would read: "" here.
func (a *App) panelMachine() string {
	if sp, _ := a.S.Active(); sp != nil {
		return herdr.SpaceMachine(sp)
	}
	return ""
}

// OpenPanel shows Files or Changes beside the panes.
func (a *App) OpenPanel(id string) {
	if a.panel == id {
		a.panel = ""
		a.Repaint()
		return
	}
	a.panel = id
	a.Repaint()
}

// panelView draws one side panel: its id's view.
func (a *App) panelView(c *ui.Context, id string) {
	switch id {
	case "files":
		a.filesPanelView(c)
	case "changes":
		a.changesPanelView(c)
	}
}

// panelHeader is the bar at the top of a side panel.
func (a *App) panelHeader(c *ui.Context, title, detail string, extra func()) {
	t := a.T
	ui.Column(c).Height(42).FillWidth().Children(func() {
		row := ui.Row(c).Grow(1).FillWidth().PaddingX(14).Gap(8).AlignItems(ui.Center)
		row.Children(func() {
			ui.Text(c, title).FontSize(a.fontSize(13)).FontWeight(600).TextColor(t.Foreground)
			if extra != nil {
				extra()
			}
			ui.Spacer(c)
			if detail != "" {
				ui.Text(c, detail).FontSize(a.fontSize(12)).TextColor(t.Dim).MaxWidth(190).Ellipsis("…").TextAlign(ui.End)
			}
		})
		ui.Box(c).Height(1).FillWidth().Background(t.Border)
	})
}

// filesPanelView is the folder tree and the file preview.
func (a *App) filesPanelView(c *ui.Context) {
	t := a.T
	root := a.panelRoot()
	a.fsMu.Lock()
	if a.files.Root != root {
		a.filesToken++
		a.files = filesPanel{Root: root, Open: map[string]bool{}}
	}
	file, content, loading := a.files.File, append([]string(nil), a.files.Content...), a.files.Loading
	a.fsMu.Unlock()
	if root == "" {
		ui.Column(c).Fill().Background(t.Background).Radius(10).Border(1, t.Border).Clip().Children(func() {
			a.panelHeader(c, a.tr("Files"), "", nil)
			ui.Text(c, a.tr("Reading the machine's home…")).FontSize(a.fontSize(12)).TextColor(t.Dim).Padding(8)
		})
		return
	}
	ui.Column(c).Fill().Background(t.Background).Radius(10).Border(1, t.Border).Clip().Children(func() {
		detail := root
		if file != "" {
			detail = file
		}
		a.panelHeader(c, a.tr("Files"), detail, func() {
			if file != "" {
				back := ui.Text(c, "←").FontSize(a.fontSize(14)).TextColor(t.Muted)
				if back.Clicked() {
					a.closeFilePreview()
				}
			}
		})
		if file != "" {
			ui.ScrollBoth(c).Grow(1).Padding(12).Children(func() {
				ui.Column(c).Children(func() {
					if loading {
						content = []string{a.tr("Loading…")}
					}
					for _, line := range content {
						ui.Text(c, line).Font("monospace").FontSize(a.fontSize(11.5)).TextColor(t.Foreground).NoWrap()
					}
				})
			})
			return
		}
		ui.Scroll(c).Grow(1).Padding(6).Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				a.fileRows(c, root, a.panelMachine(), "", 0)
			})
		})
	})
}

// closeFilePreview clears the shown file and ignores any read still in flight.
func (a *App) closeFilePreview() {
	a.fsMu.Lock()
	a.filesToken++
	a.files.File = ""
	a.files.Content = nil
	a.files.Err = ""
	a.files.Loading = false
	a.fsMu.Unlock()
}

// fileRows draws one folder's rows, and the open ones under them. on is the
// machine the folder is on ("" is this computer).
func (a *App) fileRows(c *ui.Context, root, on, prefix string, depth int) {
	t := a.T
	var entries []fsEntry
	dir := filepath.Join(root, prefix)
	if on == "" {
		list, err := readDir(dir)
		if err != nil {
			ui.Text(c, err.Error()).FontSize(a.fontSize(12)).TextColor(t.Dim).Padding(8)
			return
		}
		for _, e := range list {
			entries = append(entries, fsEntry{Name: e.Name(), Dir: e.IsDir()})
		}
	} else {
		state := a.remoteListing(on, dir)
		if state.Loading {
			ui.Text(c, a.tr("Loading…")).FontSize(a.fontSize(12)).TextColor(t.Dim).Padding(8)
			return
		}
		if state.Err != "" {
			ui.Text(c, state.Err).FontSize(a.fontSize(12)).TextColor(t.Dim).Padding(8).Wrap()
			return
		}
		entries = state.Entries
	}
	for _, e := range entries {
		name := e.Name
		rel := name
		if prefix != "" {
			rel = prefix + "/" + name
		}
		row := ui.Row(c).Height(28).FillWidth().Padding(0, 8, 0, float32(8+depth*18)).Gap(7).Radius(7).AlignItems(ui.Center)
		if row.Hovered() {
			row.Background(t.Hover)
		}
		row.Cursor(ui.CursorPointer)
		row.Children(func() {
			if e.Dir {
				if a.files.Open[rel] {
					a.icon(c, "chevron-down", 12, t.Dim)
				} else {
					a.icon(c, "chevron-right", 12, t.Dim)
				}
			} else {
				ui.Box(c).Width(12)
			}
			if e.Dir {
				a.icon(c, "folder", 14, t.Muted)
			} else {
				a.icon(c, "file", 14, t.Muted)
			}
			ui.Text(c, name).FontSize(a.fontSize(13)).TextColor(t.Foreground).Grow(1).Ellipsis("…")
		})
		if row.Clicked() {
			if e.Dir {
				a.files.Open[rel] = !a.files.Open[rel]
			} else {
				a.openFile(root, on, rel)
			}
		}
		if e.Dir && a.files.Open[rel] {
			a.fileRows(c, root, on, rel, depth+1)
		}
	}
}

// openFile starts reading a file for the preview, here or on its machine.
// The read happens off the UI thread; a newer selection supersedes it.
func (a *App) openFile(root, on, rel string) {
	path := filepath.Join(root, rel)
	a.fsMu.Lock()
	a.filesToken++
	token := a.filesToken
	a.files.File = rel
	a.files.Content = nil
	a.files.Err = ""
	a.files.Loading = true
	a.fsMu.Unlock()
	a.Repaint()
	go func() {
		var lines []string
		var errText string
		if on != "" {
			lines, errText = a.readRemoteFile(on, path)
		} else {
			lines, errText = readLocalPreview(path, a.tr)
		}
		a.fsMu.Lock()
		if a.filesToken != token {
			a.fsMu.Unlock()
			return
		}
		a.files.Loading = false
		if errText != "" {
			a.files.Err = errText
			a.files.Content = []string{errText}
		} else {
			a.files.Content = lines
		}
		a.fsMu.Unlock()
		a.Repaint()
	}()
}

// readLocalPreview reads a bounded slice of a local file and turns it into
// preview lines. It never loads more than previewMaxBytes+1 bytes, so a huge
// file or a device is not read into memory just to show its start.
func readLocalPreview(path string, tr func(string, ...any) string) (lines []string, errText string) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err.Error()
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, previewMaxBytes+1))
	if err != nil {
		return nil, err.Error()
	}
	truncated := len(data) > previewMaxBytes
	if truncated {
		data = data[:previewMaxBytes]
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return []string{tr("Binary file · no text preview")}, ""
	}
	if truncated {
		data = trimPartialRune(data)
	}
	return previewLines(string(data), truncated, tr), ""
}

// trimPartialRune drops an incomplete UTF-8 sequence at the end of a cut
// slice, so the last character does not turn into a replacement glyph.
func trimPartialRune(data []byte) []byte {
	for i := len(data) - 1; i >= 0 && i >= len(data)-utf8.UTFMax; i-- {
		if utf8.RuneStart(data[i]) {
			if !utf8.FullRune(data[i:]) {
				return data[:i]
			}
			break
		}
	}
	return data
}

// previewLines bounds and labels a preview's text.
func previewLines(text string, truncated bool, tr func(string, ...any) string) []string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) > previewMaxLines {
		lines = lines[:previewMaxLines]
		truncated = true
	}
	if truncated {
		lines = append(append([]string(nil), lines...), tr("… (file truncated)"))
	}
	return lines
}

// changesPanelView is git's status, the open diff, and the commit box.
func (a *App) changesPanelView(c *ui.Context) {
	t := a.T
	root := a.panelRoot()
	on := a.panelMachine()
	a.fsMu.Lock()
	if a.changes.ClearMessage {
		a.commitMessage = ""
		a.changes.ClearMessage = false
	}
	if a.changes.Root != root || a.changes.On != on {
		a.changesToken++
		a.diffToken++
		a.changes = changesPanel{Root: root, On: on}
	}
	st := a.changes
	st.Files = append([]changeFile(nil), a.changes.Files...)
	st.Lines = append([]string(nil), a.changes.Lines...)
	a.fsMu.Unlock()
	if !st.Loading && (st.Loaded.IsZero() || time.Since(st.Loaded) > 3*time.Second) {
		a.refreshChanges(on, root)
		st.Loading = true
	}
	ui.Column(c).Fill().Background(t.Background).Radius(10).Border(1, t.Border).Clip().Children(func() {
		add, del := 0, 0
		for _, f := range st.Files {
			add += f.Add
			del += f.Del
		}
		a.panelHeader(c, a.tr("Changes"), "", func() {
			ui.Box(c).PaddingX(5).Radius(4).Border(1, t.Border).Children(func() {
				ui.Text(c, a.tr("%d files", len(st.Files))).FontSize(a.fontSize(10)).TextColor(t.Muted)
			})
			ui.Spacer(c)
			if add > 0 {
				ui.Text(c, "+"+itoa(add)).FontSize(a.fontSize(11)).TextColor(t.Ansi[2])
			}
			if del > 0 {
				ui.Text(c, "−"+itoa(del)).FontSize(a.fontSize(11)).TextColor(t.Ansi[1])
			}
		})
		if len(st.Files) == 0 {
			ui.Box(c).Padding(8).Children(func() {
				text := a.tr("No uncommitted changes")
				if st.Loading {
					text = a.tr("Loading…")
				}
				ui.Text(c, text).FontSize(a.fontSize(13)).TextColor(t.Dim)
			})
		}
		ui.Column(c).Height(float32(minInt(200, maxInt(44, len(st.Files)*28+12)))).FillWidth().Children(func() {
			ui.Scroll(c).Grow(1).Padding(6).Children(func() {
				ui.Column(c).FillWidth().Children(func() {
					for _, f := range st.Files {
						row := ui.Row(c).Height(28).FillWidth().PaddingX(8).Gap(8).Radius(7).AlignItems(ui.Center)
						if st.Open == f.Path {
							row.Background(t.Selected)
						} else if row.Hovered() {
							row.Background(t.Hover)
						}
						row.Cursor(ui.CursorPointer)
						row.Children(func() {
							color := t.Blocked
							switch f.Status {
							case "A", "U":
								color = t.Ansi[2]
							case "D":
								color = t.Ansi[1]
							}
							ui.Text(c, f.Status).FontSize(a.fontSize(11)).TextColor(color).Width(14)
							dir, name := filepath.Split(f.Path)
							ui.Row(c).Grow(1).Children(func() {
								if dir != "" {
									ui.Text(c, dir).FontSize(a.fontSize(13)).TextColor(t.Dim).Ellipsis("…")
								}
								ui.Text(c, name).FontSize(a.fontSize(13)).TextColor(t.Foreground).MaxWidth(260).Ellipsis("…")
							})
							if f.Add > 0 {
								ui.Text(c, "+"+itoa(f.Add)).FontSize(a.fontSize(11)).TextColor(t.Ansi[2])
							}
							if f.Del > 0 {
								ui.Text(c, "−"+itoa(f.Del)).FontSize(a.fontSize(11)).TextColor(t.Ansi[1])
							}
						})
						if row.Clicked() {
							if st.Open == f.Path {
								a.closeChangeDiff()
							} else {
								a.openChangeDiff(on, root, f.Path)
							}
						}
					}
				})
			})
		})
		ui.Box(c).Height(1).FillWidth().Background(t.Border)
		ui.ScrollBoth(c).Grow(1).Font("monospace").Children(func() {
			ui.Column(c).Padding(6).Children(func() {
				lines := st.Lines
				if st.LoadingDiff {
					lines = []string{a.tr("Loading…")}
				}
				for _, line := range lines {
					row := ui.Row(c).Height(20).FillWidth().Gap(10)
					switch {
					case strings.HasPrefix(line, "+"):
						row.Background(Alpha(t.Ansi[2], 0.10))
					case strings.HasPrefix(line, "-"):
						row.Background(Alpha(t.Ansi[1], 0.10))
					case strings.HasPrefix(line, "@@"):
						row.Background(t.Raised)
					}
					row.Children(func() {
						ui.Text(c, line).Font("monospace").FontSize(a.fontSize(11)).TextColor(t.Foreground).NoWrap()
					})
				}
			})
		})
		ui.Row(c).Height(52).FillWidth().PaddingX(10).PaddingY(10).Gap(8).AlignItems(ui.Center).Children(func() {
			box := ui.Row(c).Height(32).Grow(1).PaddingX(10).Radius(8).Border(1, t.Border).AlignItems(ui.Center)
			box.Children(func() {
				input := ui.TextInputBase(c, &a.commitMessage).FontSize(a.fontSize(12)).TextColor(t.Foreground).Placeholder(a.tr("Commit message…"))
				if input.Submitted() {
					a.commit(on, root)
				}
			})
			enabled := strings.TrimSpace(a.commitMessage) != "" && len(st.Files) > 0 && !st.Committing
			btn := ui.Row(c).Height(32).PaddingX(14).Radius(8).AlignItems(ui.Center)
			if enabled {
				btn.Background(t.Solid)
			} else {
				btn.Background(t.Raised)
			}
			btn.Children(func() {
				color := t.Dim
				if enabled {
					color = t.SolidForeground
				}
				text := a.tr("Commit")
				if st.Committing {
					text = a.tr("Committing…")
				}
				ui.Text(c, text).FontSize(a.fontSize(12)).TextColor(color)
			})
			if enabled && btn.Clicked() {
				a.commit(on, root)
			}
		})
	})
}

// gitText runs one git command for a folder, here or on its machine.
func (a *App) gitText(on, root string, args ...string) (string, error) {
	if on == "" {
		out, err := gitcmd.Output(root, args...)
		return string(out), err
	}
	argv := append([]string{"git", "-C", root}, args...)
	res, err := a.S.Exec(on, "", argv, 20*time.Second)
	if err != nil {
		return "", err
	}
	if res.Code != nil && *res.Code != 0 {
		return res.Stdout, exec.ErrNotFound
	}
	return res.Stdout, nil
}

// refreshChanges reads git's status and numstat off the UI thread. One status
// call and one diff --numstat call replace a diff call per file.
func (a *App) refreshChanges(on, root string) {
	a.fsMu.Lock()
	if a.changes.Loading && a.changes.Root == root && a.changes.On == on {
		a.fsMu.Unlock()
		return
	}
	if a.changes.Root != root || a.changes.On != on {
		a.changesToken++
		a.diffToken++
		a.changes = changesPanel{Root: root, On: on}
	}
	token := a.changesToken
	a.changes.Loading = true
	a.changes.Loaded = time.Now()
	a.fsMu.Unlock()
	a.Repaint()
	go func() {
		files, err := a.readChanges(on, root)
		a.fsMu.Lock()
		if a.changesToken != token || a.changes.Root != root || a.changes.On != on {
			a.fsMu.Unlock()
			return
		}
		a.changes.Loading = false
		a.changes.Loaded = time.Now()
		if err != nil {
			a.changes.Files = nil
			a.changes.Open = ""
			a.changes.Lines = nil
			a.changes.LoadingDiff = false
		} else {
			a.changes.Files = files
			if a.changes.Open != "" && !hasChange(files, a.changes.Open) {
				a.changes.Open = ""
				a.changes.Lines = nil
				a.changes.LoadingDiff = false
			}
		}
		a.fsMu.Unlock()
		a.Repaint()
	}()
}

// readChanges runs git status and git diff --numstat for a folder.
func (a *App) readChanges(on, root string) ([]changeFile, error) {
	statusOut, err := a.gitText(on, root, "status", "--porcelain=v1", "-z")
	if err != nil {
		return nil, err
	}
	// A repository with no commits has no HEAD to diff against; its status
	// still lists the files, with zero line counts.
	diffOut, _ := a.gitText(on, root, "diff", "--numstat", "-z", "HEAD")
	return parseChanges(statusOut, diffOut), nil
}

// parseChanges joins git status --porcelain=v1 -z with git diff --numstat -z.
// NUL separators keep paths with spaces and non-ASCII names intact, and -z
// gives renamed paths in the order the parser expects.
func parseChanges(statusOut, numstatOut string) []changeFile {
	stats := parseNumstat(numstatOut)
	fields := strings.Split(statusOut, "\x00")
	var files []changeFile
	for i := 0; i < len(fields); i++ {
		entry := fields[i]
		if len(entry) < 4 {
			continue
		}
		x, y := entry[0], entry[1]
		code := statusCode(x, y)
		path := entry[3:]
		if x == 'R' || x == 'C' || y == 'R' || y == 'C' {
			// With -z a rename/copy is followed by its original path.
			if i+1 < len(fields) {
				i++
			}
		}
		if path == "" {
			continue
		}
		counts := stats[path]
		files = append(files, changeFile{Status: code, Path: path, Add: counts[0], Del: counts[1]})
	}
	return files
}

// statusCode picks the letter the Changes list shows for a porcelain status.
func statusCode(x, y byte) string {
	if x == '?' && y == '?' {
		return "?"
	}
	for _, c := range []byte{x, y} {
		if c != ' ' {
			return string(c)
		}
	}
	return "M"
}

// parseNumstat reads git diff --numstat -z into additions and deletions by
// new path.
func parseNumstat(out string) map[string][2]int {
	stats := map[string][2]int{}
	fields := strings.Split(out, "\x00")
	for i := 0; i < len(fields); i++ {
		rec := fields[i]
		if rec == "" {
			continue
		}
		parts := strings.SplitN(rec, "\t", 3)
		if len(parts) != 3 {
			continue
		}
		path := parts[2]
		if path == "" {
			// A rename leaves the path empty and follows with old then new.
			if i+2 >= len(fields) {
				continue
			}
			path = fields[i+2]
			i += 2
		}
		if path == "" {
			continue
		}
		stats[path] = [2]int{countField(parts[0]), countField(parts[1])}
	}
	return stats
}

// countField reads one numstat count, treating "-" (binary) as zero.
func countField(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func hasChange(files []changeFile, path string) bool {
	for _, f := range files {
		if f.Path == path {
			return true
		}
	}
	return false
}

// openChangeDiff reads one file's diff off the UI thread.
func (a *App) openChangeDiff(on, root, path string) {
	a.fsMu.Lock()
	if a.changes.Root != root || a.changes.On != on {
		a.fsMu.Unlock()
		return
	}
	a.diffToken++
	token := a.diffToken
	a.changes.Open = path
	a.changes.Lines = nil
	a.changes.LoadingDiff = true
	a.fsMu.Unlock()
	a.Repaint()
	go func() {
		out, err := a.gitText(on, root, "diff", "HEAD", "--no-ext-diff", "--no-textconv", "--no-color", "--", path)
		lines := parseDiffLines(out, err, a.tr)
		a.fsMu.Lock()
		if a.diffToken != token || a.changes.Open != path || a.changes.Root != root || a.changes.On != on {
			a.fsMu.Unlock()
			return
		}
		a.changes.Lines = lines
		a.changes.LoadingDiff = false
		a.fsMu.Unlock()
		a.Repaint()
	}()
}

// closeChangeDiff clears the shown diff and ignores a read in flight.
func (a *App) closeChangeDiff() {
	a.fsMu.Lock()
	a.diffToken++
	a.changes.Open = ""
	a.changes.Lines = nil
	a.changes.LoadingDiff = false
	a.fsMu.Unlock()
}

// parseDiffLines keeps the hunks of a unified diff, without its file header.
func parseDiffLines(out string, err error, tr func(string, ...any) string) []string {
	if err != nil || out == "" {
		return []string{tr("No text diff available")}
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "@@") {
			return lines[i:]
		}
	}
	return lines
}

// commit stages everything and commits with the message, off the UI thread.
func (a *App) commit(on, root string) {
	msg := strings.TrimSpace(a.commitMessage)
	if msg == "" {
		return
	}
	a.fsMu.Lock()
	if a.changes.Committing {
		a.fsMu.Unlock()
		return
	}
	a.changes.Committing = true
	token := a.changesToken
	a.fsMu.Unlock()
	a.Repaint()
	go func() {
		fail := func(err error) {
			a.fsMu.Lock()
			if a.changesToken == token {
				a.changes.Committing = false
			}
			a.fsMu.Unlock()
			a.toast(a.tr("Commit failed"), err.Error(), "error")
			a.Repaint()
		}
		if _, err := a.gitText(on, root, "add", "-A"); err != nil {
			fail(err)
			return
		}
		if _, err := a.gitText(on, root, "commit", "-m", msg); err != nil {
			fail(err)
			return
		}
		a.fsMu.Lock()
		if a.changesToken == token && a.changes.Root == root && a.changes.On == on {
			a.changes.Committing = false
			a.changes.ClearMessage = true
			a.changes.Loaded = time.Time{}
		}
		a.fsMu.Unlock()
		a.Repaint()
	}()
}

// panelWidth is the side panel's width.
const panelWidth = 368

var _ = herdr.ShortFolder
