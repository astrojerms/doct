//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package review

import (
	"fmt"
	"os"
	"syscall"
)

// Don't follow a symlink or block on a FIFO swapped in after Lstat.
const reviewOpenFlags = syscall.O_NOFOLLOW | syscall.O_NONBLOCK

// A rename retains the staged file's device and inode. Include the write
// timestamp to distinguish inode reuse and subsequent in-place edits.
func fileIdentity(info os.FileInfo) string {
	stat := info.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("%d:%d:%d", stat.Dev, stat.Ino, info.ModTime().UnixNano())
}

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
