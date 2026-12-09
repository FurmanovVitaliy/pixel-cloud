package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Deleting an account removes the copies of its data the hub keeps, and only its own.
func TestDeleteSaves(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	for _, name := range []string{"user_7.100.tar.gz", "user_7.200.tar.gz", "user_70.100.tar.gz", "user_8.100.tar.gz"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	removed, err := deleteSaves(dir, 7)
	if err != nil || removed != 2 {
		t.Fatalf("deleteSaves = %d, %v; want 2 removed", removed, err)
	}

	left, _ := filepath.Glob(filepath.Join(dir, "*.tar.gz"))
	if len(left) != 2 {
		t.Fatalf("left %v; want user_70 and user_8 only", left)
	}
	// The hub keeps no later upload of the user.
	if _, err := os.Stat(filepath.Join(dir, "user_7.deleted")); err != nil {
		t.Fatalf("user_7 is not marked deleted: %v", err)
	}

	if _, err := deleteSaves(filepath.Join(dir, "missing"), 7); err == nil {
		t.Fatal("a missing directory is not the hub's saves directory")
	}
}
