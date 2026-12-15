//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

// Package dirlock serializes local writes across atomic file replacements.
package dirlock

import (
	"os"
	"syscall"
)

// Lock takes an exclusive advisory lock on the directory, which stays put
// across file renames. Close the returned descriptor to release the lock.
func Lock(dir string) (*os.File, error) {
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
