//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package review

import (
	"fmt"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// Don't follow a symlink or block on a FIFO swapped in after Lstat.
const reviewOpenFlags = syscall.O_NOFOLLOW | syscall.O_NONBLOCK

func presenceChangeTime(f *os.File) (int64, error) {
	var st unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &st); err != nil {
		return 0, err
	}
	return st.Ctim.Nano(), nil
}

const identityFormat = "%d:%d:%d"

// A rename retains the staged file's device and inode. Include the write
// timestamp to distinguish inode reuse and subsequent in-place edits.
func fileIdentity(info os.FileInfo) string {
	stat := info.Sys().(*syscall.Stat_t)
	return fmt.Sprintf(identityFormat, stat.Dev, stat.Ino, info.ModTime().UnixNano())
}

// Both files existed simultaneously on the same filesystem before rename.
// The missing one must still have a canonical identity and a distinct inode.
func validFilePair(info os.FileInfo, expected, other string) bool {
	current := info.Sys().(*syscall.Stat_t)
	var saved syscall.Stat_t
	var modified int64
	_, err := fmt.Sscanf(other, identityFormat, &saved.Dev, &saved.Ino, &modified)
	return err == nil && current.Dev == saved.Dev && current.Ino != saved.Ino &&
		fileIdentity(info) == expected && fmt.Sprintf(identityFormat, saved.Dev, saved.Ino, modified) == other
}
