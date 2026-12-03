//go:build !unix

package diag

// Install does nothing off Unix, which has no SIGUSR1 to answer.
func Install(string) {}
