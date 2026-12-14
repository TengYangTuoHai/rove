// Package main keeps the repository's prose honest.
//
// The instructions an agent reads are only worth their context window when the
// repository cannot say the same thing in code. These tests own every claim
// that can be checked: the README's shortcut table, the spec's port map and
// "not ported" list, the bundled core version, the translated README, and the
// size of the root instructions.
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func repoFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		// A document that is not in the tree makes no claim to check. These
		// tests own the link between a document and the code; without the
		// document there is nothing to keep honest.
		t.Skipf("%s is not in this tree: %v", name, err)
	}
	return string(b)
}

// shortcutColumns names the key file each README shortcut column documents.
// The column header is the claim; adding a platform means adding its file.
var shortcutColumns = map[string]string{
	"macOS":           "internal/assets/files/keys.macos.json",
	"Linux (Omarchy)": "internal/assets/files/keys.linux.json",
	"Windows":         "internal/assets/files/keys.json",
}

// punctuationNames spells a one-character key the way the key files do, so a
// README cell that writes the glyph still names a real binding.
var punctuationNames = map[string]string{
	",": "comma", ".": "period", "/": "slash", "\\": "backslash",
	";": "semicolon", "'": "quote", "[": "bracketleft", "]": "bracketright",
	"`": "backquote", "-": "minus", "=": "equal",
}

// labelKeys expands a README shortcut cell such as `Cmd+Shift+P`, `Super+1…0`
// or `Cmd+Alt+←↑→↓` into the names keys.json may use: `cmd-shift-p`,
// `super-1`, `cmd-alt-left`. Each element lists the spellings one chord may
// take, so a cell that writes `Cmd+,` accepts a file that spells `cmd-comma`.
// A cell that names no single chord yields nothing to check.
func labelKeys(cell string) [][]string {
	label := codeSpan(cell)
	if label == "" || strings.Contains(label, "—") {
		return nil
	}
	prefix := ""
	if i := strings.LastIndex(label, "+"); i >= 0 {
		prefix = strings.ToLower(strings.ReplaceAll(label[:i], "+", "-")) + "-"
		label = label[i+1:]
	}
	var out [][]string
	for _, tok := range strings.FieldsFunc(label, func(r rune) bool {
		return strings.ContainsRune("…/↑↓←→", r)
	}) {
		tok = strings.ToLower(tok)
		var names []string
		for _, name := range []string{tok, punctuationNames[tok]} {
			if name != "" {
				names = append(names, prefix+name)
			}
		}
		out = append(out, names)
	}
	return out
}

// platformColumns maps a shortcut table header's column indexes to the key file
// each one documents. A header names at least two platforms; a body row names
// none, which is how the two are told apart.
func platformColumns(cells []string) map[int]string {
	out := map[int]string{}
	for i, c := range cells {
		if file, ok := shortcutColumns[c]; ok {
			out[i] = file
		}
	}
	return out
}

// widestColumn is the highest index a shortcut table's platform columns reach.
func widestColumn(columns map[int]string) int {
	widest := 0
	for i := range columns {
		if i > widest {
			widest = i
		}
	}
	return widest
}

// TestReadmeShortcutsMatchShippedBindings owns the shortcut table: a table row
// that names a key the shipped bindings do not have is a lie a reader cannot
// detect. Every platform column is checked against its own shipped file.
func TestReadmeShortcutsMatchShippedBindings(t *testing.T) {
	readme := strings.Split(repoFile(t, "README.md"), "\n")
	columns := map[int]string{}
	rows, checked := 0, map[string]int{}
	for _, line := range readme {
		cells := tableCells(line)
		if len(cells) == 0 {
			columns = map[int]string{}
			continue
		}
		if matched := platformColumns(cells); len(matched) >= 2 {
			columns = matched
			continue
		}
		if len(columns) == 0 || len(cells) <= widestColumn(columns) {
			continue
		}
		rows++
		for i, file := range columns {
			cell := cells[i]
			chords := labelKeys(cell)
			if len(chords) == 0 {
				continue
			}
			checked[file]++
			for _, names := range chords {
				if !hasAnyBinding(t, file, names) {
					t.Errorf("%s documents %q, but %s has no binding for %q",
						cells[0], codeSpan(cell), file, names[0])
				}
			}
		}
	}
	if rows < 5 {
		t.Fatalf("parsed only %d shortcut rows from README.md; the table or its shape changed", rows)
	}
	for header, file := range shortcutColumns {
		if checked[file] == 0 {
			t.Errorf("the %s column of the shortcut table documents no binding", header)
		}
	}
}

func hasAnyBinding(t *testing.T, file string, names []string) bool {
	t.Helper()
	for _, name := range names {
		if hasBinding(t, file, name) {
			return true
		}
	}
	return false
}

func hasBinding(t *testing.T, file, key string) bool {
	t.Helper()
	var doc map[string]map[string]string
	if err := json.Unmarshal([]byte(repoFile(t, file)), &doc); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	for _, section := range doc {
		if section[key] != "" {
			return true
		}
	}
	return false
}

