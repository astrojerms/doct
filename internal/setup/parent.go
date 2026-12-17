//go:build darwin || linux

package setup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"syscall"

	"github.com/astrojerms/doct/internal/boundfs"
)

// Check each physical parent before creating anything beneath it. The chosen
// project and its group are trusted, but arbitrary local users must not be
// able to replace a path component. In a sticky shared directory they can
// still claim a missing name, so check its owner before descending.
func checkParents(dir string, create bool) error {
	base, err := boundfs.Open("/")
	if err != nil {
		return err
	}
	defer base.Close()
	shared := false
	end := -1
	for part := range strings.SplitSeq(dir, "/") {
		end += len(part) + 1
		name := "."
		if end > 0 {
			name = dir[1:end]
		}
		f, _, err := base.OpenDir(name)
		if create && errors.Is(err, fs.ErrNotExist) {
			if err := base.Dir(name, true); err != nil {
				return err
			}
			f, _, err = base.OpenDir(name)
		}
		if err != nil {
			return err
		}
		info, err := f.Stat()
		f.Close()
		if err != nil {
			return err
		}
		if (shared || end == len(dir)) && info.Sys().(*syscall.Stat_t).Uid != 0 && boundfs.CheckOwner(info) != nil {
			return fmt.Errorf("unsafe owner of skills path component %q", name)
		}
		shared = info.Mode()&0002 != 0
		if shared && info.Mode()&os.ModeSticky == 0 {
			return fmt.Errorf("unsafe world-writable skills path component %q", name)
		}
	}
	return nil
}
