//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package review

import (
	"os"
	"syscall"
)

// Don't follow a symlink or block on a FIFO swapped in after Lstat.
const reviewOpenFlags = syscall.O_NOFOLLOW | syscall.O_NONBLOCK

// The directory stays put across sidecar renames. Closing the descriptor
// releases the lock; there's no stale lock file to recover after a crash.
func lockDirectory(dir string) (*os.File, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if err != syscall.EINTR {
			break
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
