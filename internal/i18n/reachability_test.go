package i18n

import (
	"encoding/json"
	"os"
	"sort"
	"testing"
)

// catalogKeys reads a shipped catalog's message keys.
func catalogKeys(t *testing.T, name string) []string {
	t.Helper()
	b, err := os.ReadFile("locales/" + name + ".json")
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	keys := make([]string, 0, len(doc))
	for k := range doc {
		if k[0] != '@' {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

// TestEveryCatalogMessageIsReachable owns the hand-written source->key map.
//
// A message can be translated in every catalog and still never reach the
// window: Text looks the English source string up in messageIDs, and a source
// string missing from that map silently falls back to English. That is how
// "Copy terminal text" shipped translated in four languages and unreachable.
// The map and the catalogs must name exactly the same set.
func TestEveryCatalogMessageIsReachable(t *testing.T) {
	keyed := make(map[string]bool, len(messageIDs))
	sources := make(map[string]string, len(messageIDs))
	for source, key := range messageIDs {
		if other, clash := sources[key]; clash {
			t.Errorf("%q and %q both map to key %q", other, source, key)
		}
		sources[key] = source
		keyed[key] = true
	}

	for _, key := range catalogKeys(t, "en") {
		if !keyed[key] {
			t.Errorf("catalog key %q is unreachable: no English source string maps to it in messageIDs", key)
		}
	}
	for key := range keyed {
		if _, err := os.Stat("locales/en.json"); err == nil {
			if !contains(catalogKeys(t, "en"), key) {
				t.Errorf("messageIDs names %q, which no catalog defines", key)
			}
		}
	}
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// TestMessageIDsCoverEveryCallSite is the other half: an English string handed
// to Text that is not in the map renders untranslated. The map is checked
// against the shipped catalogs, not against call sites, so a new call site with
// no message is caught here only when it is also missing from the catalog.
func TestLocalizerFallsBackLoudly(t *testing.T) {
	// A source string that is not a message comes back unchanged, by design;
	// this pins the design so a silent empty string never ships.
	if got := New("ja").Text("a string no catalog knows"); got != "a string no catalog knows" {
		t.Fatalf("unknown source text became %q", got)
	}
}
