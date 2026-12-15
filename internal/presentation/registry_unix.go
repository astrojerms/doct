//go:build darwin || linux

package presentation

import (
	"fmt"
	"os"
	"syscall"

	"github.com/astrojerms/doct/internal/boundfs"
	"golang.org/x/sys/unix"
)

func owned(info os.FileInfo) bool {
	return int(info.Sys().(*syscall.Stat_t).Uid) == os.Geteuid()
}

func lockIdentity(lock boundfs.File) string {
	st := lock.Info.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("%s:%d:%d:%d", lock.Data, st.Dev, st.Ino, lock.Info.ModTime().UnixNano())
}

func makeSession(parent *os.File, id string) error {
	if err := unix.Mkdirat(int(parent.Fd()), id, 0700); err != nil {
		return err
	}
	return parent.Sync()
}

func removeSession(parent *os.File, id string) error {
	if err := unix.Unlinkat(int(parent.Fd()), id, unix.AT_REMOVEDIR); err != nil {
		return err
	}
	return parent.Sync()
}
