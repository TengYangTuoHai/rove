//go:build unix

package diag

import (
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestSIGUSR1WritesTheDump(t *testing.T) {
	path := filepath.Join(t.TempDir(), "goroutines.txt")
	Install(path)
	defer signal.Reset(syscall.SIGUSR1)

	if err := syscall.Kill(os.Getpid(), syscall.SIGUSR1); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(path); err == nil && strings.Contains(string(data), "\ngoroutine ") {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%s holds no dump after SIGUSR1", path)
}
