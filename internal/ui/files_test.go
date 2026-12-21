package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	myui "github.com/egoist/mygo/ui"

	"rove/internal/herdr"
)

func TestFilesListingMatchesRemoteAndHidesDotfiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"b.txt", "A.txt", ".hidden", ".gitignore"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	localEntries, err := readDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var local []string
	for _, e := range localEntries {
		local = append(local, e.Name())
	}
	want := []string{"src", ".gitignore", "A.txt", "b.txt"}
	if strings.Join(local, ",") != strings.Join(want, ",") {
		t.Fatalf("local listing = %v, want %v", local, want)
	}
	remote := parseRemoteEntries("f\tb.txt\nf\tA.txt\nd\tsrc\nf\t.hidden\nf\t.gitignore\n")
	var remoteNames []string
	for _, e := range remote {
		remoteNames = append(remoteNames, e.Name)
	}
	if strings.Join(remoteNames, ",") != strings.Join(want, ",") {
		t.Fatalf("remote listing = %v, want %v", remoteNames, want)
	}
	if !remote[0].Dir {
		t.Fatal("remote listing did not put folders first")
	}
}

// waitFilePreview waits for an asynchronous preview read to finish.
func waitFilePreview(t *testing.T, app *App, rel string) filesPanel {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		app.fsMu.Lock()
		st := app.files
		st.Content = append([]string(nil), app.files.Content...)
		loading := app.files.Loading
		app.fsMu.Unlock()
		if st.File == rel && !loading {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatalf("preview of %q did not finish: %+v", rel, st)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestOpenFileShowsReadErrorAndClearsIt(t *testing.T) {
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	root := t.TempDir()
	app.openFile(root, "", "missing.txt")
	st := waitFilePreview(t, app, "missing.txt")
	if st.Err == "" || len(st.Content) != 1 || st.Content[0] != st.Err {
		t.Fatalf("failed preview = %+v, want the error shown in the preview", st)
	}
	if err := os.WriteFile(filepath.Join(root, "ok.txt"), []byte("one\ntwo"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.openFile(root, "", "ok.txt")
	st = waitFilePreview(t, app, "ok.txt")
	if st.Err != "" || strings.Join(st.Content, "|") != "one|two" {
		t.Fatalf("successful preview = %+v", st)
	}
}

func TestLocalPreviewIsBoundedAndKeepsValidUTF8(t *testing.T) {
	root := t.TempDir()
	big := filepath.Join(root, "big.txt")
	// A multi-byte rune straddles the byte limit, and there are far more than
	// the line limit; the preview must be bounded, labelled, and valid UTF-8.
	var b strings.Builder
	line := strings.Repeat("x", 99) + "\n"
	for b.Len() < previewMaxBytes+5000 {
		b.WriteString(line)
	}
	text := b.String()
	text = text[:previewMaxBytes-1] + "é" + text[previewMaxBytes+1:]
	if err := os.WriteFile(big, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	lines, errText := readLocalPreview(big, func(s string, _ ...any) string { return s })
	if errText != "" {
		t.Fatal(errText)
	}
	if len(lines) > previewMaxLines+1 {
		t.Fatalf("preview has %d lines, want at most %d plus a truncation note", len(lines), previewMaxLines)
	}
	if lines[len(lines)-1] != "… (file truncated)" {
		t.Fatalf("truncated preview does not say so: last line %q", lines[len(lines)-1])
	}
	if !utf8.ValidString(strings.Join(lines, "\n")) {
		t.Fatal("truncated preview cut a UTF-8 character")
	}

	bin := filepath.Join(root, "image.bin")
	if err := os.WriteFile(bin, []byte("abc\x00def"), 0o644); err != nil {
		t.Fatal(err)
	}
	lines, errText = readLocalPreview(bin, func(s string, _ ...any) string { return s })
	if errText != "" || len(lines) != 1 || lines[0] != "Binary file · no text preview" {
		t.Fatalf("binary preview = %q, %q", lines, errText)
	}
}

func TestParseChangesReadsSpacesAndRenames(t *testing.T) {
	statusOut := " M a b.txt\x00R  new.txt\x00old.txt\x00?? untracked file.txt\x00"
	numstatOut := "1\t0\ta b.txt\x000\t0\t\x00old.txt\x00new.txt\x00"
	files := parseChanges(statusOut, numstatOut)
	if len(files) != 3 {
		t.Fatalf("files = %+v, want 3", files)
	}
	if files[0].Status != "M" || files[0].Path != "a b.txt" || files[0].Add != 1 || files[0].Del != 0 {
		t.Errorf("modified file = %+v", files[0])
	}
	if files[1].Status != "R" || files[1].Path != "new.txt" {
		t.Errorf("renamed file = %+v", files[1])
	}
	if files[2].Status != "?" || files[2].Path != "untracked file.txt" {
		t.Errorf("untracked file = %+v", files[2])
	}
	if got := parseNumstat("12\t3\tfile.go\x004\t-\timage.png\x00"); got["file.go"] != [2]int{12, 3} || got["image.png"] != [2]int{4, 0} {
		t.Errorf("numstat = %+v", got)
	}
}

type panelRootBackend struct {
	*herdr.Session
	root string
}

func (b *panelRootBackend) FocusedPane() herdr.PaneInfo {
	return herdr.PaneInfo{Cwd: b.root}
}

// TestChangesPanelLoadsStatusOffTheFrame checks the panel's asynchronous path
// against a real temporary repository: the first frame starts the read, and a
// later frame shows the changed file with its line counts.
func TestChangesPanelLoadsStatusOffTheFrame(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=rove", "GIT_AUTHOR_EMAIL=rove@example.com",
			"GIT_COMMITTER_NAME=rove", "GIT_COMMITTER_EMAIL=rove@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	runGit("init", "-q")
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "a.txt")
	runGit("commit", "-qm", "initial")
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("one\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	RegisterFonts()
	app := NewApp(nil, ThemeByName("graphite"))
	app.S = &panelRootBackend{Session: &herdr.Session{}, root: root}
	app.setLanguage("en")
	app.OpenPanel("changes")
	tt := myui.NewTester(app.View, 1280, 820)
	deadline := time.Now().Add(3 * time.Second)
	for {
		tt.Frame()
		app.fsMu.Lock()
		if len(app.changes.Files) > 0 && !app.changes.Loading {
			first := app.changes.Files[0]
			app.fsMu.Unlock()
			if first.Path != "a.txt" || first.Status != "M" || first.Add != 1 || first.Del != 0 {
				t.Fatalf("change = %+v, want a.txt M +1 -0", first)
			}
			break
		}
		app.fsMu.Unlock()
		if time.Now().After(deadline) {
			t.Fatal("changes panel never loaded the repository status")
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if !tt.HasText("a.txt") {
		t.Fatalf("changed file is not drawn: %v", tt.Texts())
	}
}