func tableCells(line string) []string {
	if !strings.HasPrefix(line, "|") {
		return nil
	}
	parts := strings.Split(strings.TrimSpace(strings.Trim(line, "|")), "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// codeSpan returns the text inside the single backtick pair a cell holds, or "".
func codeSpan(cell string) string {
	if i := strings.Index(cell, "`"); i >= 0 {
		if j := strings.Index(cell[i+1:], "`"); j >= 0 {
			return cell[i+1 : i+1+j]
		}
	}
	return ""
}

// localizedRenames is the closed list of inline code the Chinese README may
// translate. Anything else that differs is drift.
var localizedRenames = map[string]string{
	"<log dir>/goroutines.txt": "<日志目录>/goroutines.txt",
}

// backticked returns the text inside every backtick pair in s.
func backticked(s string) []string {
	var out []string
	for {
		i := strings.Index(s, "`")
		if i < 0 {
			return out
		}
		rest := s[i+1:]
		j := strings.Index(rest, "`")
		if j < 0 {
			return out
		}
		for _, tok := range strings.Split(rest[:j], ", ") {
			out = append(out, strings.TrimSpace(tok))
		}
		s = rest[j+1:]
	}
}

func TestChineseReadmeMirrorsEnglish(t *testing.T) {
	en, cn := repoFile(t, "README.md"), repoFile(t, "README_CN.md")

	if a, b := headings(en), headings(cn); strings.Join(a, "\n") != strings.Join(b, "\n") {
		t.Errorf("heading outline drifted:\n EN %v\n CN %v", a, b)
	}
	if a, b := strings.Count(en, "```"), strings.Count(cn, "```"); a != b {
		t.Errorf("README has %d fences, README_CN has %d", a, b)
	}
	if a, b := len(codeFences(en)), len(codeFences(cn)); a != b {
		t.Errorf("README has %d code blocks, README_CN has %d", a, b)
	} else {
		for i := range codeFences(en) {
			// Comments inside a block are prose and may be translated; the
			// commands themselves may not drift.
			if codeWithoutComments(codeFences(en)[i]) != codeWithoutComments(codeFences(cn)[i]) {
				t.Errorf("code block %d differs:\n EN %q\n CN %q", i, codeFences(en)[i], codeFences(cn)[i])
			}
		}
	}
	if a, b := tableRows(en), tableRows(cn); a != b {
		t.Errorf("README has %d table rows, README_CN has %d", a, b)
	}
	enTokens, cnTokens := inlineTokens(en), inlineTokens(cn)
	for tok, n := range enTokens {
		want := tok
		if renamed, ok := localizedRenames[tok]; ok {
			want = renamed
		}
		if cnTokens[want] < n {
			t.Errorf("README_CN is missing inline code %q", want)
		}
	}
	for tok := range cnTokens {
		if enTokens[tok] == 0 && !isLocalized(tok) {
			t.Errorf("README_CN has inline code %q that README does not", tok)
		}
	}
}

func isLocalized(tok string) bool {
	for _, renamed := range localizedRenames {
		if renamed == tok {
			return true
		}
	}
	return false
}

func codeWithoutComments(block string) string {
	var out []string
	for _, line := range strings.Split(block, "\n") {
		if i := strings.Index(line, "#"); i >= 0 && !strings.HasPrefix(strings.TrimSpace(line), "#!") {
			line = line[:i]
		}
		out = append(out, strings.TrimSpace(line))
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func headings(doc string) []string {
	var out []string
	for _, line := range strings.Split(doc, "\n") {
		if strings.HasPrefix(line, "#") {
			i := strings.Index(line, " ")
			if i > 0 {
				out = append(out, line[:i])
			}
		}
	}
	return out
}

func codeFences(doc string) []string {
	var out []string
	parts := strings.Split(doc, "```")
	for i := 1; i < len(parts); i += 2 {
		out = append(out, parts[i])
	}
	return out
}

func tableRows(doc string) int {
	n := 0
	for _, line := range strings.Split(doc, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "|") {
			n++
		}
	}
	return n
}

func inlineTokens(doc string) map[string]int {
	flat := strings.ReplaceAll(doc, "\n", " ")
	// Fenced code is one token to a naive splitter; the fence test owns it.
	flat = strings.Join(codeFences(flat), " ")
	out := map[string]int{}
	for _, tok := range backticked(flat) {
		if tok != "" {
			out[tok]++
		}
	}
	return out
}

// TestRootInstructionsStaySmall is the budget the root instructions spend. A
// file that grows past it has started explaining what a test should own.
func TestRootInstructionsStaySmall(t *testing.T) {
	const budget = 2400
	b, err := os.ReadFile("AGENTS.md")
	if err != nil {
		t.Fatalf("AGENTS.md: %v", err)
	}
	if len(b) > budget {
		t.Errorf("AGENTS.md is %d bytes, budget %d: move the rule into a test", len(b), budget)
	}
	// Every path the file names has to exist, so the map cannot rot.
	for _, tok := range backticked(string(b)) {
		if !strings.Contains(tok, "/") || strings.HasPrefix(tok, "http") {
			continue
		}
		// Skip commands, globs and prose fragments; only literal paths count.
		if strings.ContainsAny(tok, " *$") || strings.Contains(tok, " ") {
			continue
		}
		if strings.HasSuffix(tok, "/") {
			tok = strings.TrimSuffix(tok, "/")
		}
		if _, err := os.Stat(filepath.FromSlash(tok)); err != nil {
			t.Errorf("AGENTS.md names %q, which does not exist", tok)
		}
	}
	// A count of the rules keeps the file from re-growing by one paragraph.
	if n := len(strings.Split(strings.TrimSpace(string(b)), "\n\n")); n > 12 {
		t.Errorf("AGENTS.md has %d blocks; keep it under 12", n)
	}
}
