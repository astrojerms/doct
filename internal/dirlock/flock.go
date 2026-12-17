//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

// Package dirlock serializes local writes across atomic file replacements.
package dirlock

import (
	"errors"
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
	if err := lockOpened(f); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func lockOpened(f *os.File) error {
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return err
		}
		break
	}

	// The directory may have been replaced while we waited. Resolve the
	// original spelling again, including any symlink/.. components.
	locked, err := f.Stat()
	if err != nil {
		return err
	}
	current, err := os.Stat(f.Name())
	if err != nil {
		return err
	}
	if !os.SameFile(locked, current) {
		return errors.New("directory changed while acquiring lock")
	}
	return nil
}
