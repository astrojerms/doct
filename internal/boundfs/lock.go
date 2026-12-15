//go:build darwin || linux

package boundfs

import (
	"cmp"
	"slices"

	"golang.org/x/sys/unix"
)

// Lock shares the directory flock protocol used by single-file writers.
// Open independently for each acquisition (a dup would share the lock),
// acquire each directory once in device/inode order, then recheck all names
// in case a binding changed while blocked. Close releases the locks.
func (r *Root) Lock(dirs ...string) (func(), error) {
	type lock struct {
		identity
		fd int
	}
	locks := make([]lock, 0, len(dirs))
	unlock := func() {
		for _, l := range locks {
			unix.Close(l.fd)
		}
		locks = nil
	}
	for _, name := range dirs {
		fd, err := r.directory(name, false)
		if err != nil {
			unlock()
			return nil, err
		}
		var st unix.Stat_t
		if err := unix.Fstat(fd, &st); err != nil {
			unix.Close(fd)
			unlock()
			return nil, err
		}
		locks = append(locks, lock{id(&st), fd})
	}
	slices.SortFunc(locks, func(a, b lock) int {
		return cmp.Or(cmp.Compare(a.dev, b.dev), cmp.Compare(a.ino, b.ino))
	})
	for i, l := range locks {
		if i > 0 && locks[i-1].identity == l.identity {
			continue
		}
		for {
			err := unix.Flock(l.fd, unix.LOCK_EX)
			if err == unix.EINTR {
				continue
			}
			if err != nil {
				unlock()
				return nil, err
			}
			break
		}
	}
	for _, name := range dirs {
		if err := r.Dir(name, false); err != nil {
			unlock()
			return nil, err
		}
	}
	return unlock, nil
}
