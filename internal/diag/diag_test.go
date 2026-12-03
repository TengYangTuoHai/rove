package diag

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteRecordsEveryGoroutine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "logs", "goroutines.txt")
	n, err := Write(path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if n != len(data) {
		t.Fatalf("Write said %d bytes, the file holds %d", n, len(data))
	}
	dump := string(data)
	if !strings.Contains(dump, "pid ") || !strings.Contains(dump, " goroutines ") {
		t.Fatalf("no process header in the dump: %.200q", dump)
	}
	if strings.Count(dump, "\ngoroutine ") < 2 {
		t.Fatalf("the dump does not hold the stacks of all goroutines: %.400q", dump)
	}
}

func TestWriteReplacesThePreviousDump(t *testing.T) {
	path := filepath.Join(t.TempDir(), "goroutines.txt")
	if err := os.WriteFile(path, []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(string(data), "stale") {
		t.Fatal("the previous dump is still there")
	}
}
