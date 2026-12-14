//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package portable

import (
	"golang.org/x/sys/unix"
	"os"
)

func openInput(root *os.Root, name string) (*os.File, error) {
	return root.OpenFile(name, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
}

func lockShared(dir *os.File) error {
	for {
		err := unix.Flock(int(dir.Fd()), unix.LOCK_SH)
		if err != unix.EINTR {
			return err
		}
	}
}
