//go:build darwin || linux

package boundfs

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"golang.org/x/sys/unix"
)

// Lock shares the directory flock protocol used by single-file writers.
// Open independently for each acquisition (a dup would share the lock),
// acquire each directory once in device/inode order, then recheck all names
// in case a binding changed while blocked. Close releases the locks.
func (r *Root) Lock(dirs ...string) (func(), error) {
	return r.LockContext(context.Background(), dirs...)
}

// LockContext allows a server to stop waiting for another process's lock
// before returning the borrowed root. Once acquired, only unlock releases it.
func (r *Root) LockContext(ctx context.Context, dirs ...string) (func(), error) {
	return r.lock(ctx, false, dirs...)
}

// LockForCleanup is only for resuming deletion under a locked cleanup
// record. No other writer can change the files bound by that record.
func (r *Root) LockForCleanup() (func(), error) {
	return r.lock(context.Background(), true, ".")
}

func (r *Root) lock(ctx context.Context, cleanup bool, dirs ...string) (func(), error) {
	return lockDirs(ctx, cleanup, dirs, func(int) *Root { return r }, false)
}

func lockDirs(ctx context.Context, cleanup bool, dirs []string, root func(int) *Root, distinct bool) (func(), error) {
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
	for i, name := range dirs {
		fd, err := root(i).directory(name, false)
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
			if distinct {
				unlock()
				return nil, errors.New("select distinct directories for checkout and hub")
			}
			continue
		}
		if err := lockDirectory(ctx, l.fd); err != nil {
			unlock()
			return nil, err
		}
		if !cleanup {
			if _, err := CheckReviewLock(l.fd); err != nil {
				unlock()
				return nil, err
			}
		}
	}
	for i, name := range dirs {
		if err := root(i).Dir(name, false); err != nil {
			unlock()
			return nil, err
		}
	}
	return unlock, nil
}

func lockDirectory(ctx context.Context, fd int) error {
	flags := unix.LOCK_EX
	if ctx.Done() != nil {
		flags |= unix.LOCK_NB
	}
	var retry *time.Ticker
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := unix.Flock(fd, flags)
		if err == unix.EINTR {
			continue
		}
		if err != unix.EWOULDBLOCK || flags == unix.LOCK_EX {
			return err
		}
		if retry == nil {
			retry = time.NewTicker(10 * time.Millisecond)
			defer retry.Stop()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-retry.C:
		}
	}
}
