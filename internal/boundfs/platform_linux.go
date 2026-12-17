package boundfs

import (
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

func publishExclusive(from int, old string, to int, name string) error {
	return unix.Renameat2(from, old, to, name, unix.RENAME_NOREPLACE)
}

func swapDirs(parent int, a, b string) error {
	return unix.Renameat2(parent, a, parent, b, unix.RENAME_EXCHANGE)
}

func birthTime(fd int, _ *unix.Stat_t) int64 {
	var st unix.Statx_t
	if unix.Statx(fd, "", unix.AT_EMPTY_PATH, unix.STATX_BTIME, &st) != nil || st.Mask&unix.STATX_BTIME == 0 {
		return 0
	}
	return st.Btime.Sec*1e9 + int64(st.Btime.Nsec)
}

func descriptorPath(fd int) (string, error) {
	return os.Readlink("/proc/self/fd/" + strconv.Itoa(fd))
}
