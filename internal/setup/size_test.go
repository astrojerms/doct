//go:build darwin || linux

package setup

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/boundfs"
	"golang.org/x/sys/unix"
)

func TestOversizedManagedSkill(t *testing.T) {
	dir := temp(t)
	expect(t, "install", dir, dir, "current", true)
	file, proof := dir+"/doct/SKILL.md", dir+"/doct/.doct-install"
	// A missing snapshot must not match a receipt for an actual empty file.
	must(t, os.Truncate(file, 0))
	must(t, os.WriteFile(proof, record(nil), 0600))
	expect(t, "status", dir, dir, "outdated", false)
	const size = 1<<20 + 1
	must(t, os.Truncate(file, size))
	expect(t, "status", dir, dir, "modified", false)
	for _, action := range []string{"install", "uninstall"} {
		if _, err := Run(action, dir); err == nil {
			t.Fatalf("%s accepted oversized edit", action)
		}
	}

	must(t, os.Chmod(file, 0666))
	reject(t, dir)
	info, err := os.Stat(file)
	must(t, err)
	if info.Size() != size || info.Mode() != 0666 {
		t.Fatalf("setup changed oversized edit: size %d, mode %o", info.Size(), info.Mode())
	}
	contents(t, proof, record(nil))
}

func TestReadPreservesMetadataFailure(t *testing.T) {
	root, err := boundfs.Open(temp(t))
	must(t, err)
	defer root.Close()
	// Force the entry lookup itself to fail, even when running as root.
	_, _, err = read(root, strings.Repeat("x", 4096), 1<<20)
	if !errors.Is(err, unix.ENAMETOOLONG) {
		t.Fatalf("metadata failure: got %v, want ENAMETOOLONG", err)
	}
}
