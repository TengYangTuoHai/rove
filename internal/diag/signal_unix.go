//go:build unix

package diag

import (
	"log"
	"os"
	"os/signal"
	"syscall"
)

// Install writes Write(path) whenever the process takes SIGUSR1. Signals
// wake a goroutine of their own, so a window whose UI thread is stuck still
// answers: `kill -USR1 <pid>` then leaves the Go stacks a hang report
// cannot unwind.
func Install(path string) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGUSR1)
	go func() {
		for range ch {
			n, err := Write(path)
			if err != nil {
				log.Printf("diag: cannot write %s: %v", path, err)
				continue
			}
			log.Printf("diag: %s holds %d bytes of goroutine stacks", path, n)
		}
	}()
}
