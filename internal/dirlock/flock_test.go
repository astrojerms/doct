//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package dirlock

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLockRejectsReplacedDirectory(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "doct")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	writer, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()

	// Resume the writer only after the original directory has been retired
	// and another writer has locked its replacement.
	if err := os.Rename(dir, filepath.Join(root, "retired")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	replacement, err := Lock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer replacement.Close()
	if err := lockOpened(writer); err == nil {
		t.Fatal("accepted a lock on the retired directory for its replacement")
	}
}
