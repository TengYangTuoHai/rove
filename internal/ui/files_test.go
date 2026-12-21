package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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

func TestOpenFileShowsReadErrorAndClearsIt(t *testing.T) {
	app := NewApp(&herdr.Session{}, ThemeByName("graphite"))
	root := t.TempDir()
	app.openFile(root, "", "missing.txt")
	if app.files.File != "missing.txt" || app.files.Err == "" || len(app.files.Content) != 1 || app.files.Content[0] != app.files.Err {
		t.Fatalf("failed preview = %+v, want the error shown in the preview", app.files)
	}
	if err := os.WriteFile(filepath.Join(root, "ok.txt"), []byte("one\ntwo"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.openFile(root, "", "ok.txt")
	if app.files.Err != "" || app.files.File != "ok.txt" || strings.Join(app.files.Content, "|") != "one|two" {
		t.Fatalf("successful preview = %+v", app.files)
	}
}
