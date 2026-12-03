package main

import (
	"io/fs"
	"os"
	"testing"
)

// Go's embed silently drops some files (any directory holding a go.mod, for
// one), and render tests read fragments from disk, so only this catches a
// fragment that the shipped binary would not contain.
func TestEmbedHasEveryFragment(t *testing.T) {
	err := fs.WalkDir(os.DirFS("."), "fragments", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if _, err := fs.Stat(embedded, path); err != nil {
			t.Errorf("%s is not embedded", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
