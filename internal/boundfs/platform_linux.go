package boundfs

import (
	"os"
	"path"
	"strconv"

	"golang.org/x/sys/unix"
)

func publishExclusive(from int, old string, to int, name string) error {
	return unix.Renameat2(from, old, to, name, unix.RENAME_NOREPLACE)
}

func birthTime(fd int, _ *unix.Stat_t) int64 {
	var st unix.Statx_t
	if unix.Statx(fd, "", unix.AT_EMPTY_PATH, unix.STATX_BTIME, &st) != nil || st.Mask&unix.STATX_BTIME == 0 {
		return 0
	}
	return st.Btime.Sec*1e9 + int64(st.Btime.Nsec)
}

// Ask the kernel for the opened object's spelling, including on case-folding
// volumes. Never open a path returned here or enumerate a directory.
func exactName(fd int, base string) bool {
	name, err := os.Readlink("/proc/self/fd/" + strconv.Itoa(fd))
	return err == nil && path.Base(name) == base
}
