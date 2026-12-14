package rex_test

import (
	"testing"

	"rove/internal/rex"
	"rove/internal/ui"
)

// TestBackendSatisfiesTheWindow checks at compile time that the Rex backend
// answers everything the window asks of a server.
func TestBackendSatisfiesTheWindow(t *testing.T) {
	var _ ui.Backend = (*rex.Backend)(nil)
}
