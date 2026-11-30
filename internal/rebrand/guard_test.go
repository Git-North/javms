// Fails when an upstream merge brings in a new bare "javm" in text users can see. [Claude, 2026-11-30]
package main

import (
	"bytes"
	"path/filepath"
	"testing"
)

// If this fails, a covered file still says "javm". [Claude, 2026-11-30]
func TestTreeIsRenamed(t *testing.T) {
	covered := 0
	err := walk(filepath.Join("..", ".."), func(path string, src, renamed []byte) error {
		covered++
		if !bytes.Equal(src, renamed) {
			t.Errorf("%s still says javm; run: go run ./internal/rebrand", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Guards the guard: a wrong root or filter would otherwise pass with nothing checked.
	if covered < 100 {
		t.Fatalf("only %d files checked, want the whole tree", covered)
	}
}
