// Package diag leaves what a system stackshot cannot: the stacks of every
// goroutine, on demand, while the window is stuck.
package diag

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// Write replaces path with the stacks of every goroutine, after a header
// saying what the process was using at the time, and returns the bytes
// written. The file is replaced as a whole, so a dump is never half written.
func Write(path string) (int, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	exe, _ := os.Executable()
	header := fmt.Sprintf(
		"goroutine dump %s\npid %d exe %s\ngo %s GOMAXPROCS %d goroutines %d\nheap %.1f MiB sys %.1f MiB gc %d\n\n",
		time.Now().Format(time.RFC3339), os.Getpid(), exe, runtime.Version(),
		runtime.GOMAXPROCS(0), runtime.NumGoroutine(),
		float64(ms.HeapAlloc)/(1<<20), float64(ms.Sys)/(1<<20), ms.NumGC,
	)
	stacks := make([]byte, 64<<10)
	for {
		n := runtime.Stack(stacks, true)
		if n < len(stacks) {
			stacks = stacks[:n]
			break
		}
		stacks = make([]byte, 2*len(stacks))
	}
	f, err := os.CreateTemp(dir, ".goroutines-*")
	if err != nil {
		return 0, err
	}
	tmp := f.Name()
	written, err := fmt.Fprint(f, header)
	if err == nil {
		var n int
		n, err = f.Write(stacks)
		written += n
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return written, err
	}
	return written, nil
}
