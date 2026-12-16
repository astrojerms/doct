//go:build darwin || linux

package boundfs

import (
	"io/fs"
	"path"

	"golang.org/x/sys/unix"
)

// CheckWritable checks authority on the file itself, not merely its parent.
// Respect a read-only file even when running with elevated privileges. Open
// without truncating, and verify the descriptor against the checked entry.
func (f File) CheckWritable() error {
	if f.stat.mode&0222 == 0 {
		return fs.ErrPermission
	}
	parent, err := f.root.parent(f.name)
	if err != nil {
		return err
	}
	defer unix.Close(parent)
	if err := f.matches(parent); err != nil {
		return err
	}
	base := path.Base(f.name)
	fd, err := unix.Openat(parent, base, openFlags|unix.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	return checkOpened(parent, fd, f.name, base, f.stat)
}
