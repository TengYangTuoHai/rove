package ui

import (
	"os"
	"sort"
	"strings"

	"rove/internal/gitcmd"
)

// visibleFileName reports whether a folder listing shows a name: dotfiles
// stay hidden except .gitignore, on this computer and on a remote machine.
func visibleFileName(name string) bool {
	return !strings.HasPrefix(name, ".") || name == ".gitignore"
}

// sortEntries orders a folder listing: folders first, then by name ignoring
// case, with byte order breaking ties.
func sortEntries(entries []os.DirEntry) {
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].IsDir() != entries[j].IsDir() {
			return entries[i].IsDir()
		}
		a, b := strings.ToLower(entries[i].Name()), strings.ToLower(entries[j].Name())
		if a != b {
			return a < b
		}
		return entries[i].Name() < entries[j].Name()
	})
}

// sortFSEntries is sortEntries for the remote listing's entries.
func sortFSEntries(entries []fsEntry) {
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].Dir != entries[j].Dir {
			return entries[i].Dir
		}
		a, b := strings.ToLower(entries[i].Name), strings.ToLower(entries[j].Name)
		if a != b {
			return a < b
		}
		return entries[i].Name < entries[j].Name
	})
}

// readDir lists a folder, folders first, without dotfiles.
func readDir(dir string) ([]os.DirEntry, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]os.DirEntry, 0, len(entries))
	for _, e := range entries {
		if visibleFileName(e.Name()) {
			out = append(out, e)
		}
	}
	sortEntries(out)
	return out, nil
}

// gitStatus lists what changed in a folder.
func gitStatus(dir string) ([]string, error) {
	out, err := gitcmd.Output(dir, "status", "--porcelain")
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines, nil
}
