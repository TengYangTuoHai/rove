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
	"regexp"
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

// keyFromLabel turns a README shortcut cell such as `Cmd+Shift+P` into the
// name keys.json uses: `cmd-shift-p`.
func keyFromLabel(label string) string {
	return strings.ToLower(strings.ReplaceAll(label, "+", "-"))
}

// TestReadmeShortcutsMatchShippedBindings owns the shortcut table: a table row
// that names a key the shipped bindings do not have is a lie a reader cannot
// detect. Both platforms are checked.
func TestReadmeShortcutsMatchShippedBindings(t *testing.T) {
	readme := repoFile(t, "README.md")
	rows := 0
	for _, line := range strings.Split(readme, "\n") {
		cells := tableCells(line)
		if len(cells) != 3 {
			continue
		}
		mac, linux := codeSpan(cells[1]), codeSpan(cells[2])
		if !strings.HasPrefix(mac, "Cmd") || !strings.HasPrefix(linux, "Ctrl") {
			continue
		}
		rows++
		for file, key := range map[string]string{
			"internal/assets/files/keys.macos.json": keyFromLabel(mac),
			"internal/assets/files/keys.json":       keyFromLabel(linux),
		} {
			if !hasBinding(t, file, key) {
				t.Errorf("%s documents %q as %q, but %s has no binding for %q",
					cells[0], mac, cells[2], file, key)
			}
		}
	}
	if rows < 5 {
		t.Fatalf("parsed only %d shortcut rows from README.md; the table or its shape changed", rows)
	}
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

// TestSpecPortMapPathsExist owns the spec's port map: every path it names must
// exist, and every source file in the tree must be named by it. That turns a
// hand-written mapping into a checked inventory.
func TestSpecPortMapPathsExist(t *testing.T) {
	spec := repoFile(t, "docs/herdr-ui-spec.md")
	named := map[string]bool{}
	for _, line := range strings.Split(spec, "\n") {
		cells := tableCells(line)
		if len(cells) != 2 || !strings.Contains(cells[0], ".rs") && !strings.Contains(cells[0], ".json") {
			continue
		}
		for _, tok := range backticked(cells[1]) {
			if strings.Contains(tok, "/") || strings.HasSuffix(tok, ".go") {
				named[tok] = true
				for _, p := range strings.Split(tok, " + ") {
					p = strings.TrimSpace(p)
					p = strings.SplitN(p, " (", 2)[0]
					if p == "" || strings.HasPrefix(p, "MyGo") {
						continue
					}
					if _, err := os.Stat(p); err != nil {
						t.Errorf("port map names %q, which does not exist", p)
					}
				}
			}
		}
	}
	if len(named) < 8 {
		t.Fatalf("port map parsed %d paths; the table changed shape", len(named))
	}
}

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

// portedProbes maps a feature the spec calls unported to the file that would
// exist if it were. A claim that outlives its feature is the failure this test
// exists to catch: a reader who trusts it duplicates work or skips code.
var portedProbes = map[string][]string{
	"peek":       {"internal/ui/peek.go"},
	"worktrees":  {"internal/ui/worktree.go", "internal/herdr/worktree.go"},
	"floating":   {"internal/ui/floating.go"},
	"telemetry":  {"internal/telemetry"},
	"mod engine": {"internal/mods"},
}

func TestSpecNotPortedIsTrue(t *testing.T) {
	spec := repoFile(t, "docs/herdr-ui-spec.md")
	line := ""
	inside := false
	for _, l := range strings.Split(spec, "\n") {
		if strings.HasPrefix(l, "#") {
			inside = strings.Contains(strings.ToLower(l), "not ported")
			continue
		}
		if inside && strings.TrimSpace(l) != "" {
			line += " " + l
		}
	}
	if line == "" {
		t.Fatal("the spec no longer says what is not ported; drop this test or restore the claim")
	}
	for feature, probes := range portedProbes {
		if !strings.Contains(strings.ToLower(line), feature) {
			continue
		}
		for _, p := range probes {
			if _, err := os.Stat(p); err == nil {
				t.Errorf("the spec says %q is not ported, but %s exists; delete the claim", feature, p)
			}
		}
	}
}

// TestBundledCoreVersionMatchesSpec keeps the version a reader sees in the spec
// equal to the version the build pins.
func TestBundledCoreVersionMatchesSpec(t *testing.T) {
	var release struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal([]byte(repoFile(t, "cmd/prepare-hc/release.json")), &release); err != nil {
		t.Fatalf("release.json: %v", err)
	}
	spec := repoFile(t, "docs/herdr-ui-spec.md")
	m := regexp.MustCompile(`bundles herdr-core (\d+\.\d+\.\d+)`).FindStringSubmatch(spec)
	if m == nil {
		t.Fatal("the spec no longer names the bundled core version")
	}
	if m[1] != release.Version {
		t.Errorf("the spec bundles herdr-core %s, release.json pins %s", m[1], release.Version)
	}
}

// localizedRenames is the closed list of inline code the Chinese README may
// translate. Anything else that differs is drift.
var localizedRenames = map[string]string{
	"<log dir>/goroutines.txt": "<日志目录>/goroutines.txt",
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
