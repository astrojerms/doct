package boundfs

import (
	"path"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

func publishExclusive(from int, old string, to int, name string) error {
	return unix.RenameatxNp(from, old, to, name, unix.RENAME_EXCL)
}

func birthTime(_ int, st *unix.Stat_t) int64 { return st.Btim.Nano() }

// F_GETPATH returns the actual pathname of this descriptor. Check just the
// component opened, without scanning siblings or resolving any returned path.
func exactName(fd int, base string) bool {
	var buf [1024]byte // MAXPATHLEN
	_, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), syscall.F_GETPATH, uintptr(unsafe.Pointer(&buf[0])))
	return errno == 0 && path.Base(unix.ByteSliceToString(buf[:])) == base
}
