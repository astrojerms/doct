package boundfs

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

func publishExclusive(from int, old string, to int, name string) error {
	return unix.RenameatxNp(from, old, to, name, unix.RENAME_EXCL)
}

func swapDirs(parent int, a, b string) error {
	return unix.RenameatxNp(parent, a, parent, b, unix.RENAME_SWAP)
}

func birthTime(_ int, st *unix.Stat_t) int64 { return st.Btim.Nano() }

func descriptorPath(fd int) (string, error) {
	var buf [1024]byte // MAXPATHLEN
	_, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), syscall.F_GETPATH, uintptr(unsafe.Pointer(&buf[0])))
	if errno != 0 {
		return "", errno
	}
	return unix.ByteSliceToString(buf[:]), nil
}
